package archive_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"hash/crc32"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/AlexGalhardo/transylo/internal/archive"
)

// The fixtures come from libarchive; see testdata/rar/README.md. The expected
// digests are of what 7-Zip extracts from the same files.
func TestExtractRarReadsStoredCompressedAndSolidArchives(t *testing.T) {
	t.Parallel()

	four := map[string]string{
		"test1.bin": "7d89f86f9f69d744ffff3fc043e15bf89fc3ffc134ffcbb31d164a99bb8b67b0",
		"test2.bin": "f81e6fceeeab366306b23466bf6bb3aac2875e0906dc20a8652be0696ceb15a2",
		"test3.bin": "5e621f2b6ce8fed758c3df8221f994eda55d1e432c7cc4349c34a30ec2e1c43d",
		"test4.bin": "2627f40180217252956edb9a426e8d3e344adaf89019d3bccbe04f6c3416dcdd",
	}

	for name, want := range map[string]map[string]string{
		"rar5_stored.rar": {
			"helloworld.txt": "fef9ad8cf601b43f76c6320075f62267c6e5c0a526d750a70b80c919a4a0aad8",
		},
		"rar5_compressed.rar": {
			"test.bin": "588870a2dade35c2650fbb7898c9a9c7f21fce7c281198604e8d0c9737f2c375",
		},
		"rar5_multiple_files.rar":       four,
		"rar5_multiple_files_solid.rar": four,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			got, _, err := extractBytes(t, fixture(t, "rar", name))
			if err != nil {
				t.Fatal(err)
			}

			if got.Format != archive.FormatRar {
				t.Errorf("Format = %q, want %q", got.Format, archive.FormatRar)
			}

			have := contents(t, got)
			if len(have) != len(want) {
				t.Fatalf("extracted %d files, want %d", len(have), len(want))
			}

			for entry, digest := range want {
				sum := sha256.Sum256([]byte(have[entry]))
				if hex.EncodeToString(sum[:]) != digest {
					t.Errorf("%s holds the wrong bytes", entry)
				}
			}
		})
	}
}

func TestExtractRarRefusals(t *testing.T) {
	t.Parallel()

	for name, words := range map[string]string{
		"rar5_symlink.rar":             "link or a device",
		"rar5_hardlink.rar":            "link or a device",
		"rar5_encrypted.rar":           "password",
		"rar5_encrypted_filenames.rar": "password",
		"rar5_multiarchive.part01.rar": "split",
		"rar4.rar":                     "rar 4",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			_, _, err := extractBytes(t, fixture(t, "rar", name))
			refusedWith(t, err, words)
		})
	}
}

// rarFile is one member of a RAR 5 archive built by rar5: a stored entry, with
// the header fields a hostile archive would lie in. The layout is the one in
// https://www.rarlab.com/technote.htm; 7-Zip reads what it produces.
type rarFile struct {
	name string
	body string
	// declared is the unpacked size the header states; -1 states the truth.
	declared int64
	// mode is the unix st_mode; 0 means a regular file.
	mode uint64
	// compression is the compression information field; 0 is a stored entry.
	compression uint64
}

func rar5(files ...rarFile) []byte {
	out := []byte("Rar!\x1a\x07\x01\x00")

	block := func(header []byte) {
		sized := append(binary.AppendUvarint(nil, uint64(len(header))), header...)
		out = append(binary.LittleEndian.AppendUint32(out, crc32.ChecksumIEEE(sized)), sized...)
	}

	block([]byte{1, 0, 0}) // the archive header

	for _, f := range files {
		declared, mode := f.declared, f.mode
		if declared < 0 {
			declared = int64(len(f.body))
		}

		if mode == 0 {
			mode = 0o100644
		}

		h := []byte{2, 2} // a file block that has data
		h = binary.AppendUvarint(h, uint64(len(f.body)))
		h = append(h, 4) // the checksum is present
		h = binary.AppendUvarint(h, uint64(declared))
		h = binary.AppendUvarint(h, mode)
		h = binary.LittleEndian.AppendUint32(h, crc32.ChecksumIEEE([]byte(f.body)))
		h = binary.AppendUvarint(h, f.compression)
		h = append(h, 1) // written on unix
		h = binary.AppendUvarint(h, uint64(len(f.name)))
		block(append(h, f.name...))

		out = append(out, f.body...)
	}

	block([]byte{5, 0, 0}) // the end of the archive

	return out
}

func TestExtractRarNeverUsesANameAsAPathAndNumbersCollisions(t *testing.T) {
	t.Parallel()

	got, dest, err := extractBytes(t, rar5(
		rarFile{name: "../../passwd", body: "one", declared: -1},
		rarFile{name: `..\..\passwd`, body: "two", declared: -1},
		rarFile{name: "/etc/passwd", body: "three", declared: -1},
	))
	if err != nil {
		t.Fatal(err)
	}

	sameContents(t, got, map[string]string{"passwd": "one", "passwd-2": "two", "passwd-3": "three"})

	for _, e := range got.Entries {
		if filepath.Dir(e.Path) != dest {
			t.Errorf("%s landed in %s", e.Name, filepath.Dir(e.Path))
		}
	}
}

func TestExtractRarRefusesDevicesAndSpecialFiles(t *testing.T) {
	t.Parallel()

	for name, mode := range map[string]uint64{
		"character device": 0o020666,
		"block device":     0o060660,
		"fifo":             0o010644,
		"socket":           0o140644,
		"symlink":          0o120777,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			_, _, err := extractBytes(t, rar5(rarFile{name: "node", mode: mode, declared: -1}))
			refusedWith(t, err, "link or a device")
		})
	}
}

func TestExtractRarCapsWhatItWillUnpack(t *testing.T) {
	t.Parallel()

	t.Run("declared total", func(t *testing.T) {
		t.Parallel()

		// The two declare one byte over the cap between them.
		_, _, err := extractBytes(t, rar5(
			rarFile{name: "a", body: "x", declared: -1},
			rarFile{name: "b", body: "x", declared: archive.MaxTotalBytes},
		))
		wantLimit(t, err, "total size")
	})

	t.Run("entries", func(t *testing.T) {
		t.Parallel()

		files := make([]rarFile, 0, archive.MaxEntries+1)
		for i := range archive.MaxEntries + 1 {
			files = append(files, rarFile{name: "f" + strconv.Itoa(i), body: "x", declared: -1})
		}

		_, _, err := extractBytes(t, rar5(files...))
		wantLimit(t, err, "entries")
	})

	// Dictionary 128 KiB << 10 = 128 MiB, on a member big enough to keep it.
	t.Run("dictionary", func(t *testing.T) {
		t.Parallel()

		_, _, err := extractBytes(t, rar5(rarFile{
			name: "a", body: "x", declared: 200 << 20, compression: 3<<7 | 10<<10,
		}))
		wantLimit(t, err, "dictionary size")
	})
}

func TestExtractRarRefusesASizeThatLies(t *testing.T) {
	t.Parallel()

	for name, declared := range map[string]int64{"more": 100, "less": 2} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			_, _, err := extractBytes(t, rar5(rarFile{name: "a", body: "hello", declared: declared}))
			refusedWith(t, err, "damaged")
		})
	}
}

func TestExtractRarRefusesDamageAsAnError(t *testing.T) {
	t.Parallel()

	whole := fixture(t, "rar", "rar5_multiple_files.rar")

	for name, raw := range map[string][]byte{
		"signature only": whole[:8],
		"truncated":      whole[:len(whole)/2],
		"header flipped": bytes.Replace(whole, []byte("test1.bin"), []byte("tesT1.bin"), 1),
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

func TestExtractStopsWhenTheContextIsCancelled(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	for format, name := range map[string]string{"7z": "lzma2-solid.7z", "rar": "rar5_multiple_files_solid.rar"} {
		src := filepath.Join("testdata", format, name)

		dest := t.TempDir()

		if _, err := archive.Extract(ctx, dest, src); !errors.Is(err, context.Canceled) {
			t.Errorf("%s: err = %v, want context.Canceled", name, err)
		}

		if names, _ := os.ReadDir(dest); len(names) != 0 {
			t.Errorf("%s: wrote %d files after being cancelled", name, len(names))
		}
	}
}
