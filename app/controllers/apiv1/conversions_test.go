package apiv1_test

import (
	"bufio"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/AlexGalhardo/vukem/auth"
	"github.com/AlexGalhardo/vukem/database"
	"github.com/AlexGalhardo/vukem/orm"
	"github.com/AlexGalhardo/vukem/schema"
	"github.com/AlexGalhardo/vukem/sse"
	"github.com/AlexGalhardo/vukem/ulid"
	"github.com/AlexGalhardo/vukem/web"

	"github.com/AlexGalhardo/toolsusy/app/controllers/apiv1"
	"github.com/AlexGalhardo/toolsusy/app/models"
	"github.com/AlexGalhardo/toolsusy/database/migrations"
	"github.com/AlexGalhardo/toolsusy/internal/jobs"
)

// hookBroker lets a test run code synchronously inside Hub.Subscribe,
// reproducing the exact race where a conversion settles between Store.Find
// and Hub.Subscribe in Stream.
type hookBroker struct {
	once        sync.Once
	onSubscribe func()
}

func (*hookBroker) Publish(context.Context, string, []byte) error { return nil }

func (b *hookBroker) Subscribe(ctx context.Context, _ ...string) (<-chan []byte, error) {
	if b.onSubscribe != nil {
		b.once.Do(b.onSubscribe)
	}

	ch := make(chan []byte)

	go func() {
		<-ctx.Done()
		close(ch)
	}()

	return ch, nil
}

func openJobsStore(t *testing.T) (*database.DB, *jobs.Store) {
	t.Helper()

	dir := filepath.Join(t.TempDir(), "db")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatalf("temp dir: %v", err)
	}

	db, err := database.Open(t.Context(), "sqlite:"+filepath.Join(dir, "apiv1.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}

	t.Cleanup(func() {
		_ = db.Close()

		for range 20 {
			if os.RemoveAll(dir) == nil {
				return
			}

			time.Sleep(25 * time.Millisecond)
		}
	})

	m, err := schema.NewMigrator(db, migrations.All())
	if err != nil {
		t.Fatalf("migrator: %v", err)
	}

	if _, err := m.Up(t.Context()); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	store, err := jobs.NewStore(jobs.StoreOptions{
		DB:        db,
		IDs:       ulid.NewGenerator(),
		ResultTTL: time.Hour,
	})
	if err != nil {
		t.Fatalf("store: %v", err)
	}

	return db, store
}

func decodeSSEEvents(t *testing.T, body string) []jobs.Event {
	t.Helper()

	var out []jobs.Event

	sc := bufio.NewScanner(strings.NewReader(body))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if !strings.HasPrefix(line, "data:") {
			continue
		}

		raw := strings.TrimSpace(strings.TrimPrefix(line, "data:"))

		var ev jobs.Event
		if err := json.Unmarshal([]byte(raw), &ev); err != nil {
			t.Fatalf("decode sse event %q: %v", raw, err)
		}

		out = append(out, ev)
	}

	return out
}

// A fast conversion that finishes between the initial Store.Find and
// Hub.Subscribe must close the SSE stream immediately instead of hanging
// forever in pump waiting for a final event that was already published.
func TestStreamClosesWhenConversionFinishesBeforeSubscribe(t *testing.T) {
	t.Parallel()

	t.Run("final event caught by replay", func(t *testing.T) {
		t.Parallel()

		db, store := openJobsStore(t)
		user := models.User{ID: 42}

		c, err := store.Create(t.Context(), db, jobs.Submission{UserID: user.AuthID(), Tool: "test"})
		if err != nil {
			t.Fatalf("create: %v", err)
		}

		if _, err := store.Claim(t.Context(), c.ID); err != nil {
			t.Fatalf("claim: %v", err)
		}

		var finishErr error

		broker := &hookBroker{
			onSubscribe: func() {
				_, finishErr = store.Finish(t.Context(), c.ID, jobs.Outcome{BytesOut: 10, Note: "Saved 50%."})
			},
		}
		hub := sse.NewHub(broker)
		handler := apiv1.NewConversions(nil, store, nil, nil, hub)

		ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
		defer cancel()

		req := httptest.NewRequestWithContext(ctx, http.MethodGet, "/api/v1/conversions/"+c.ID+"/events", http.NoBody)
		req.SetPathValue("id", c.ID)

		rec := httptest.NewRecorder()
		wctx := web.NewCtx(rec, req, nil)
		auth.SetUser(wctx, "api", user)

		if err := handler.Stream(wctx); err != nil {
			t.Fatalf("stream: %v", err)
		}

		if finishErr != nil {
			t.Fatalf("finish during subscribe hook: %v", finishErr)
		}

		if ctx.Err() != nil {
			t.Fatalf("stream hung until context deadline: %v", ctx.Err())
		}

		events := decodeSSEEvents(t, rec.Body.String())
		if len(events) == 0 {
			t.Fatal("stream sent no events")
		}

		last := events[len(events)-1]
		if last.Status != jobs.Finished {
			t.Fatalf("last event status = %q, want finished (events=%+v)", last.Status, events)
		}

		if last.Message != "Saved 50%." {
			t.Errorf("last event message = %q, want %q", last.Message, "Saved 50%.")
		}
	})

	t.Run("final status without new trail events after Last-Event-ID", func(t *testing.T) {
		t.Parallel()

		db, store := openJobsStore(t)
		user := models.User{ID: 43}

		c, err := store.Create(t.Context(), db, jobs.Submission{UserID: user.AuthID(), Tool: "test"})
		if err != nil {
			t.Fatalf("create: %v", err)
		}

		if _, err := store.Claim(t.Context(), c.ID); err != nil {
			t.Fatalf("claim: %v", err)
		}

		// Simulate a conversion that transitions to finished between Find and
		// Subscribe without leaving a trail event past the client's Last-Event-ID.
		var updateErr error

		broker := &hookBroker{
			onSubscribe: func() {
				note := "Finished silently."
				_, updateErr = orm.QueryOf[models.Conversion](db).
					Where("id", c.ID).
					Update(t.Context(), orm.Set{
						"status":   string(jobs.Finished),
						"progress": 100,
						"note":     note,
					})
			},
		}
		hub := sse.NewHub(broker)
		handler := apiv1.NewConversions(nil, store, nil, nil, hub)

		trail, err := store.Events(t.Context(), c.ID, 0)
		if err != nil || len(trail) == 0 {
			t.Fatalf("events: %v (len=%d)", err, len(trail))
		}

		ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
		defer cancel()

		req := httptest.NewRequestWithContext(ctx, http.MethodGet, "/api/v1/conversions/"+c.ID+"/events", http.NoBody)
		req.SetPathValue("id", c.ID)
		req.Header.Set("Last-Event-ID", strconv.FormatInt(trail[len(trail)-1].ID, 10))

		rec := httptest.NewRecorder()
		wctx := web.NewCtx(rec, req, nil)
		auth.SetUser(wctx, "api", user)

		if err := handler.Stream(wctx); err != nil {
			t.Fatalf("stream: %v", err)
		}

		if updateErr != nil {
			t.Fatalf("update during subscribe hook: %v", updateErr)
		}

		if ctx.Err() != nil {
			t.Fatalf("stream hung until context deadline: %v", ctx.Err())
		}

		events := decodeSSEEvents(t, rec.Body.String())
		if len(events) == 0 {
			t.Fatal("stream sent no events")
		}

		last := events[len(events)-1]
		if last.Status != jobs.Finished {
			t.Fatalf("last event status = %q, want finished (events=%+v)", last.Status, events)
		}

		if last.Message != "Finished silently." {
			t.Errorf("last event message = %q, want %q", last.Message, "Finished silently.")
		}
	})
}
