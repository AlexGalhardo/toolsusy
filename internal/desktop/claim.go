package desktop

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/AlexGalhardo/toolsusy/bootstrap"
)

// focusHeader marks a focus request. A web page cannot set it on a
// cross-origin request without a preflight, which is never answered.
const focusHeader = "X-Transylo-Focus"

// alreadyOpenPage is what a window that attaches to a Claim shows: the holder
// serves no tools over HTTP. The holder's language is not known here.
const alreadyOpenPage = `<!doctype html><meta charset="utf-8"><title>Transylo</title>
<body style="font:16px system-ui,sans-serif;margin:48px;background:#0f1115;color:#e8eaf0">
<p lang="en">Transylo is already open in another window. Close this one.</p>
<p lang="pt-BR">O Transylo já está aberto em outra janela. Feche esta.</p>
<p lang="es">Transylo ya está abierto en otra ventana. Cierra esta.</p>
`

// Claim holds a data directory for a process that serves no pages of its own,
// such as the native app, so that it and the web-view app can never run
// migrations and jobs on one database at the same time.
//
// It speaks the protocol of the instance lock: an address that answers /up.
// Builds that know nothing about Claim therefore see a running instance too.
type Claim struct {
	lock   *instanceLock
	server *http.Server
	served chan struct{}
}

// ClaimDataDir takes the instance lock of dataDir and clears the scratch space
// an earlier run left behind. onFocus is called, on a server goroutine, when
// another start asks this one to come to the front.
//
// A directory that is already served returns a *RunningError and changes
// nothing; FocusRunning brings that instance forward.
func ClaimDataDir(ctx context.Context, dataDir string, onFocus func()) (*Claim, error) {
	if strings.TrimSpace(dataDir) == "" {
		return nil, errors.New("desktop: no data directory given")
	}

	lock, err := acquireLock(ctx, dataDir)
	if err != nil {
		return nil, err
	}

	c, err := serveClaim(ctx, lock, onFocus)
	if err != nil {
		lock.release()

		return nil, err
	}

	// As in start: the lock is ours, so what is in there belongs to a run that died.
	if err := os.RemoveAll(bootstrap.LocalEnv(dataDir)["WORK_DIR"]); err != nil {
		slog.WarnContext(ctx, "desktop: could not clear the scratch space of an earlier run", "err", err)
	}

	return c, nil
}

func serveClaim(ctx context.Context, lock *instanceLock, onFocus func()) (*Claim, error) {
	ln, err := (&net.ListenConfig{}).Listen(ctx, "tcp", "127.0.0.1:0")
	if err != nil {
		return nil, fmt.Errorf("desktop: listen for other starts: %w", err)
	}

	address := ln.Addr().String()

	mux := http.NewServeMux()
	mux.HandleFunc("GET /up", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	mux.HandleFunc("POST /focus", func(w http.ResponseWriter, r *http.Request) {
		if r.Host != address || r.Header.Get(focusHeader) == "" {
			w.WriteHeader(http.StatusForbidden)

			return
		}

		if onFocus != nil {
			onFocus()
		}

		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("GET /", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'")
		_, _ = w.Write([]byte(alreadyOpenPage))
	})

	c := &Claim{
		lock:   lock,
		server: &http.Server{Handler: mux, ReadHeaderTimeout: 5 * time.Second},
		served: make(chan struct{}),
	}

	go func() {
		defer close(c.served)

		if err := c.server.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			slog.WarnContext(ctx, "desktop: stopped listening for other starts", "err", err)
		}
	}()

	if err := lock.publish("http://" + address); err != nil {
		_ = c.server.Close()
		<-c.served

		return nil, fmt.Errorf("desktop: publish the instance lock: %w", err)
	}

	return c, nil
}

// Release frees the data directory. Call it after the database is closed.
func (c *Claim) Release() {
	_ = c.server.Close()
	<-c.served
	c.lock.release()
}

// FocusRunning asks the instance at origin to show its window and reports
// whether it did. The web-view app has no such request and answers false.
func FocusRunning(ctx context.Context, origin string) bool {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, origin+"/focus", http.NoBody)
	if err != nil {
		return false
	}

	req.Header.Set(focusHeader, "1")

	resp, err := (&http.Client{Timeout: 2 * time.Second}).Do(req)
	if err != nil {
		return false
	}

	_ = resp.Body.Close()

	return resp.StatusCode == http.StatusNoContent
}
