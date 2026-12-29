package main

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math/big"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	pkcs12 "software.sslmate.com/src/go-pkcs12"
)

const (
	pdfOpenPassword  = "open123"
	pdfOwnerPassword = "owner456"
	certPassword     = "certpass123"
)

// seedPDF builds a valid n-page PDF document with a proper cross-reference
// table so qpdf and structural PDF tools accept it without repair warnings.
func seedPDF(pages int) []byte {
	if pages < 1 {
		pages = 1
	}

	var kids bytes.Buffer
	kids.WriteByte('[')
	for i := range pages {
		if i > 0 {
			kids.WriteByte(' ')
		}

		fmt.Fprintf(&kids, "%d 0 R", 3+i)
	}
	kids.WriteByte(']')

	objects := make([]string, 0, 2+pages)
	objects = append(
		objects,
		"<< /Type /Catalog /Pages 2 0 R >>",
		fmt.Sprintf("<< /Type /Pages /Kids %s /Count %d >>", kids.String(), pages),
	)

	for range pages {
		objects = append(
			objects,
			"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 200 200] /Resources << >> >>",
		)
	}

	var out bytes.Buffer
	offsets := make([]int, len(objects))
	out.WriteString("%PDF-1.4\n")

	for i, object := range objects {
		offsets[i] = out.Len()
		fmt.Fprintf(&out, "%d 0 obj\n%s\nendobj\n", i+1, object)
	}

	xref := out.Len()
	fmt.Fprintf(&out, "xref\n0 %d\n0000000000 65535 f \n", len(objects)+1)

	for _, offset := range offsets {
		fmt.Fprintf(&out, "%010d 00000 n \n", offset)
	}

	fmt.Fprintf(
		&out,
		"trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n",
		len(objects)+1,
		xref,
	)

	return out.Bytes()
}

func makePNG(width, height int, fg color.NRGBA) ([]byte, error) {
	img := image.NewNRGBA(image.Rect(0, 0, width, height))
	for y := range height {
		for x := range width {
			if (x/6+y/6)%2 == 0 {
				img.SetNRGBA(x, y, fg)
			}
		}
	}

	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, err
	}

	return buf.Bytes(), nil
}

func makeSpriteSheetPNG() ([]byte, error) {
	img := image.NewNRGBA(image.Rect(0, 0, 64, 32))
	// Two 32x32 sprite frames side-by-side.
	for y := 4; y < 28; y++ {
		for x := 4; x < 28; x++ {
			img.SetNRGBA(x, y, color.NRGBA{R: 0x3b, G: 0x82, B: 0xf6, A: 0xff})
		}

		for x := 36; x < 60; x++ {
			img.SetNRGBA(x, y, color.NRGBA{R: 0x22, G: 0xc5, B: 0x5e, A: 0xff})
		}
	}

	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, err
	}

	return buf.Bytes(), nil
}

func makeFramesZip(frame1, frame2 []byte) ([]byte, error) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)

	for name, body := range map[string][]byte{
		"frame_01.png": frame1,
		"frame_02.png": frame2,
	} {
		w, err := zw.Create(name)
		if err != nil {
			return nil, err
		}

		if _, err := w.Write(body); err != nil {
			return nil, err
		}
	}

	if err := zw.Close(); err != nil {
		return nil, err
	}

	return buf.Bytes(), nil
}

func makeSignerP12(password string) ([]byte, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}

	now := time.Now()
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1001),
		Subject: pkix.Name{
			CommonName:   "Toolsusy RPA Signer",
			Organization: []string{"Toolsusy QA"},
		},
		NotBefore: now.Add(-time.Hour),
		NotAfter:  now.Add(24 * time.Hour),
		KeyUsage:  x509.KeyUsageDigitalSignature | x509.KeyUsageContentCommitment,
	}

	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, key.Public(), key)
	if err != nil {
		return nil, err
	}

	cert, err := x509.ParseCertificate(der)
	if err != nil {
		return nil, err
	}

	return pkcs12.Modern.Encode(key, cert, nil, password)
}

// writeSeeds writes all real fixture files used by the exhaustive RPA suite.
func writeSeeds(dir string) error {
	sprite, err := makePNG(24, 24, color.NRGBA{R: 0x86, G: 0xab, B: 0xff, A: 0xff})
	if err != nil {
		return err
	}

	sprite2, err := makePNG(24, 24, color.NRGBA{R: 0x22, G: 0xc5, B: 0x5e, A: 0xff})
	if err != nil {
		return err
	}

	sheet, err := makeSpriteSheetPNG()
	if err != nil {
		return err
	}

	framesZip, err := makeFramesZip(sprite, sprite2)
	if err != nil {
		return err
	}

	signerP12, err := makeSignerP12(certPassword)
	if err != nil {
		return err
	}

	files := map[string][]byte{
		"sprite.png":      sprite,
		"spritesheet.png": sheet,
		"frames.zip":      framesZip,
		"sample.txt":      []byte("Toolsusy RPA QA seed text file.\nLine two.\n"),
		"cover.pdf":       seedPDF(1),
		"annex.pdf":       seedPDF(1),
		"multi.pdf":       seedPDF(2),
		"signer.p12":      signerP12,
	}

	for name, body := range files {
		if err := os.WriteFile(filepath.Join(dir, name), body, 0o600); err != nil {
			return err
		}
	}

	// Generate a real password-protected PDF for pdf-unlock when qpdf is installed.
	if qpdf, err := exec.LookPath("qpdf"); err == nil {
		cmd := exec.CommandContext(
			context.Background(),
			qpdf,
			"--encrypt", pdfOpenPassword, pdfOwnerPassword, "256", "--",
			filepath.Join(dir, "cover.pdf"),
			filepath.Join(dir, "protected.pdf"),
		)
		if out, err := cmd.CombinedOutput(); err != nil {
			return fmt.Errorf("seed protected.pdf: %w\n%s", err, out)
		}
	}

	// Generate tiny real media fixtures (clip.mp4 and tone.wav) when ffmpeg is installed.
	if ffmpeg, err := exec.LookPath("ffmpeg"); err == nil {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()

		clip := exec.CommandContext(
			ctx,
			ffmpeg,
			"-y",
			"-f", "lavfi", "-i", "testsrc=duration=1:size=64x64:rate=10",
			"-f", "lavfi", "-i", "sine=frequency=440:duration=1",
			"-c:v", "libx264", "-pix_fmt", "yuv420p", "-c:a", "aac", "-shortest",
			filepath.Join(dir, "clip.mp4"),
		)
		if out, err := clip.CombinedOutput(); err != nil {
			return fmt.Errorf("seed clip.mp4: %w\n%s", err, out)
		}

		tone := exec.CommandContext(
			ctx,
			ffmpeg,
			"-y",
			"-f", "lavfi", "-i", "sine=frequency=440:duration=1",
			"-ar", "44100", "-ac", "2",
			filepath.Join(dir, "tone.wav"),
		)
		if out, err := tone.CombinedOutput(); err != nil {
			return fmt.Errorf("seed tone.wav: %w\n%s", err, out)
		}
	}

	return nil
}
