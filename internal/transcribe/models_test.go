package transcribe_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/AlexGalhardo/vukem/httpclient"

	"github.com/AlexGalhardo/transylo/internal/transcribe"
)

const weights = "lmgg fake weights"

func fakeModel() transcribe.Model {
	sum := sha256.Sum256([]byte(weights))

	return transcribe.Model{
		Name: "fake", File: "ggml-fake.bin", Size: int64(len(weights)), SHA256: hex.EncodeToString(sum[:]),
	}
}

func newStore(t *testing.T, handler http.HandlerFunc) (*transcribe.Store, string) {
	t.Helper()

	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	dir := filepath.Join(t.TempDir(), "models")

	s, err := transcribe.NewStore(dir)
	if err != nil {
		t.Fatal(err)
	}

	transcribe.UseTestSource(s, server.URL+"/", server.Client(), fakeModel())

	return s, dir
}

func serve(body string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(body)) }
}

func TestTheModelListIsTheAgreedOne(t *testing.T) {
	t.Parallel()

	var names []string

	for _, m := range transcribe.Models() {
		names = append(names, m.Name)

		if m.File != "ggml-"+m.Name+".bin" || m.Size < 70<<20 || m.Size > 2<<30 {
			t.Errorf("model %+v", m)
		}

		if sum, err := hex.DecodeString(m.SHA256); err != nil || len(sum) != sha256.Size {
			t.Errorf("%s: checksum %q", m.Name, m.SHA256)
		}
	}

	if want := []string{"tiny", "base", "small", "medium", "large-v3-turbo"}; !slices.Equal(names, want) {
		t.Errorf("names = %q", names)
	}

	// The list cannot be changed from outside.
	transcribe.Models()[0].SHA256 = ""

	if transcribe.Models()[0].SHA256 == "" {
		t.Error("Models returns the list itself")
	}
}

func TestDownloadInstallsAVerifiedModelOnce(t *testing.T) {
	t.Parallel()

	var requests atomic.Int32

	s, dir := newStore(t, func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)

		if r.URL.Path != "/ggml-fake.bin" {
			http.NotFound(w, r)

			return
		}

		_, _ = w.Write([]byte(weights))
	})

	if _, err := s.Path("fake"); !errors.Is(err, transcribe.ErrModelMissing) {
		t.Errorf("before download: %v", err)
	}

	if requests.Load() != 0 {
		t.Error("asking for a path downloaded something")
	}

	for range 2 {
		path, err := s.Download(t.Context(), "fake", nil)
		if err != nil {
			t.Fatal(err)
		}

		got, err := os.ReadFile(path)
		if err != nil || string(got) != weights || path != filepath.Join(dir, "ggml-fake.bin") {
			t.Errorf("%s holds %q (%v)", path, got, err)
		}
	}

	if requests.Load() != 1 {
		t.Errorf("requests = %d", requests.Load())
	}

	if _, err := s.Path("fake"); err != nil {
		t.Error(err)
	}

	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 {
		t.Errorf("entries = %v (%v)", entries, err)
	}
}

func TestAModelOfTheWrongSizeIsNotInstalled(t *testing.T) {
	t.Parallel()

	s, dir := newStore(t, serve(weights))
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(dir, "ggml-fake.bin"), []byte("cut"), 0o600); err != nil {
		t.Fatal(err)
	}

	if _, err := s.Path("fake"); !errors.Is(err, transcribe.ErrModelMissing) {
		t.Errorf("err = %v", err)
	}

	if _, err := s.Download(t.Context(), "fake", nil); err != nil {
		t.Fatal(err)
	}

	if _, err := s.Path("fake"); err != nil {
		t.Error(err)
	}
}

func TestDownloadRefusesWhatItCannotVerify(t *testing.T) {
	t.Parallel()

	// chunked sends no Content-Length, so only counting the bytes can tell.
	chunked := func(body string) http.HandlerFunc {
		return func(w http.ResponseWriter, _ *http.Request) {
			w.(http.Flusher).Flush()

			_, _ = w.Write([]byte(body))
		}
	}

	tests := map[string]struct {
		handler http.HandlerFunc
		want    error
	}{
		"other content": {serve("lmgg fake weightz"), transcribe.ErrModelMismatch},
		"longer":        {chunked(weights + "more"), transcribe.ErrModelMismatch},
		"shorter":       {chunked(weights[:4]), transcribe.ErrModelMismatch},
		"announced":     {serve(weights + "more"), transcribe.ErrModelMismatch},
		"not found":     {http.NotFound, transcribe.ErrDownload},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			s, dir := newStore(t, tt.handler)

			if _, err := s.Download(t.Context(), "fake", nil); !errors.Is(err, tt.want) {
				t.Errorf("err = %v, want %v", err, tt.want)
			}

			assertEmpty(t, dir)
		})
	}
}

func TestDownloadCanBeCancelled(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())

	s, dir := newStore(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(weights[:4]))
		w.(http.Flusher).Flush()

		cancel()
		<-r.Context().Done()
	})

	if _, err := s.Download(ctx, "fake", nil); !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v", err)
	}

	assertEmpty(t, dir)
}

func TestTheStoreKnowsOnlyItsList(t *testing.T) {
	t.Parallel()

	s, _ := newStore(t, serve(weights))

	for _, name := range []string{"", "large-v2", "../fake"} {
		if _, err := s.Path(name); !errors.Is(err, transcribe.ErrUnknownModel) {
			t.Errorf("Path(%q) = %v", name, err)
		}

		if _, err := s.Download(t.Context(), name, nil); !errors.Is(err, transcribe.ErrUnknownModel) {
			t.Errorf("Download(%q) = %v", name, err)
		}
	}

	if _, err := transcribe.NewStore(""); err == nil {
		t.Error("a store without a directory")
	}
}

func TestDownloadReportsItsProgress(t *testing.T) {
	t.Parallel()

	s, _ := newStore(t, serve(weights))

	var seen []int64

	if _, err := s.Download(t.Context(), "fake", func(done, total int64) {
		if total != int64(len(weights)) {
			t.Errorf("total = %d", total)
		}

		seen = append(seen, done)
	}); err != nil {
		t.Fatal(err)
	}

	if len(seen) == 0 || !slices.IsSorted(seen) || seen[len(seen)-1] != int64(len(weights)) {
		t.Errorf("progress = %v", seen)
	}
}

// A download whose process was killed leaves its partial file behind: the next
// one removes it, and leaves alone a partial file that is still being written
// and files that are not partial downloads of a model.
func TestDownloadRemovesAbandonedPartialFiles(t *testing.T) {
	t.Parallel()

	s, dir := newStore(t, serve(weights))
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}

	old := time.Now().Add(-time.Hour)
	files := map[string]time.Time{
		"ggml-fake.bin.111.part": old,
		"ggml-fake.bin.222.part": time.Now(),
		"notes.part":             old,
	}

	for name, at := range files {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte("cut"), 0o600); err != nil {
			t.Fatal(err)
		}

		if err := os.Chtimes(path, at, at); err != nil {
			t.Fatal(err)
		}
	}

	// Twice: the cleanup also runs when the model is already installed.
	for range 2 {
		if _, err := s.Download(t.Context(), "fake", nil); err != nil {
			t.Fatal(err)
		}

		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}

		var names []string
		for _, e := range entries {
			names = append(names, e.Name())
		}

		want := []string{"ggml-fake.bin", "ggml-fake.bin.222.part", "notes.part"}
		if !slices.Equal(names, want) {
			t.Errorf("names = %q, want %q", names, want)
		}

		if err := os.WriteFile(filepath.Join(dir, "ggml-fake.bin.111.part"), nil, 0o600); err != nil {
			t.Fatal(err)
		}

		if err := os.Chtimes(filepath.Join(dir, "ggml-fake.bin.111.part"), old, old); err != nil {
			t.Fatal(err)
		}
	}
}

// The default client must not reach internal addresses, redirects included.
func TestTheDefaultClientRefusesInternalAddresses(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(serve(weights))
	t.Cleanup(server.Close)

	s, err := transcribe.NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	transcribe.UseTestSource(s, server.URL+"/", nil, fakeModel())

	if _, err := s.Download(t.Context(), "fake", nil); !errors.Is(err, httpclient.ErrBlockedAddress) {
		t.Errorf("err = %v", err)
	}
}

func TestInstalledListsOnlyCompleteModels(t *testing.T) {
	t.Parallel()

	s, dir := newStore(t, serve(weights))

	got, err := s.Installed()
	if err != nil || len(got) != 0 {
		t.Errorf("before the directory exists: %v, %v", got, err)
	}

	if _, err := s.Download(t.Context(), "fake", nil); err != nil {
		t.Fatal(err)
	}

	if got, err = s.Installed(); err != nil || !slices.Equal(got, []string{"fake"}) {
		t.Errorf("installed = %v, %v", got, err)
	}

	if err := os.WriteFile(filepath.Join(dir, "ggml-fake.bin"), []byte("cut"), 0o600); err != nil {
		t.Fatal(err)
	}

	if got, err = s.Installed(); err != nil || len(got) != 0 {
		t.Errorf("an incomplete model is listed: %v, %v", got, err)
	}
}

func TestModelDirFollowsTheConfiguration(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		env  map[string]string
		want string
	}{
		"nothing set": {want: filepath.Join("storage", "models")},
		"local mode":  {env: map[string]string{"DATA_DIR": "data"}, want: filepath.Join("data", "models")},
		"its own setting wins": {
			env:  map[string]string{"DATA_DIR": "data", "TRANSCRIBE_MODEL_DIR": "elsewhere"},
			want: "elsewhere",
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			if got := transcribe.ModelDir(func(key string) string { return tt.env[key] }); got != tt.want {
				t.Errorf("ModelDir = %q, want %q", got, tt.want)
			}
		})
	}
}
