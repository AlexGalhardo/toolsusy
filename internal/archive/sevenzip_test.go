package archive_test

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/AlexGalhardo/transylo/internal/archive"
)

// The text every fixture's b.txt holds; see testdata/7z/README.md.
func bText() string {
	var b strings.Builder
	for i := 1; i <= 40; i++ {
		fmt.Fprintf(&b, "line %d of a file that compresses well, well, well\n", i)
	}

	return b.String()
}

// extractBytes writes raw to a file and extracts it into a fresh directory.
func extractBytes(t *testing.T, raw []byte) (archive.ExtractResult, string, error) {
	t.Helper()

	src := filepath.Join(t.TempDir(), "input")
	if err := os.WriteFile(src, raw, 0o600); err != nil {
		t.Fatal(err)
	}

	dest := t.TempDir()

	got, err := archive.Extract(context.Background(), dest, src)

	return got, dest, err
}

func fixture(tb testing.TB, format, name string) []byte {
	tb.Helper()

	raw, err := os.ReadFile(filepath.Join("testdata", format, name))
	if err != nil {
		tb.Fatal(err)
	}

	return raw
}

// contents maps each extracted entry to its bytes.
func contents(t *testing.T, got archive.ExtractResult) map[string]string {
	t.Helper()

	out := map[string]string{}

	for _, e := range got.Entries {
		body, err := os.ReadFile(e.Path)
		if err != nil {
			t.Fatal(err)
		}

		if int64(len(body)) != e.Size {
			t.Errorf("%s: Size = %d, the file holds %d bytes", e.Name, e.Size, len(body))
		}

		out[e.Name] = string(body)
	}

	return out
}

func sameContents(t *testing.T, got archive.ExtractResult, want map[string]string) {
	t.Helper()

	have := contents(t, got)
	if len(have) != len(want) {
		t.Fatalf("extracted %d files, want %d", len(have), len(want))
	}

	for name, body := range want {
		if have[name] != body {
			t.Errorf("%s = %q, want %q", name, have[name], body)
		}
	}
}

// refusedWith asserts a refusal that names why, and that nothing was left behind
// outside what had already been written.
func refusedWith(t *testing.T, err error, words string) {
	t.Helper()

	message, ok := errors.AsType[interface {
		error
		Message() string
	}](err)
	if !ok {
		t.Fatalf("err = %v, want a refusal with a message", err)
	}

	if !strings.Contains(strings.ToLower(message.Message()), words) {
		t.Errorf("Message() = %q, want it to mention %q", message.Message(), words)
	}
}

func wantLimit(t *testing.T, err error, limit string) {
	t.Helper()

	got, ok := errors.AsType[*archive.LimitError](err)
	if !ok {
		t.Fatalf("err = %v, want a *LimitError", err)
	}

	if got.Limit != limit {
		t.Errorf("Limit = %q, want %q", got.Limit, limit)
	}
}

// patch7z rewrites the trailing header of a fixture and signs it again, which is
// how the hostile variants are made out of archives 7-Zip itself wrote.
func patch7z(t *testing.T, name string, old, replacement []byte) []byte {
	t.Helper()

	raw := fixture(t, "7z", name)
	offset := binary.LittleEndian.Uint64(raw[12:20])
	size := binary.LittleEndian.Uint64(raw[20:28])
	header := raw[32+offset : 32+offset+size]

	if n := bytes.Count(header, old); n != 1 {
		t.Fatalf("%s: % x occurs %d times in the header, want once", name, old, n)
	}

	header = bytes.Replace(header, old, replacement, 1)
	out := append(append([]byte(nil), raw[:32+offset]...), header...)

	binary.LittleEndian.PutUint64(out[20:28], uint64(len(header)))
	binary.LittleEndian.PutUint32(out[28:32], crc32.ChecksumIEEE(header))
	binary.LittleEndian.PutUint32(out[8:12], crc32.ChecksumIEEE(out[12:32]))

	return out
}

// utf16le spells an ASCII string the way a 7z header stores a name.
func utf16le(s string) []byte {
	out := make([]byte, 0, 2*len(s))
	for _, c := range []byte(s) {
		out = append(out, c, 0)
	}

	return out
}

func TestExtractSevenZipReadsEveryCodecItAllows(t *testing.T) {
	t.Parallel()

	three := map[string]string{"a.txt": "alpha\n", "a-2.txt": "beta\n", "b.txt": bText()}
	one := map[string]string{"b.txt": bText()}

	for name, want := range map[string]map[string]string{
		"lzma.7z": three, "ppmd.7z": three, "bzip2.7z": three, "deflate.7z": three, "copy.7z": three,
		"delta.7z": one, "bcj.7z": one, "bcj2.7z": one, "bigdict.7z": one,
		"plain-header-lzma.7z": one, "plain-header-ppmd.7z": one,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			got, _, err := extractBytes(t, fixture(t, "7z", name))
			if err != nil {
				t.Fatal(err)
			}

			if got.Format != archive.FormatSevenZip {
				t.Errorf("Format = %q, want %q", got.Format, archive.FormatSevenZip)
			}

			sameContents(t, got, want)
		})
	}
}

// One solid block, folders, an empty file and two members sharing a basename.
func TestExtractSevenZipSolidArchiveFlattensAndNumbers(t *testing.T) {
	t.Parallel()

	got, _, err := extractBytes(t, fixture(t, "7z", "lzma2-solid.7z"))
	if err != nil {
		t.Fatal(err)
	}

	sameContents(t, got, map[string]string{"a.txt": "alpha\n", "a-2.txt": "beta\n", "b.txt": bText(), "empty.txt": ""})

	if got.Skipped != 3 {
		t.Errorf("Skipped = %d, want the 3 folders", got.Skipped)
	}
}

func TestExtractSevenZipRefusals(t *testing.T) {
	t.Parallel()

	for name, words := range map[string]string{
		"encrypted.7z":        "password",
		"encrypted-header.7z": "password",
		"deflate64.7z":        "compression method",
		"split.7z.001":        "split",
		"folders-only.7z":     "no files",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			_, _, err := extractBytes(t, fixture(t, "7z", name))
			refusedWith(t, err, words)
		})
	}
}

func TestExtractSevenZipCapsEntriesAndTotalSize(t *testing.T) {
	t.Parallel()

	t.Run("entries", func(t *testing.T) {
		t.Parallel()

		_, _, err := extractBytes(t, fixture(t, "7z", "too-many.7z"))
		wantLimit(t, err, "entries")
	})

	t.Run("declared total", func(t *testing.T) {
		t.Parallel()

		_, dest, err := extractBytes(t, fixture(t, "7z", "bomb.7z"))
		wantLimit(t, err, "total size")

		if names, _ := os.ReadDir(dest); len(names) != 0 {
			t.Errorf("a declared bomb wrote %d files before being refused", len(names))
		}
	})
}

// Every decoder takes its memory from a property the archive states, so each is
// refused from that statement, before a decoder exists.
func TestExtractSevenZipRefusesAGreedyDecoder(t *testing.T) {
	t.Parallel()

	for name, raw := range map[string][]byte{
		"LZMA2 dictionary": patch7z(t, "plain-header.7z",
			[]byte{0x21, 0x21, 0x01, 0x00, 0x0c}, []byte{0x21, 0x21, 0x01, 0x28, 0x0c}),
		"LZMA dictionary": patch7z(t, "plain-header-lzma.7z",
			[]byte{0x5d, 0x00, 0x10, 0x00, 0x00}, []byte{0x5d, 0xff, 0xff, 0xff, 0xff}),
		"PPMd memory": patch7z(t, "plain-header-ppmd.7z",
			[]byte{0x05, 0x06, 0x00, 0x00, 0x01, 0x00}, []byte{0x05, 0x06, 0x00, 0x00, 0x00, 0x40}),
		// The index of a 7z is usually compressed itself, and its decoder is built
		// while the library opens the archive.
		"dictionary of the compressed header": patch7z(t, "lzma.7z",
			[]byte{0x5d, 0x00, 0x10, 0x00, 0x00}, []byte{0x5d, 0xff, 0xff, 0xff, 0xff}),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			_, _, err := extractBytes(t, raw)
			wantLimit(t, err, "dictionary size")
		})
	}
}

func TestExtractSevenZipCapsTheCompressedHeader(t *testing.T) {
	t.Parallel()

	raw := patch7z(t, "lzma.7z", []byte{0x0c, 0x80, 0x9e}, []byte{0x0c, 0xf0, 0x00, 0x00, 0x00, 0x40})

	_, _, err := extractBytes(t, raw)
	refusedWith(t, err, "index")
}

// The declared size and the checksum are claims; the bytes are what counts.
func TestExtractSevenZipRefusesAHeaderThatLies(t *testing.T) {
	t.Parallel()

	size := []byte{0x00, 0x0c, 0x06, 0x00}

	for name, raw := range map[string][]byte{
		"declares more than it holds": patch7z(t, "plain-header.7z", size, []byte{0x00, 0x0c, 0x07, 0x00}),
		"declares less than it holds": patch7z(t, "plain-header.7z", size, []byte{0x00, 0x0c, 0x05, 0x00}),
		"wrong checksum": patch7z(t, "plain-header.7z",
			[]byte{0x08, 0x0a, 0x01, 0x20}, []byte{0x08, 0x0a, 0x01, 0x21}),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			_, _, err := extractBytes(t, raw)
			refusedWith(t, err, "damaged")
		})
	}

	t.Run("declares more than the cap", func(t *testing.T) {
		t.Parallel()

		raw := patch7z(t, "plain-header.7z", size, []byte{0x00, 0x0c, 0xf0, 0x00, 0x00, 0x00, 0x40, 0x00})

		_, _, err := extractBytes(t, raw)
		wantLimit(t, err, "total size")
	})
}

func TestExtractSevenZipNeverUsesANameAsAPath(t *testing.T) {
	t.Parallel()

	for _, hostile := range []string{"../../passwd", `..\..\passwd`, "/etc//passwd"} {
		raw := patch7z(t, "plain-header.7z", utf16le("aa/bb/passwd"), utf16le(hostile))

		got, dest, err := extractBytes(t, raw)
		if err != nil {
			t.Fatalf("%s: %v", hostile, err)
		}

		if len(got.Entries) != 1 || got.Entries[0].Path != filepath.Join(dest, "passwd") {
			t.Errorf("%s: entries = %+v, want passwd inside the destination", hostile, got.Entries)
		}
	}
}

func TestExtractSevenZipRefusesLinksAndDevices(t *testing.T) {
	t.Parallel()

	plain := []byte{0x15, 0x06, 0x01, 0x00, 0x20, 0x00, 0x00, 0x00}

	for name, attributes := range map[string]uint32{
		"unix symlink":          0xa1ff8000,
		"character device":      0x21b68000,
		"block device":          0x61b68000,
		"fifo":                  0x11b68000,
		"socket":                0xc1b68000,
		"windows reparse point": 0x00000420,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			hostile := binary.LittleEndian.AppendUint32([]byte{0x15, 0x06, 0x01, 0x00}, attributes)

			_, dest, err := extractBytes(t, patch7z(t, "plain-header.7z", plain, hostile))
			refusedWith(t, err, "link or a device")

			if names, _ := os.ReadDir(dest); len(names) != 0 {
				t.Errorf("wrote %d files for a %s", len(names), name)
			}
		})
	}
}

func TestExtractSevenZipRefusesDamageAsAnError(t *testing.T) {
	t.Parallel()

	whole := fixture(t, "7z", "lzma2-solid.7z")

	for name, raw := range map[string][]byte{
		"truncated":        whole[:len(whole)/2],
		"signature only":   whole[:6],
		"header cut short": whole[:len(whole)-1],
		"payload flipped":  append(append(append([]byte(nil), whole[:40]...), ^whole[40]), whole[41:]...),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			_, _, err := extractBytes(t, raw)
			if err == nil {
				t.Fatal("extracted a damaged archive")
			}

			if _, ok := errors.AsType[interface {
				error
				Message() string
			}](err); !ok {
				t.Errorf("err = %v, want a refusal with a message", err)
			}
		})
	}
}
