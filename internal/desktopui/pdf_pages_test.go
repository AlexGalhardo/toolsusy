package desktopui

import (
	"bytes"
	"compress/zlib"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/AlexGalhardo/transylo/internal/engine"
	"github.com/AlexGalhardo/transylo/internal/pdf"
)

func writeRealPDF(t *testing.T, dir, name string, pages int) string {
	t.Helper()

	box, ok := pdf.PageSize("a4")
	if !ok {
		t.Fatal("missing a4 page size")
	}

	specs := make([]pdf.PageSpec, pages)
	for i := range pages {
		specs[i] = pdf.PageSpec{
			Box: box,
			Text: []pdf.TextStamp{{
				Text: fmt.Sprintf("Page %d of %d", i+1, pages),
				Font: pdf.Helvetica,
				Size: 12,
				X:    72,
				Y:    720,
			}},
		}
	}

	path := filepath.Join(dir, name)
	f, err := os.Create(path)
	if err != nil {
		t.Fatalf("create %s: %v", name, err)
	}
	if err := pdf.Write(f, specs); err != nil {
		_ = f.Close()
		t.Fatalf("pdf.Write %s: %v", name, err)
	}
	if err := f.Close(); err != nil {
		t.Fatalf("close %s: %v", name, err)
	}

	return path
}

func TestCountPDFPagesRealGeneratedDocuments(t *testing.T) {
	dir := t.TempDir()
	b := signedInBackend(t, nil)

	for _, want := range []int{1, 3, 12} {
		t.Run(fmt.Sprintf("%d_pages", want), func(t *testing.T) {
			path := writeRealPDF(t, dir, fmt.Sprintf("doc-%d.pdf", want), want)

			got, err := CountPDFPages(path)
			if err != nil {
				t.Fatalf("CountPDFPages(%d pages): %v", want, err)
			}
			if got != want {
				t.Errorf("CountPDFPages = %d, want %d", got, want)
			}

			info, err := b.PDFs().ProbePDF(t.Context(), path)
			if err != nil {
				t.Fatalf("ProbePDF(%d pages): %v", want, err)
			}
			if info.Pages != want {
				t.Errorf("ProbePDF.Pages = %d, want %d", info.Pages, want)
			}
		})
	}
}

func TestCountPDFPagesIncrementalUpdate(t *testing.T) {
	dir := t.TempDir()
	basePath := writeRealPDF(t, dir, "incremental.pdf", 2)

	raw, err := os.ReadFile(basePath)
	if err != nil {
		t.Fatalf("read base pdf: %v", err)
	}

	// Find the base startxref offset so our incremental revision chains /Prev cleanly.
	_, after, found := bytes.CutLast(raw, []byte("startxref"))
	if !found {
		t.Fatal("base pdf missing startxref")
	}
	lex := &pdfLexer{b: after}
	prevXRef, ok := lex.readInt()
	if !ok {
		t.Fatal("could not parse base startxref offset")
	}

	var buf bytes.Buffer
	buf.Write(raw)

	// Append two new page objects (obj 20, obj 21) and an updated /Pages (obj 2)
	// with /Count 4 so only following the incremental update yields 4 instead of 2.
	off20 := buf.Len()
	buf.WriteString("20 0 obj\n<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] >>\nendobj\n")
	off21 := buf.Len()
	buf.WriteString("21 0 obj\n<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] >>\nendobj\n")
	off2 := buf.Len()
	buf.WriteString("2 0 obj\n<< /Type /Pages /Count 4 /Kids [5 0 R 6 0 R 20 0 R 21 0 R] >>\nendobj\n")

	xrefStart := buf.Len()
	buf.WriteString("xref\n")
	buf.WriteString("2 1\n")
	fmt.Fprintf(&buf, "%010d 00000 n \n", off2)
	buf.WriteString("20 2\n")
	fmt.Fprintf(&buf, "%010d 00000 n \n", off20)
	fmt.Fprintf(&buf, "%010d 00000 n \n", off21)
	fmt.Fprintf(&buf, "trailer\n<< /Size 22 /Root 1 0 R /Prev %d >>\nstartxref\n%d\n%%%%EOF\n", prevXRef, xrefStart)

	incPath := filepath.Join(dir, "incremental-updated.pdf")
	if err := os.WriteFile(incPath, buf.Bytes(), 0o600); err != nil {
		t.Fatalf("write incremental pdf: %v", err)
	}

	got, err := CountPDFPages(incPath)
	if err != nil {
		t.Fatalf("CountPDFPages incremental: %v", err)
	}
	if got != 4 {
		t.Errorf("CountPDFPages incremental = %d, want 4", got)
	}
}

func TestCountPDFPagesNestedPagesTreeAndDecoyCounts(t *testing.T) {
	// Build a PDF with:
	// - Obj 1: /Catalog -> /Pages 2 0 R, /Outlines 9 0 R (decoy /Count 99)
	// - Obj 2: root /Pages with /Count 5 and /Kids [3 0 R 4 0 R]
	// - Obj 3: child /Pages with /Count 2
	// - Obj 4: child /Pages with /Count 3
	// - Obj 9: /Outlines with /Count 99
	var buf bytes.Buffer
	buf.WriteString("%PDF-1.7\n%\xe2\xe3\xcf\xd3\n")

	offsets := make(map[int]int)
	writeObj := func(num int, body string) {
		offsets[num] = buf.Len()
		fmt.Fprintf(&buf, "%d 0 obj\n%s\nendobj\n", num, body)
	}

	writeObj(1, "<< /Type /Catalog /Pages 2 0 R /Outlines 9 0 R >>")
	writeObj(2, "<< /Type /Pages /Kids [3 0 R 4 0 R] /Count 5 >>")
	writeObj(3, "<< /Type /Pages /Parent 2 0 R /Kids [5 0 R 6 0 R] /Count 2 >>")
	writeObj(4, "<< /Type /Pages /Parent 2 0 R /Kids [7 0 R 8 0 R 10 0 R] /Count 3 >>")
	writeObj(5, "<< /Type /Page /Parent 3 0 R /MediaBox [0 0 200 200] >>")
	writeObj(6, "<< /Type /Page /Parent 3 0 R /MediaBox [0 0 200 200] >>")
	writeObj(7, "<< /Type /Page /Parent 4 0 R /MediaBox [0 0 200 200] >>")
	writeObj(8, "<< /Type /Page /Parent 4 0 R /MediaBox [0 0 200 200] >>")
	writeObj(9, "<< /Type /Outlines /Count 99 >>")
	writeObj(10, "<< /Type /Page /Parent 4 0 R /MediaBox [0 0 200 200] >>")

	xrefStart := buf.Len()
	buf.WriteString("xref\n0 11\n0000000000 65535 f \n")
	for i := 1; i <= 10; i++ {
		fmt.Fprintf(&buf, "%010d 00000 n \n", offsets[i])
	}
	fmt.Fprintf(&buf, "trailer\n<< /Size 11 /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", xrefStart)

	path := filepath.Join(t.TempDir(), "nested-tree.pdf")
	if err := os.WriteFile(path, buf.Bytes(), 0o600); err != nil {
		t.Fatalf("write nested-tree pdf: %v", err)
	}

	got, err := CountPDFPages(path)
	if err != nil {
		t.Fatalf("CountPDFPages nested tree: %v", err)
	}
	if got != 5 {
		t.Errorf("CountPDFPages nested tree = %d, want 5", got)
	}
}

func TestCountPDFPagesCrossRefStreamAndCompressedObjectStream(t *testing.T) {
	// Build a PDF 1.5 document where /Catalog (obj 1) and /Pages (obj 2, /Count 7)
	// live inside a FlateDecode /Type /ObjStm (obj 3), indexed by a FlateDecode
	// /Type /XRef stream (obj 4) encoded with PNG Up predictor (/Predictor 12).
	var buf bytes.Buffer
	buf.WriteString("%PDF-1.5\n%\xe2\xe3\xcf\xd3\n")

	obj1Body := "<< /Type /Catalog /Pages 2 0 R >>"
	obj2Body := "<< /Type /Pages /Count 7 /Kids [] >>"
	header := fmt.Sprintf("1 0 2 %d ", len(obj1Body)+1)
	objStmPlain := header + obj1Body + "\n" + obj2Body

	var objStmZ bytes.Buffer
	zw := zlib.NewWriter(&objStmZ)
	_, _ = zw.Write([]byte(objStmPlain))
	_ = zw.Close()

	off3 := buf.Len()
	fmt.Fprintf(&buf, "3 0 obj\n<< /Type /ObjStm /N 2 /First %d /Filter /FlateDecode /Length %d >>\nstream\n",
		len(header), objStmZ.Len())
	buf.Write(objStmZ.Bytes())
	buf.WriteString("\nendstream\nendobj\n")

	off4 := buf.Len()
	// Build 5 xref rows with /W [1 4 1] (6 bytes per row):
	// obj 0: free (0, 0, 255)
	// obj 1: compressed in objStm 3, index 0 (2, 3, 0)
	// obj 2: compressed in objStm 3, index 1 (2, 3, 1)
	// obj 3: uncompressed at off3 (1, off3, 0)
	// obj 4: uncompressed at off4 (1, off4, 0)
	makeRow := func(t byte, f2 uint32, f3 byte) []byte {
		r := make([]byte, 6)
		r[0] = t
		binary.BigEndian.PutUint32(r[1:5], f2)
		r[5] = f3
		return r
	}
	rawRows := [][]byte{
		makeRow(0, 0, 255),
		makeRow(2, 3, 0),
		makeRow(2, 3, 1),
		makeRow(1, uint32(off3), 0),
		makeRow(1, uint32(off4), 0),
	}

	// Apply PNG Up filter (filter byte 2) to each 6-byte row.
	var predicted bytes.Buffer
	prev := make([]byte, 6)
	for _, row := range rawRows {
		predicted.WriteByte(2) // PNG Up
		for i := range 6 {
			predicted.WriteByte(row[i] - prev[i])
		}
		copy(prev, row)
	}

	var xrefZ bytes.Buffer
	zw2 := zlib.NewWriter(&xrefZ)
	_, _ = zw2.Write(predicted.Bytes())
	_ = zw2.Close()

	fmt.Fprintf(
		&buf,
		"4 0 obj\n<< /Type /XRef /Size 5 /Root 1 0 R /W [1 4 1] /Filter /FlateDecode /DecodeParms << /Predictor 12 /Columns 6 >> /Length %d >>\nstream\n",
		xrefZ.Len(),
	)
	buf.Write(xrefZ.Bytes())
	buf.WriteString("\nendstream\nendobj\n")
	fmt.Fprintf(&buf, "startxref\n%d\n%%%%EOF\n", off4)

	path := filepath.Join(t.TempDir(), "xref-stream.pdf")
	if err := os.WriteFile(path, buf.Bytes(), 0o600); err != nil {
		t.Fatalf("write xref-stream pdf: %v", err)
	}

	got, err := CountPDFPages(path)
	if err != nil {
		t.Fatalf("CountPDFPages xref stream: %v", err)
	}
	if got != 7 {
		t.Errorf("CountPDFPages xref stream = %d, want 7", got)
	}
}

func TestCountPDFPagesRejectsEncryptedCorruptAndNonPDF(t *testing.T) {
	dir := t.TempDir()

	// 1. Encrypted PDF (trailer contains /Encrypt) must fail with pdf.ErrEncrypted.
	encPDF := "%PDF-1.7\n1 0 obj\n<< /Type /Catalog /Pages 2 0 R >>\nendobj\n2 0 obj\n<< /Type /Pages /Count 3 /Kids [] >>\nendobj\n"
	xrefOff := len(encPDF)
	encPDF += fmt.Sprintf(
		"xref\n0 3\n0000000000 65535 f \n0000000009 00000 n \n0000000058 00000 n \ntrailer\n<< /Size 3 /Root 1 0 R /Encrypt 9 0 R >>\nstartxref\n%d\n%%%%EOF\n",
		xrefOff,
	)
	encPath := filepath.Join(dir, "encrypted.pdf")
	if err := os.WriteFile(encPath, []byte(encPDF), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := CountPDFPages(encPath); !errors.Is(err, pdf.ErrEncrypted) {
		t.Errorf("encrypted PDF error = %v, want pdf.ErrEncrypted", err)
	}

	// ProbePDF must also refuse encrypted PDFs cleanly even without qpdf.
	b := signedInBackend(t, nil)
	if _, err := b.PDFs().ProbePDF(t.Context(), encPath); err == nil {
		t.Error("expected ProbePDF to reject encrypted PDF")
	}

	// 2. Corrupted/truncated/non-PDF inputs must fail honestly instead of guessing.
	cases := map[string][]byte{
		"non-pdf.txt":        []byte("hello world, not a pdf"),
		"empty.pdf":          nil,
		"header-only.pdf":    []byte("%PDF-1.7\n% no xref or trailer\n"),
		"bad-startxref.pdf":  []byte("%PDF-1.7\nstartxref\n999999\n%%EOF\n"),
		"zero-count.pdf":     buildCustomTrailerPDF(0),
		"negative-count.pdf": buildCustomTrailerPDF(-2),
	}
	for name, body := range cases {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, body, 0o600); err != nil {
			t.Fatal(err)
		}
		if n, err := CountPDFPages(p); err == nil {
			t.Errorf("%s: expected error, got %d pages", name, n)
		}
	}
}

func buildCustomTrailerPDF(count int) []byte {
	var buf bytes.Buffer
	buf.WriteString("%PDF-1.7\n")
	off1 := buf.Len()
	buf.WriteString("1 0 obj\n<< /Type /Catalog /Pages 2 0 R >>\nendobj\n")
	off2 := buf.Len()
	fmt.Fprintf(&buf, "2 0 obj\n<< /Type /Pages /Count %d /Kids [] >>\nendobj\n", count)
	xrefOff := buf.Len()
	fmt.Fprintf(
		&buf,
		"xref\n0 3\n0000000000 65535 f \n%010d 00000 n \n%010d 00000 n \ntrailer\n<< /Size 3 /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n",
		off1,
		off2,
		xrefOff,
	)
	return buf.Bytes()
}

type stubQPDFRegistry struct{}

func (stubQPDFRegistry) Path(name string) (string, bool) {
	if name == pdf.EngineQPDF {
		return "/usr/bin/qpdf", true
	}
	return "", false
}

func (stubQPDFRegistry) Has(name string) bool { return name == pdf.EngineQPDF }

type stubQPDFRunner struct {
	encrypted bool
	npagesOut string
	calls     [][]string
}

func (s *stubQPDFRunner) Run(_ context.Context, cmd engine.Command) (engine.Result, error) {
	s.calls = append(s.calls, slices.Clone(cmd.Args))
	if len(cmd.Args) > 0 && cmd.Args[0] == "--is-encrypted" {
		if s.encrypted {
			return engine.Result{ExitCode: 0}, nil
		}
		return engine.Result{ExitCode: 2}, &engine.ExitError{Code: 2}
	}
	if len(cmd.Args) > 0 && cmd.Args[0] == "--show-npages" {
		if cmd.Stdout != nil {
			_, _ = cmd.Stdout.Write([]byte(s.npagesOut))
		}
		return engine.Result{ExitCode: 0}, nil
	}
	return engine.Result{ExitCode: 2}, &engine.ExitError{Code: 2}
}

func TestCountPDFPagesQPDFRunnerPath(t *testing.T) {
	runner := &stubQPDFRunner{npagesOut: "17\n"}
	got, err := countPDFPagesQPDF(t.Context(), stubQPDFRegistry{}, runner, "/usr/bin/qpdf", t.TempDir(), "probe.pdf")
	if err != nil {
		t.Fatalf("countPDFPagesQPDF: %v", err)
	}
	if got != 17 {
		t.Errorf("countPDFPagesQPDF = %d, want 17", got)
	}
	if len(runner.calls) != 2 || runner.calls[1][0] != "--show-npages" {
		t.Errorf("unexpected qpdf calls: %v", runner.calls)
	}

	encRunner := &stubQPDFRunner{encrypted: true}
	if _, err := countPDFPagesQPDF(
		t.Context(),
		stubQPDFRegistry{},
		encRunner,
		"/usr/bin/qpdf",
		t.TempDir(),
		"probe.pdf",
	); !errors.Is(
		err,
		pdf.ErrEncrypted,
	) {
		t.Errorf("encrypted qpdf err = %v, want pdf.ErrEncrypted", err)
	}
}

// The Average and Paeth filters are undone in byte arithmetic, which has to
// wrap exactly as the PNG specification's does.
func TestPNGPredictorUndoesAverageAndPaeth(t *testing.T) {
	// Two rows of two bytes: the second is filtered against the first.
	first := []byte{200, 250}
	want := []byte{255, 3}

	average := []byte{
		want[0] - byte((0+int(first[0]))/2),
		want[1] - byte((int(want[0])+int(first[1]))/2),
	}
	paeth := []byte{
		want[0] - paethPredictor(0, first[0], 0),
		want[1] - paethPredictor(want[0], first[1], first[0]),
	}

	for filter, row := range map[byte][]byte{3: average, 4: paeth} {
		data := append([]byte{0, first[0], first[1], filter}, row...)

		got, err := applyDecodeParms(data, pdfDict{"Predictor": int64(12), "Columns": int64(2)})
		if err != nil {
			t.Fatalf("filter %d: %v", filter, err)
		}

		if !bytes.Equal(got, []byte{first[0], first[1], want[0], want[1]}) {
			t.Errorf("filter %d: got %v", filter, got)
		}
	}
}
