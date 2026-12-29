package desktopui

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/AlexGalhardo/toolsusy/app/models"
	"github.com/AlexGalhardo/toolsusy/app/tools"
	"github.com/AlexGalhardo/toolsusy/internal/detect"
	"github.com/AlexGalhardo/toolsusy/internal/files"
	vipsimage "github.com/AlexGalhardo/toolsusy/internal/image"
	"github.com/AlexGalhardo/toolsusy/internal/jobs"
)

const minimalPDF = "%PDF-1.4\n1 0 obj<< /Type /Catalog /Pages 2 0 R >>endobj\n2 0 obj<< /Type /Pages /Kids [3 0 R] /Count 1 >>endobj\n3 0 obj<< /Type /Page /Parent 2 0 R /MediaBox [0 0 200 200] >>endobj\n%%EOF\n"

func writeSeedPNG(t *testing.T, dir, name string, w, h int) string {
	t.Helper()

	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.SetNRGBA(x, y, color.NRGBA{
				R: uint8(x * 255 / max(w-1, 1)),
				G: uint8(y * 255 / max(h-1, 1)),
				B: uint8((x/8 + y/8) % 256),
				A: 255,
			})
		}
	}

	path := filepath.Join(dir, name)
	f, err := os.Create(path)
	if err != nil {
		t.Fatalf("create seed PNG: %v", err)
	}
	if err := png.Encode(f, img); err != nil {
		_ = f.Close()
		t.Fatalf("encode seed PNG: %v", err)
	}
	if err := f.Close(); err != nil {
		t.Fatalf("close seed PNG: %v", err)
	}

	return path
}

func writeSeedWAV(t *testing.T, dir, name string) string {
	t.Helper()

	const (
		sampleRate = 44100
		numSamples = sampleRate // 1 second = ~88 KB uncompressed PCM
	)

	dataSize := uint32(numSamples * 2)
	buf := make([]byte, 44+dataSize)
	copy(buf[0:4], "RIFF")
	binary.LittleEndian.PutUint32(buf[4:8], 36+dataSize)
	copy(buf[8:12], "WAVE")
	copy(buf[12:16], "fmt ")
	binary.LittleEndian.PutUint32(buf[16:20], 16)
	binary.LittleEndian.PutUint16(buf[20:22], 1) // PCM
	binary.LittleEndian.PutUint16(buf[22:24], 1) // mono
	binary.LittleEndian.PutUint32(buf[24:28], sampleRate)
	binary.LittleEndian.PutUint32(buf[28:32], sampleRate*2)
	binary.LittleEndian.PutUint16(buf[32:34], 2)
	binary.LittleEndian.PutUint16(buf[34:36], 16)
	copy(buf[36:40], "data")
	binary.LittleEndian.PutUint32(buf[40:44], dataSize)

	for i := range numSamples {
		s := int16(12000 * math.Sin(2*math.Pi*440*float64(i)/float64(sampleRate)))
		binary.LittleEndian.PutUint16(buf[44+i*2:46+i*2], uint16(s))
	}

	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, buf, 0o600); err != nil {
		t.Fatalf("write seed WAV: %v", err)
	}
	return path
}

// stubTool stands in for a tool whose engine this machine lacks. The rest of
// the pipeline around it is the real one: intake, validation, queue, worker,
// rows and file store.
type stubTool struct {
	name     string
	accepted []string
	store    *files.Store
	// convert turns the inputs, in order, into one result.
	convert func(inputs [][]byte) (out []byte, mime, ext string, err error)
	// held, when set, is signalled at the start and then waited on, whatever
	// happens to the context.
	held *heldRun
}

type heldRun struct{ started, finish, done chan struct{} }

func newHeldRun() *heldRun {
	return &heldRun{started: make(chan struct{}, 8), finish: make(chan struct{}), done: make(chan struct{}, 8)}
}

func (s *stubTool) Name() string         { return s.name }
func (s *stubTool) Ability() string      { return "stub" }
func (*stubTool) Timeout() time.Duration { return time.Minute }
func (s *stubTool) Accepted() []string   { return s.accepted }

func (s *stubTool) WritableFormats() []vipsimage.Format {
	return []vipsimage.Format{vipsimage.JPEG, vipsimage.PNG}
}

func (s *stubTool) ValidateOptions(raw json.RawMessage) (json.RawMessage, error) {
	if s.name != toolImageConvert {
		return raw, nil
	}

	opts, err := tools.ParseImageConvertOptions(raw, s.WritableFormats())
	if err != nil {
		return nil, err
	}

	return json.Marshal(opts)
}

func (s *stubTool) Run(ctx context.Context, w jobs.Work) (jobs.Outcome, error) {
	if s.held != nil {
		s.held.started <- struct{}{}
		<-s.held.finish

		defer func() { s.held.done <- struct{}{} }()

		ctx = context.WithoutCancel(ctx)
	}

	stored, err := s.store.ForConversion(ctx, w.ConversionID, models.FileInput)
	if err != nil {
		return jobs.Outcome{}, err
	}

	var (
		inputs [][]byte
		name   string
	)

	for i := range stored {
		f := stored[i]
		body, err := s.store.Open(ctx, f)
		if err != nil {
			return jobs.Outcome{}, err
		}

		raw, err := io.ReadAll(body)
		if err := errors.Join(err, body.Close()); err != nil {
			return jobs.Outcome{}, err
		}

		inputs = append(inputs, raw)
		name = strings.TrimSuffix(f.Name, filepath.Ext(f.Name))
	}

	out, mime, ext, err := s.convert(inputs)
	if err != nil {
		return jobs.Outcome{}, jobs.Refuse(jobs.UnsupportedInput, err, "That file could not be converted.", err.Error())
	}

	kind, ok := detect.KindOf(mime)
	if !ok {
		return jobs.Outcome{}, fmt.Errorf("unknown type %s", mime)
	}

	result, err := s.store.Put(ctx, files.Incoming{
		UserID: w.UserID, Role: models.FileOutput, Name: name + ext, Kind: kind, ConversionID: w.ConversionID,
	}, strings.NewReader(string(out)))
	if err != nil {
		return jobs.Outcome{}, err
	}

	return jobs.Outcome{BytesOut: result.SizeBytes}, nil
}

func toJPEG(inputs [][]byte) ([]byte, string, string, error) {
	img, _, err := image.Decode(strings.NewReader(string(inputs[0])))
	if err != nil {
		return nil, "", "", err
	}

	var out strings.Builder

	err = jpeg.Encode(&out, img, nil)

	return []byte(out.String()), "image/jpeg", ".jpg", err
}

// joined is a "merge" whose result shows which inputs arrived, and in what order.
func joined(inputs [][]byte) ([]byte, string, string, error) {
	var out []byte
	for _, in := range inputs {
		out = append(out, in...)
	}

	return out, "application/pdf", ".pdf", nil
}

// stubs stands in for the image and PDF tools. held may be nil.
func stubs(held *heldRun) func(*files.Store) []jobs.Tool {
	return func(store *files.Store) []jobs.Tool {
		return []jobs.Tool{
			&stubTool{
				name: toolImageConvert, store: store, convert: toJPEG, held: held,
				accepted: []string{"image/png", "image/jpeg"},
			},
			&stubTool{name: toolPDFMerge, store: store, convert: joined, accepted: []string{"application/pdf"}},
		}
	}
}

func conversions(t *testing.T, b *Backend) map[string]int {
	t.Helper()

	rows, err := b.accounts.DB.QueryContext(t.Context(), "SELECT tool, status FROM conversions")
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = rows.Close() }()

	out := map[string]int{}

	for rows.Next() {
		var tool, status string
		if err := rows.Scan(&tool, &status); err != nil {
			t.Fatal(err)
		}

		out[tool+" "+status]++
	}

	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}

	return out
}

func storedFiles(t *testing.T, b *Backend) int {
	t.Helper()

	var n int
	if err := b.accounts.DB.QueryRowContext(t.Context(), "SELECT COUNT(*) FROM files").Scan(&n); err != nil {
		t.Fatal(err)
	}

	return n
}

func signedInBackend(t *testing.T, held *heldRun) *Backend {
	t.Helper()

	b := openWith(t, BackendOptions{DataDir: dataDirFor(t), Tools: stubs(held)})
	signUp(t, b, "a@example.com")

	return b
}

func probed(t *testing.T, b *Backend, path string) ImageFileInfo {
	t.Helper()

	info, err := b.Images().ProbeFile(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}

	return info
}

func TestProbeDetectsMagicBytesOverExtensionAndRejectsCorruptFiles(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	conv := openTestBackend(t, true).Images()

	// Write real JPEG bytes into a file named ".png" — magic bytes must win.
	img := image.NewNRGBA(image.Rect(0, 0, 48, 32))
	mislabelled := filepath.Join(dir, "actually-jpeg.png")
	f, err := os.Create(mislabelled)
	if err != nil {
		t.Fatalf("create mislabelled file: %v", err)
	}
	if err := jpeg.Encode(f, img, &jpeg.Options{Quality: 80}); err != nil {
		_ = f.Close()
		t.Fatalf("encode jpeg: %v", err)
	}
	_ = f.Close()

	info, err := conv.ProbeFile(ctx, mislabelled)
	if err != nil {
		t.Fatalf("ProbeFile mislabelled JPEG: %v", err)
	}
	if info.Format != vipsimage.JPEG {
		t.Errorf("detected format = %q, want jpeg (magic bytes, not .png extension)", info.Format)
	}

	// Plain text file named ".png" must be refused cleanly.
	fake := filepath.Join(dir, "not-an-image.png")
	if err := os.WriteFile(fake, []byte("hello world, definitely not a png"), 0o600); err != nil {
		t.Fatalf("write fake file: %v", err)
	}
	if _, err := conv.ProbeFile(ctx, fake); err == nil {
		t.Fatal("expected text file to be rejected")
	}

	// Empty file must be refused cleanly.
	empty := filepath.Join(dir, "empty.png")
	if err := os.WriteFile(empty, nil, 0o600); err != nil {
		t.Fatalf("write empty file: %v", err)
	}
	if _, err := conv.ProbeFile(ctx, empty); err == nil || !strings.Contains(err.Error(), "empty") {
		t.Errorf("expected empty-file error, got %v", err)
	}
}

func TestAConversionGoesThroughThePipelineAndLeavesOnlyTheResult(t *testing.T) {
	b := signedInBackend(t, nil)
	out := t.TempDir()
	info := probed(t, b, writeSeedPNG(t, t.TempDir(), "photo.png", 32, 16))

	res, err := b.Images().ConvertFile(t.Context(), info, tools.ImageConvertOptions{To: "jpeg", Quality: 80}, out)
	if err != nil {
		t.Fatal(err)
	}

	if res.OutputName != "photo.jpg" || filepath.Dir(res.OutputPath) != out {
		t.Errorf("result = %q in %q", res.OutputName, filepath.Dir(res.OutputPath))
	}

	if got := conversions(t, b); got["image-convert finished"] != 1 {
		t.Errorf("conversion rows = %v", got)
	}

	if n := storedFiles(t, b); n != 0 {
		t.Errorf("%d copies of the person's files are still in the app's storage", n)
	}
}

func TestThePipelineRefusesWhatTheWebWouldRefuse(t *testing.T) {
	b := signedInBackend(t, nil)
	out := t.TempDir()
	info := probed(t, b, writeSeedPNG(t, t.TempDir(), "photo.png", 8, 8))

	// Options are validated by the tool before anything is queued.
	if _, err := b.Images().ConvertFile(t.Context(), info, tools.ImageConvertOptions{To: "exe"}, out); err == nil {
		t.Error("an unknown output format was accepted")
	}

	// A file swapped after it was listed is identified again from its bytes.
	if err := os.WriteFile(info.Path, []byte("#!/bin/sh\necho no\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	if _, err := b.Images().ConvertFile(t.Context(), info, tools.ImageConvertOptions{To: "jpeg"}, out); err == nil {
		t.Error("a script named .png was converted")
	}

	if got := conversions(t, b); len(got) != 0 {
		t.Errorf("conversion rows = %v, want none", got)
	}

	if entries, err := os.ReadDir(out); err != nil || len(entries) != 0 {
		t.Errorf("output folder = %v, %v", entries, err)
	}
}

func TestCancellingCancelsTheConversionRow(t *testing.T) {
	held := newHeldRun()
	b := signedInBackend(t, held)
	info := probed(t, b, writeSeedPNG(t, t.TempDir(), "photo.png", 8, 8))
	ctx, cancel := context.WithCancel(t.Context())

	go func() {
		<-held.started
		cancel()
	}()

	outcomes := ConvertBatch(ctx, b.Images(), []ImageFileInfo{info, info}, tools.ImageConvertOptions{To: "jpeg"},
		t.TempDir(), 1, nil)
	close(held.finish)

	for i, o := range outcomes {
		if !errors.Is(o.Err, context.Canceled) {
			t.Errorf("outcome %d = %v, want cancelled", i, o.Err)
		}
	}

	if got := conversions(t, b); got["image-convert cancelled"] != 1 || len(got) != 1 {
		t.Errorf("conversion rows = %v, want one cancelled", got)
	}
}

func TestInputsWithOneNameNeverOverwriteEachOther(t *testing.T) {
	b := signedInBackend(t, nil)
	out := t.TempDir()

	const n = 4

	var inputs []ImageFileInfo
	for i := range n {
		inputs = append(inputs, probed(t, b, writeSeedPNG(t, t.TempDir(), "photo.png", 16+i, 16)))
	}

	seen := map[string]bool{}

	for i, o := range ConvertBatch(t.Context(), b.Images(), inputs, tools.ImageConvertOptions{To: "jpeg"}, out, n, nil) {
		if o.Err != nil || seen[o.OutputPath] {
			t.Fatalf("outcome %d: %v %q", i, o.Err, o.OutputPath)
		}

		seen[o.OutputPath] = true
	}
}

func TestMergeKeepsTheOrderAndTheTypedName(t *testing.T) {
	b := signedInBackend(t, nil)
	dir, out := t.TempDir(), t.TempDir()

	var list []PDFFileInfo

	for _, name := range []string{"second", "first"} {
		path := filepath.Join(dir, name+".pdf")
		if err := os.WriteFile(path, []byte(minimalPDF+"% "+name+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}

		info, err := b.PDFs().ProbePDF(t.Context(), path)
		if err != nil {
			t.Fatal(err)
		}

		list = append(list, info)
	}

	res, err := b.PDFs().MergePDFs(t.Context(), list, out, "../../report.pdf", nil)
	if err != nil {
		t.Fatal(err)
	}

	if res.OutputName != "report.pdf" || filepath.Dir(res.OutputPath) != out {
		t.Errorf("result = %q in %q", res.OutputName, filepath.Dir(res.OutputPath))
	}

	raw, err := os.ReadFile(res.OutputPath)
	if err != nil {
		t.Fatal(err)
	}

	if s := string(raw); strings.Index(s, "% second") > strings.Index(s, "% first") {
		t.Error("the files were merged out of order")
	}
}

func TestPDFProbeValidatesMagicBytesAndShowsNoGuessedPageCount(t *testing.T) {
	b := signedInBackend(t, nil)
	dir := t.TempDir()

	valid := filepath.Join(dir, "doc.pdf")
	if err := os.WriteFile(valid, []byte(minimalPDF), 0o600); err != nil {
		t.Fatal(err)
	}

	info, err := b.PDFs().ProbePDF(t.Context(), valid)
	if err != nil {
		t.Fatal(err)
	}

	if !b.work.conv.Engines().Has("qpdf") && info.Pages != 0 {
		t.Errorf("Pages = %d without qpdf to count them", info.Pages)
	}

	fake := filepath.Join(dir, "not-a-pdf.pdf")
	if err := os.WriteFile(fake, []byte("plain text claiming to be pdf"), 0o600); err != nil {
		t.Fatal(err)
	}

	if _, err := b.PDFs().ProbePDF(t.Context(), fake); err == nil {
		t.Fatal("expected non-PDF file to be refused")
	}
}

// The real tool and the real ffmpeg, end to end.
func TestAudioIsCompressedByTheRealTool(t *testing.T) {
	b := openWith(t, BackendOptions{DataDir: dataDirFor(t)})
	signUp(t, b, "a@example.com")

	if !b.Media().Available() {
		t.Skip("ffmpeg and ffprobe are not installed")
	}

	info, err := b.Media().ProbeMedia(t.Context(), writeSeedWAV(t, t.TempDir(), "memo.wav"))
	if err != nil {
		t.Fatal(err)
	}

	if info.IsVideo || info.Duration <= 0 {
		t.Errorf("probe = %+v", info)
	}

	res, err := b.Media().CompressFile(t.Context(), info, t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}

	if !res.Smaller || res.BytesOut >= res.BytesIn {
		t.Errorf("result = %+v", res)
	}

	if got := conversions(t, b); got["video-compress finished"] != 1 {
		t.Errorf("conversion rows = %v", got)
	}
}

// Without its engine a tool says so; nothing else converts in its place.
func TestAMissingEngineIsReportedNotReplaced(t *testing.T) {
	b := openWith(t, BackendOptions{DataDir: dataDirFor(t)})
	signUp(t, b, "a@example.com")

	if b.work.conv.Engines().Has("vips") {
		t.Skip("libvips is installed here")
	}

	info := probed(t, b, writeSeedPNG(t, t.TempDir(), "photo.png", 8, 8))
	_, err := b.Images().ConvertFile(t.Context(), info, tools.ImageConvertOptions{To: "jpeg"}, t.TempDir())

	if !errors.Is(err, ErrEngineMissing) || b.Images().Available() || len(b.Images().WritableFormats()) != 0 {
		t.Errorf("err = %v, available = %v", err, b.Images().Available())
	}
}
