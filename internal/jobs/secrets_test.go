package jobs_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/AlexGalhardo/vukem/crypt"
	"github.com/AlexGalhardo/vukem/orm"
	"github.com/AlexGalhardo/vukem/queue"
	"github.com/AlexGalhardo/vukem/ulid"

	"github.com/AlexGalhardo/toolsusy/app/models"
	"github.com/AlexGalhardo/toolsusy/internal/jobs"
)

type secretTestTool struct {
	name      string
	run       func(ctx context.Context, w jobs.Work) (jobs.Outcome, error)
	finalized atomic.Int32
	onFinal   func(ctx context.Context, conversionID string) error
}

func (t *secretTestTool) Name() string         { return t.name }
func (*secretTestTool) Ability() string        { return "pdf:security" }
func (*secretTestTool) Timeout() time.Duration { return time.Minute }
func (*secretTestTool) SecretOptions() bool    { return true }
func (t *secretTestTool) Run(ctx context.Context, w jobs.Work) (jobs.Outcome, error) {
	return t.run(ctx, w)
}

func (t *secretTestTool) Finalize(ctx context.Context, conversionID string) error {
	t.finalized.Add(1)
	if t.onFinal != nil {
		return t.onFinal(ctx, conversionID)
	}

	return nil
}

func testEncrypter(t *testing.T) *crypt.Encrypter {
	t.Helper()

	key := make([]byte, crypt.KeySize)
	for i := range key {
		key[i] = byte(i + 1)
	}

	enc, err := crypt.New(key)
	if err != nil {
		t.Fatalf("crypt.New: %v", err)
	}

	return enc
}

func newSecretPipeline(t *testing.T, tl jobs.Tool, enc *crypt.Encrypter) (*jobs.Store, *jobs.Pipeline, *queue.Queue) {
	t.Helper()

	db := openDB(t)
	clk := newClock()

	store, err := jobs.NewStore(jobs.StoreOptions{
		DB:        db,
		IDs:       ulid.NewGenerator(),
		ResultTTL: resultTTL,
		Crypt:     enc,
		Now:       clk.Now,
	})
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}

	q := queue.New(queue.NewMemory(), nil)
	q.SetClock(clk.Now)

	if d, ok := q.Driver().(queue.Clock); ok {
		d.SetClock(clk.Now)
	}

	pipe, err := jobs.NewPipeline(jobs.PipelineOptions{
		Store:    store,
		Queue:    func() (*queue.Queue, error) { return q, nil },
		Tools:    []jobs.Tool{tl},
		WorkRoot: t.TempDir(),
		Now:      clk.Now,
	})
	if err != nil {
		t.Fatalf("NewPipeline: %v", err)
	}

	if err := q.Register(pipe.Registration()); err != nil {
		t.Fatalf("q.Register: %v", err)
	}

	return store, pipe, q
}

func runQueue(t *testing.T, q *queue.Queue) {
	t.Helper()

	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()

	if err := q.Work(ctx, queue.WorkOptions{StopWhenEmpty: true, Concurrency: 1}); err != nil {
		t.Fatalf("queue.Work: %v", err)
	}
}

func rawDBOptions(t *testing.T, store *jobs.Store, id string) string {
	t.Helper()

	row, err := store.Find(t.Context(), owner, id)
	if err != nil {
		t.Fatalf("Find(%s): %v", id, err)
	}

	return string(row.Options.V)
}

func TestSecretOptionsAreEncryptedWhilePendingAndScrubbedOnFinish(t *testing.T) {
	t.Parallel()

	const secret = "super-secret-pdf-passphrase-42"

	var sawOptions string

	tl := &secretTestTool{
		name: "pdf-protect",
		run: func(_ context.Context, w jobs.Work) (jobs.Outcome, error) {
			sawOptions = string(w.Options)

			return jobs.Outcome{BytesOut: 128, Note: "Protected."}, nil
		},
	}

	store, pipe, q := newSecretPipeline(t, tl, testEncrypter(t))

	rawIn := json.RawMessage(`{"owner_password":"` + secret + `","user_password":"open-secret"}`)

	created, _, err := pipe.Submit(t.Context(), jobs.Submission{
		UserID:  owner,
		Tool:    tl.Name(),
		Options: rawIn,
		BytesIn: 64,
	})
	if err != nil {
		t.Fatalf("Submit: %v", err)
	}

	// While pending, the DB row must hold ciphertext, never the plaintext password.
	storedPending := rawDBOptions(t, store, created.ID)
	if strings.Contains(storedPending, secret) || strings.Contains(storedPending, "open-secret") {
		t.Fatalf("pending conversions.options contains plaintext password: %s", storedPending)
	}

	if !strings.Contains(storedPending, `"__enc"`) {
		t.Fatalf("pending conversions.options is not an encrypted envelope: %s", storedPending)
	}

	if tl.finalized.Load() != 0 {
		t.Fatalf("finalizer ran before settlement")
	}

	runQueue(t, q)

	if sawOptions != string(rawIn) {
		t.Fatalf("tool saw options %q, want %q", sawOptions, rawIn)
	}

	// After finishing, options must be blanked to "{}".
	if got := rawDBOptions(t, store, created.ID); got != "{}" {
		t.Fatalf("finished conversions.options = %q, want {}", got)
	}

	if tl.finalized.Load() != 1 {
		t.Fatalf("finalizer ran %d times, want 1", tl.finalized.Load())
	}
}

func TestSecretOptionsAreScrubbedOnFailureAndCancel(t *testing.T) {
	t.Parallel()

	t.Run("permanent failure", func(t *testing.T) {
		t.Parallel()

		const secret = "wrong-p12-passphrase"

		tl := &secretTestTool{
			name: "pdf-sign",
			run: func(_ context.Context, _ jobs.Work) (jobs.Outcome, error) {
				return jobs.Outcome{}, jobs.Refuse(jobs.UnsupportedInput, errors.New("bad password"),
					"Wrong password.", "wrong password")
			},
		}

		store, pipe, q := newSecretPipeline(t, tl, testEncrypter(t))

		created, _, err := pipe.Submit(t.Context(), jobs.Submission{
			UserID:  owner,
			Tool:    tl.Name(),
			Options: json.RawMessage(`{"password":"` + secret + `"}`),
			BytesIn: 64,
		})
		if err != nil {
			t.Fatalf("Submit: %v", err)
		}

		if strings.Contains(rawDBOptions(t, store, created.ID), secret) {
			t.Fatal("pending options leaked secret")
		}

		runQueue(t, q)

		if got := rawDBOptions(t, store, created.ID); got != "{}" {
			t.Fatalf("errored conversions.options = %q, want {}", got)
		}

		if tl.finalized.Load() != 1 {
			t.Fatalf("finalizer ran %d times, want 1", tl.finalized.Load())
		}
	})

	t.Run("cancel while pending", func(t *testing.T) {
		t.Parallel()

		const secret = "cancel-me-secret"

		tl := &secretTestTool{
			name: "pdf-unlock",
			run: func(_ context.Context, _ jobs.Work) (jobs.Outcome, error) {
				return jobs.Outcome{}, nil
			},
		}

		store, pipe, _ := newSecretPipeline(t, tl, testEncrypter(t))

		created, _, err := pipe.Submit(t.Context(), jobs.Submission{
			UserID:  owner,
			Tool:    tl.Name(),
			Options: json.RawMessage(`{"password":"` + secret + `"}`),
			BytesIn: 64,
		})
		if err != nil {
			t.Fatalf("Submit: %v", err)
		}

		cancelled, err := store.Cancel(t.Context(), owner, created.ID)
		if err != nil || !cancelled {
			t.Fatalf("Cancel = (%v, %v), want (true, nil)", cancelled, err)
		}

		if got := rawDBOptions(t, store, created.ID); got != "{}" {
			t.Fatalf("cancelled conversions.options = %q, want {}", got)
		}

		if tl.finalized.Load() != 1 {
			t.Fatalf("finalizer ran %d times, want 1", tl.finalized.Load())
		}
	})
}

func TestSecretToolFailsClosedWithoutEncrypter(t *testing.T) {
	t.Parallel()

	tl := &secretTestTool{
		name: "pdf-protect",
		run: func(_ context.Context, _ jobs.Work) (jobs.Outcome, error) {
			return jobs.Outcome{}, nil
		},
	}

	_, pipe, _ := newSecretPipeline(t, tl, nil)

	_, _, err := pipe.Submit(t.Context(), jobs.Submission{
		UserID:  owner,
		Tool:    tl.Name(),
		Options: json.RawMessage(`{"owner_password":"secret"}`),
		BytesIn: 64,
	})
	if !errors.Is(err, crypt.ErrNoKey) {
		t.Fatalf("Submit without Crypt = %v, want crypt.ErrNoKey", err)
	}
}

func TestSecretOptionsPlaintextFallbackForRollingUpgrade(t *testing.T) {
	t.Parallel()

	db := openDB(t)
	clk := newClock()
	enc := testEncrypter(t)

	store, err := jobs.NewStore(jobs.StoreOptions{
		DB:          db,
		IDs:         ulid.NewGenerator(),
		ResultTTL:   resultTTL,
		Crypt:       enc,
		SecretTools: []string{"pdf-unlock"},
		Now:         clk.Now,
	})
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}

	// Simulate a row inserted by an older binary before encryption shipped.
	row := models.Conversion{
		ID:        ulid.NewGenerator().At(clk.Now().UTC()),
		UserID:    owner,
		Tool:      "pdf-unlock",
		Status:    string(jobs.Pending),
		Options:   orm.JSON[json.RawMessage]{V: json.RawMessage(`{"password":"legacy-pass"}`)},
		ExpiresAt: clk.Now().UTC().Add(resultTTL),
	}

	opened, err := store.OpenOptions(row)
	if err != nil {
		t.Fatalf("OpenOptions(legacy): %v", err)
	}

	if string(opened) != `{"password":"legacy-pass"}` {
		t.Fatalf("OpenOptions(legacy) = %q, want legacy plaintext", string(opened))
	}
}
