package transcribe

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/AlexGalhardo/vukem/httpclient"
)

// Errors of the model store.
var (
	ErrUnknownModel  = errors.New("transcribe: unknown model")
	ErrModelMismatch = errors.New("transcribe: the download is not the expected model")
	ErrDownload      = errors.New("transcribe: the model could not be downloaded")
)

// Model is a whisper.cpp model in ggml format.
type Model struct {
	Name string
	// File is its name in the repository and on disk.
	File string
	// Size is the exact length in bytes, and SHA256 the hex digest.
	Size   int64
	SHA256 string
}

// The models are the files that whisper.cpp's models/download-ggml-model.sh
// fetches, from the repository it names, pinned to one revision:
// https://huggingface.co/ggerganov/whisper.cpp/tree/5359861c739e955e79d9a303bcbc70fb988958b1
//
// Sizes and SHA-256 are the ones that repository publishes for each file (the
// "lfs" object of https://huggingface.co/api/models/ggerganov/whisper.cpp/tree/main),
// read on 2026-12-28. The tiny file was downloaded then and matched both its
// SHA-256 and the SHA-1 in whisper.cpp's models/README.md.
const modelsURL = "https://huggingface.co/ggerganov/whisper.cpp/resolve/5359861c739e955e79d9a303bcbc70fb988958b1/"

var models = []Model{
	{
		Name: "tiny", File: "ggml-tiny.bin", Size: 77_691_713,
		SHA256: "be07e048e1e599ad46341c8d2a135645097a538221678b7acdd1b1919c6e1b21",
	},
	{
		Name: "base", File: "ggml-base.bin", Size: 147_951_465,
		SHA256: "60ed5bc3dd14eea856493d334349b405782ddcaf0028d4b5df4088345fba2efe",
	},
	{
		Name: "small", File: "ggml-small.bin", Size: 487_601_967,
		SHA256: "1be3a9b2063867b937e64e2ec7483364a79917e157fa98c5d94b5c1fffea987b",
	},
	{
		Name: "medium", File: "ggml-medium.bin", Size: 1_533_763_059,
		SHA256: "6c14d5adee5f86394037b4e4e8b59f1673b6cee10e3cf0b11bbdbee79c156208",
	},
	{
		Name: "large-v3-turbo", File: "ggml-large-v3-turbo.bin", Size: 1_624_555_275,
		SHA256: "1fc70f774d38eb169993ac391eea357ef47c88757ef72ee5943879b7e8e2bc69",
	},
}

// Models lists what a [Store] can install, smallest first.
func Models() []Model { return slices.Clone(models) }

// downloadTimeout bounds one model: 1.5 GiB at about 1 Mbit/s.
const downloadTimeout = 4 * time.Hour

// Store keeps the downloaded models in one directory.
type Store struct {
	dir     string
	baseURL string
	models  []Model
	// client is nil for one that only reaches public addresses.
	client *http.Client
}

// NewStore returns the store of dir, which is created by the first download.
func NewStore(dir string) (*Store, error) {
	if dir == "" {
		return nil, errors.New("transcribe: no directory for the models")
	}

	return &Store{dir: dir, baseURL: modelsURL, models: models}, nil
}

func (s *Store) find(name string) (Model, error) {
	i := slices.IndexFunc(s.models, func(m Model) bool { return m.Name == name })
	if i < 0 {
		return Model{}, fmt.Errorf("%w: %q", ErrUnknownModel, name)
	}

	return s.models[i], nil
}

// ModelDir is where the models are kept: TRANSCRIBE_MODEL_DIR, or "models"
// under the data directory of local mode (DATA_DIR), or storage/models.
func ModelDir(get func(key string) string) string {
	if dir := get("TRANSCRIBE_MODEL_DIR"); dir != "" {
		return dir
	}

	return filepath.Join(cmp.Or(get("DATA_DIR"), "storage"), "models")
}

// Installed returns the names of the installed models, smallest first.
func (s *Store) Installed() ([]string, error) {
	var names []string

	for _, m := range s.models {
		_, err := s.Path(m.Name)

		switch {
		case err == nil:
			names = append(names, m.Name)
		case !errors.Is(err, ErrModelMissing):
			return nil, err
		}
	}

	return names, nil
}

// Path returns the file of an installed model, or [ErrModelMissing]. It checks
// the size only; the checksum was verified when the file was installed.
func (s *Store) Path(name string) (string, error) {
	m, err := s.find(name)
	if err != nil {
		return "", err
	}

	path := filepath.Join(s.dir, m.File)

	info, err := os.Stat(path)

	switch {
	case errors.Is(err, fs.ErrNotExist):
		return "", fmt.Errorf("%w: %s", ErrModelMissing, name)
	case err != nil:
		return "", fmt.Errorf("transcribe: look for the model: %w", err)
	case !info.Mode().IsRegular() || info.Size() != m.Size:
		return "", fmt.Errorf("%w: %s is incomplete", ErrModelMissing, name)
	}

	return path, nil
}

// staleAfter is how long a partial file must have gone without a write to be
// taken as left behind by a download that died. A live one writes all the time.
const staleAfter = 15 * time.Minute

// removeAbandoned deletes the partial files of downloads that died before they
// could remove their own: killed, or a machine that lost power.
func (s *Store) removeAbandoned(ctx context.Context) {
	entries, err := os.ReadDir(s.dir)
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			slog.WarnContext(ctx, "transcribe: the model directory was not cleaned", "dir", s.dir, "error", err)
		}

		return
	}

	partial := func(name string) bool {
		return strings.HasSuffix(name, ".part") && slices.ContainsFunc(s.models, func(m Model) bool {
			return strings.HasPrefix(name, m.File+".")
		})
	}

	for _, e := range entries {
		if !partial(e.Name()) {
			continue
		}

		info, err := e.Info()
		if err != nil || time.Since(info.ModTime()) < staleAfter {
			continue
		}

		if err := os.Remove(filepath.Join(s.dir, e.Name())); err != nil && !errors.Is(err, fs.ErrNotExist) {
			slog.WarnContext(ctx, "transcribe: abandoned download not removed", "file", e.Name(), "error", err)
		}
	}
}

// counter tells progress how many of total bytes have gone through it.
type counter struct {
	done, total int64
	progress    func(done, total int64)
}

// Write implements io.Writer.
func (c *counter) Write(p []byte) (int, error) {
	c.done += int64(len(p))
	c.progress(min(c.done, c.total), c.total)

	return len(p), nil
}

// Download installs a model and returns its file, doing nothing when it is
// there already. It is the only thing here that uses the network. The bytes go
// to a partial file that takes the model's name only once size and checksum
// match; ctx cancels it, and partial files left by a download that died are
// removed first.
//
// progress, when not nil, is told how many bytes have arrived. It is called
// for every block read, so a caller that draws something should throttle.
func (s *Store) Download(ctx context.Context, name string, progress func(done, total int64)) (path string, err error) {
	m, err := s.find(name)
	if err != nil {
		return "", err
	}

	s.removeAbandoned(ctx)

	if path, err = s.Path(name); !errors.Is(err, ErrModelMissing) {
		return path, err
	}

	if err := os.MkdirAll(s.dir, 0o700); err != nil {
		return "", fmt.Errorf("transcribe: create the model directory: %w", err)
	}

	client := s.client
	if client == nil {
		client = httpclient.Safe(httpclient.Options{Timeout: 30 * time.Second, MaxBody: m.Size})
		// The 30 seconds bound connecting and the headers, not the body.
		client.Timeout = downloadTimeout
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.baseURL+m.File, http.NoBody)
	if err != nil {
		return "", fmt.Errorf("%w: %w", ErrDownload, err)
	}

	resp, err := client.Do(req)
	if errors.Is(err, httpclient.ErrBodyTooLarge) {
		return "", fmt.Errorf("%w: %s is larger than %d bytes", ErrModelMismatch, name, m.Size)
	}

	if err != nil {
		return "", fmt.Errorf("%w: %w", ErrDownload, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("%w: the server answered %s", ErrDownload, resp.Status)
	}

	if resp.ContentLength >= 0 && resp.ContentLength != m.Size {
		return "", fmt.Errorf("%w: %s is announced as %d bytes, not %d",
			ErrModelMismatch, name, resp.ContentLength, m.Size)
	}

	body := io.Reader(resp.Body)
	if progress != nil {
		body = io.TeeReader(body, &counter{total: m.Size, progress: progress})
	}

	return s.install(m, body)
}

func (s *Store) install(m Model, body io.Reader) (path string, err error) {
	part, err := os.CreateTemp(s.dir, m.File+".*.part")
	if err != nil {
		return "", fmt.Errorf("transcribe: create the partial file: %w", err)
	}

	installed := false

	defer func() {
		if installed {
			return
		}

		// Closed already on some paths; the removal is what matters.
		closeErr := part.Close()
		if errors.Is(closeErr, fs.ErrClosed) {
			closeErr = nil
		}

		err = errors.Join(err, closeErr, os.Remove(part.Name()))
	}()

	sum := sha256.New()

	// One byte over the size is enough to know the body is too long.
	n, err := io.Copy(io.MultiWriter(part, sum), io.LimitReader(body, m.Size+1))

	switch {
	// A body cut short of its announced length, or longer than the client takes.
	case errors.Is(err, io.ErrUnexpectedEOF), errors.Is(err, httpclient.ErrBodyTooLarge):
		return "", fmt.Errorf("%w: %s: %w", ErrModelMismatch, m.Name, err)
	case err != nil:
		return "", fmt.Errorf("%w: %w", ErrDownload, err)
	case n != m.Size:
		return "", fmt.Errorf("%w: %s has %d bytes or more, not %d", ErrModelMismatch, m.Name, n, m.Size)
	case hex.EncodeToString(sum.Sum(nil)) != m.SHA256:
		return "", fmt.Errorf("%w: %s fails its checksum", ErrModelMismatch, m.Name)
	}

	if err := part.Sync(); err != nil {
		return "", fmt.Errorf("transcribe: write the model: %w", err)
	}

	if err := part.Close(); err != nil {
		return "", fmt.Errorf("transcribe: write the model: %w", err)
	}

	path = filepath.Join(s.dir, m.File)
	if err := os.Rename(part.Name(), path); err != nil {
		return "", fmt.Errorf("transcribe: install the model: %w", err)
	}

	installed = true

	return path, nil
}
