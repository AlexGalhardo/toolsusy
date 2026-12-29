package desktopui

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo/ui"
)

// QueuedPDF is one row in the PDF Merge files bench.
type QueuedPDF struct {
	ID        int
	Info      PDFFileInfo
	Status    FileStatus
	ErrorText string
}

// probeTracker coordinates overlapping asynchronous file probes and
// cancellation across resets and sign-outs.
type probeTracker struct {
	gen     uint64
	nextID  uint64
	cancels map[uint64]context.CancelFunc
}

func (p *probeTracker) register(cancel context.CancelFunc) (gen, id uint64) {
	if p.cancels == nil {
		p.cancels = map[uint64]context.CancelFunc{}
	}

	p.nextID++
	id = p.nextID
	p.cancels[id] = cancel

	return p.gen, id
}

func (p *probeTracker) finish(gen, id uint64) (stale bool, remaining int) {
	if p.gen != gen {
		return true, len(p.cancels)
	}

	delete(p.cancels, id)

	return false, len(p.cancels)
}

func (p *probeTracker) reset() []context.CancelFunc {
	p.gen++
	cancels := make([]context.CancelFunc, 0, len(p.cancels))
	for _, cancel := range p.cancels {
		cancels = append(cancels, cancel)
	}
	clear(p.cancels)

	return cancels
}

func normalizeProbePaths(paths []string, existing map[string]bool) []string {
	seen := make(map[string]bool, len(paths))
	candidates := make([]string, 0, len(paths))
	for _, raw := range paths {
		p := strings.TrimSpace(raw)
		if p == "" {
			continue
		}
		if abs, err := filepath.Abs(p); err == nil {
			p = abs
		}
		if existing[p] || seen[p] {
			continue
		}
		seen[p] = true
		candidates = append(candidates, p)
	}

	return candidates
}

// pdfState owns the PDF Merge workbench signals, async probe tracker, and
// merge cancellation.
type pdfState struct {
	PDFStatus     *ui.Signal[BatchStatus]
	PDFFiles      *ui.Signal[[]QueuedPDF]
	PDFProbing    *ui.Signal[bool]
	PDFPathDraft  *ui.Signal[string]
	PDFError      *ui.Signal[string]
	PDFDropHover  *ui.Signal[bool]
	PDFOutputName *ui.Signal[string]
	PDFProgress   *ui.Signal[float64]
	PDFActiveCore *ui.Signal[int]
	PDFResult     *ui.Signal[PDFMergeOutcome]

	pdfMu     sync.Mutex
	pdfCancel context.CancelFunc
	pdfProbes probeTracker
	probePDF  func(context.Context, string) (PDFFileInfo, error)
}

func newPDFState() *pdfState {
	return &pdfState{
		PDFStatus:     ui.NewSignal(BatchStatus("")),
		PDFFiles:      ui.NewSignalFunc([]QueuedPDF(nil), nil),
		PDFProbing:    ui.NewSignal(false),
		PDFPathDraft:  ui.NewSignal(""),
		PDFError:      ui.NewSignal(""),
		PDFDropHover:  ui.NewSignal(false),
		PDFOutputName: ui.NewSignal(""),
		PDFProgress:   ui.NewSignal(0.0),
		PDFActiveCore: ui.NewSignal(0),
		PDFResult:     ui.NewSignal(PDFMergeOutcome{}),
	}
}

func (s *pdfState) cancelProbes() {
	s.pdfMu.Lock()
	cancels := s.pdfProbes.reset()
	s.pdfMu.Unlock()

	for _, cancel := range cancels {
		cancel()
	}
}

func (s *pdfState) cancelMerge() {
	s.pdfMu.Lock()
	cancel := s.pdfCancel
	s.pdfMu.Unlock()

	if cancel != nil {
		cancel()
	}
}

func (s *pdfState) cancelActive() {
	s.cancelMerge()
	s.cancelProbes()
}

func (s *pdfState) reset() {
	s.cancelProbes()
	s.PDFStatus.Set(BatchEmpty)
	s.PDFFiles.Set(nil)
	s.PDFProbing.Set(false)
	s.PDFPathDraft.Set("")
	s.PDFError.Set("")
	s.PDFDropHover.Set(false)
	s.PDFOutputName.Set("merged")
	s.PDFProgress.Set(0)
	s.PDFActiveCore.Set(0)
	s.PDFResult.Set(PDFMergeOutcome{})
}

func (a *App) pdfProbeFunc() func(context.Context, string) (PDFFileInfo, error) {
	a.mu.Lock()
	fn := a.probePDF
	a.mu.Unlock()
	if fn != nil {
		return fn
	}

	return a.backend.PDFs().ProbePDF
}

// PickPDFsAsync opens the native OS file picker for PDF files.
func (a *App) PickPDFsAsync() {
	post := a.sessionPost()
	go func() {
		paths, err := a.host.PickPDFs()
		if err != nil {
			post(func() { a.PDFError.Set(a.t("pdf.picker_failed", err.Error())) })
			return
		}
		if len(paths) == 0 {
			return
		}
		post(func() { a.AddPDFPaths(paths) })
	}()
}

// AddPDFPathFromDraft adds a PDF path typed in the fallback path input.
func (a *App) AddPDFPathFromDraft() {
	raw := strings.TrimSpace(strings.Trim(a.PDFPathDraft.Peek(), `"'`))
	if raw == "" {
		return
	}
	a.PDFPathDraft.Set("")
	a.AddPDFPaths([]string{raw})
}

// AddPDFPaths validates each PDF via magic bytes + %PDF- header off the UI
// thread and appends valid entries to the PDF Merge bench.
func (a *App) AddPDFPaths(paths []string) {
	if a.PDFStatus.Peek() == BatchRunning {
		return
	}

	a.PDFError.Set("")
	current := a.PDFFiles.Peek()
	if a.PDFStatus.Peek() == BatchFinished {
		current = nil
	}

	existing := make(map[string]bool, len(current))
	for _, item := range current {
		existing[item.Info.Path] = true
	}

	candidates := normalizeProbePaths(paths, existing)
	if len(candidates) == 0 {
		if a.PDFStatus.Peek() == BatchFinished {
			a.PDFFiles.Set(nil)
			a.PDFStatus.Set(BatchEmpty)
		}
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	a.pdfMu.Lock()
	gen, probeID := a.pdfProbes.register(cancel)
	a.pdfMu.Unlock()
	a.PDFProbing.Set(true)

	post := a.sessionPost()
	probe := a.pdfProbeFunc()

	a.run(func() {
		defer cancel()

		var (
			probed   []PDFFileInfo
			firstErr string
		)
		for _, p := range candidates {
			if ctx.Err() != nil {
				break
			}
			info, err := probe(ctx, p)
			if err != nil {
				if ctx.Err() != nil {
					break
				}
				if firstErr == "" {
					firstErr = fmt.Sprintf("%s: %s", filepath.Base(p), err.Error())
				}
				continue
			}
			probed = append(probed, info)
		}

		post(func() {
			a.pdfMu.Lock()
			stale, remaining := a.pdfProbes.finish(gen, probeID)
			a.pdfMu.Unlock()
			if stale {
				return
			}
			a.PDFProbing.Set(remaining > 0)

			if a.PDFStatus.Peek() == BatchRunning {
				return
			}

			merged := slices.Clone(a.PDFFiles.Peek())
			if a.PDFStatus.Peek() == BatchFinished {
				merged = nil
			}
			seen := make(map[string]bool, len(merged))
			for _, item := range merged {
				seen[item.Info.Path] = true
			}

			for _, info := range probed {
				if seen[info.Path] {
					continue
				}
				a.mu.Lock()
				a.nextID++
				id := a.nextID
				a.mu.Unlock()
				merged = append(merged, QueuedPDF{
					ID:     id,
					Info:   info,
					Status: FileReady,
				})
				seen[info.Path] = true
			}

			if firstErr != "" {
				a.PDFError.Set(firstErr)
			}

			a.PDFFiles.Set(merged)
			if len(merged) > 0 {
				a.PDFStatus.Set(BatchFiles)
			} else {
				a.PDFStatus.Set(BatchEmpty)
			}
		})
	})
}

// MovePDF reorders the PDF at index by delta (-1 up, +1 down).
func (a *App) MovePDF(index, delta int) {
	if a.PDFStatus.Peek() == BatchRunning {
		return
	}
	cur := slices.Clone(a.PDFFiles.Peek())
	target := index + delta
	if index < 0 || index >= len(cur) || target < 0 || target >= len(cur) {
		return
	}
	cur[index], cur[target] = cur[target], cur[index]
	a.PDFFiles.Set(cur)
}

// RemovePDF removes one PDF from the merge list by ID.
func (a *App) RemovePDF(id int) {
	if a.PDFStatus.Peek() == BatchRunning {
		return
	}
	cur := slices.DeleteFunc(slices.Clone(a.PDFFiles.Peek()), func(q QueuedPDF) bool { return q.ID == id })
	a.PDFFiles.Set(cur)
	if len(cur) == 0 {
		a.PDFStatus.Set(BatchEmpty)
		a.PDFError.Set("")
	} else if a.PDFStatus.Peek() == BatchError {
		a.PDFStatus.Set(BatchFiles)
	}
}

// ClearPDFs resets the PDF Merge bench to empty.
func (a *App) ClearPDFs() {
	if a.PDFStatus.Peek() == BatchRunning {
		return
	}
	a.pdfState.cancelProbes()
	a.PDFProbing.Set(false)
	a.PDFFiles.Set(nil)
	a.PDFStatus.Set(BatchEmpty)
	a.PDFProgress.Set(0)
	a.PDFError.Set("")
	a.PDFResult.Set(PDFMergeOutcome{})
}

// StartPDFMerge runs internal/pdf.Engines.Merge off the main thread with
// progress updates and context cancellation.
func (a *App) StartPDFMerge() {
	if a.PDFStatus.Peek() == BatchRunning || a.PDFProbing.Peek() {
		return
	}

	if !a.backend.PDFs().Available() {
		a.PDFError.Set(a.t("pdf.engine_missing_reason"))
		return
	}

	files := slices.Clone(a.PDFFiles.Peek())
	if len(files) < 2 {
		a.PDFError.Set(a.t("pdf.err_need_two"))
		return
	}

	infos := make([]PDFFileInfo, len(files))
	for i := range files {
		files[i].Status = FileWaiting
		files[i].ErrorText = ""
		infos[i] = files[i].Info
	}

	a.PDFError.Set("")
	a.PDFFiles.Set(files)
	a.PDFStatus.Set(BatchRunning)
	a.PDFProgress.Set(0)
	a.PDFActiveCore.Set(1)

	outDir := a.OutputDir.Peek()
	if strings.TrimSpace(outDir) == "" {
		outDir = defaultOutputDir()
	}
	baseName := a.PDFOutputName.Peek()

	runCtx, cancel := context.WithCancel(context.Background())
	a.pdfMu.Lock()
	a.pdfCancel = cancel
	a.pdfMu.Unlock()
	post := a.sessionPost()

	a.run(func() {
		defer cancel()

		res, err := a.backend.PDFs().MergePDFs(runCtx, infos, outDir, baseName, func(done, total int) {
			post(func() {
				cur := slices.Clone(a.PDFFiles.Peek())
				for i := range cur {
					if i < done {
						cur[i].Status = FileDone
					} else if i == done {
						cur[i].Status = FileRunning
					}
				}
				a.PDFFiles.Set(cur)
				if total > 0 {
					a.PDFProgress.Set(float64(done) / float64(total))
				}
			})
		})

		cancelled := errors.Is(runCtx.Err(), context.Canceled)
		post(func() {
			a.pdfMu.Lock()
			a.pdfCancel = nil
			a.pdfMu.Unlock()
			a.PDFActiveCore.Set(0)

			if err != nil {
				a.PDFStatus.Set(BatchError)
				if cancelled {
					a.PDFError.Set(a.t("pdf.err_cancelled"))
				} else {
					a.PDFError.Set(err.Error())
				}
				runs, rErr := a.backend.RecordRun(RecentRun{
					ID:        fmt.Sprintf("pdf-%d", time.Now().UnixNano()),
					Name:      a.t("pdf.many_pdfs", len(infos)),
					Tool:      a.t("pdf.title"),
					ToolName:  "pdf-merge",
					RouteSrc:  "PDF",
					RouteDst:  "PDF",
					Detail:    a.PDFError.Peek(),
					OutputDir: outDir,
					Success:   false,
					At:        time.Now(),
				})
				if rErr == nil {
					a.RecentRuns.Set(runs)
				}
				return
			}

			cur := slices.Clone(a.PDFFiles.Peek())
			for i := range cur {
				cur[i].Status = FileDone
			}
			a.PDFFiles.Set(cur)
			a.PDFProgress.Set(1)
			a.PDFResult.Set(res)
			a.PDFStatus.Set(BatchFinished)

			detail := a.t("pdf.history_detail_no_pages", FormatBytes(res.BytesOut), res.Elapsed.Seconds())
			if res.Pages > 0 {
				detail = a.t("pdf.history_detail_pages", res.Pages, FormatBytes(res.BytesOut), res.Elapsed.Seconds())
			}
			var totalIn int64
			for _, inf := range infos {
				totalIn += inf.SizeBytes
			}
			runs, rErr := a.backend.RecordRun(RecentRun{
				ID:         fmt.Sprintf("pdf-%d", time.Now().UnixNano()),
				Name:       res.OutputName,
				Tool:       a.t("pdf.title"),
				ToolName:   "pdf-merge",
				RouteSrc:   "PDF",
				RouteDst:   "PDF",
				Detail:     detail,
				OutputDir:  outDir,
				Success:    true,
				At:         time.Now(),
				DurationMS: res.Elapsed.Milliseconds(),
				BytesIn:    totalIn,
				BytesOut:   res.BytesOut,
			})
			if rErr == nil {
				a.RecentRuns.Set(runs)
			}
		})
	})
}

// CancelPDFMerge cancels a running PDF merge immediately.
func (a *App) CancelPDFMerge() {
	a.cancelMerge()
}
