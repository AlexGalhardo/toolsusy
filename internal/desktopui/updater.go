package desktopui

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo/ui"
)

const (
	defaultReleaseAPIURL = "https://api.github.com/repos/AlexGalhardo/toolsusy/releases/latest"
	releasePagePrefix    = "https://github.com/AlexGalhardo/toolsusy/releases/"
	updateCheckTimeout   = 10 * time.Second
	maxReleaseBodyBytes  = 256 << 10
)

// ReleaseInfo is what GitHub's latest release endpoint returns.
type ReleaseInfo struct {
	Tag string
	URL string
}

// UpdateStatus represents the state of the desktop release checker.
type UpdateStatus string

// Desktop release checker states.
const (
	UpdateIdle      UpdateStatus = ""
	UpdateUpToDate  UpdateStatus = "up_to_date"
	UpdateAvailable UpdateStatus = "available"
	UpdateError     UpdateStatus = "error"
)

type updateState struct {
	busy   *ui.Signal[bool]
	status *ui.Signal[UpdateStatus]
	latest *ui.Signal[string]
	url    *ui.Signal[string]
	err    *ui.Signal[string]

	mu     sync.Mutex
	cancel context.CancelFunc
}

func newUpdateState() *updateState {
	return &updateState{
		busy:   ui.NewSignal(false),
		status: ui.NewSignal(UpdateIdle),
		latest: ui.NewSignal(""),
		url:    ui.NewSignal(""),
		err:    ui.NewSignal(""),
	}
}

func (u *updateState) cancelActive() {
	u.mu.Lock()
	cancel := u.cancel
	u.cancel = nil
	u.mu.Unlock()

	if cancel != nil {
		cancel()
	}
}

func (u *updateState) reset() {
	u.busy.Set(false)
	u.status.Set(UpdateIdle)
	u.latest.Set("")
	u.url.Set("")
	u.err.Set("")
}

// CheckLatestRelease queries endpoint (defaulting to GitHub Releases) for the
// newest Toolsusy version. Only the standard request headers are sent.
func CheckLatestRelease(ctx context.Context, client *http.Client, endpoint, userAgent string) (ReleaseInfo, error) {
	if endpoint == "" {
		endpoint = defaultReleaseAPIURL
	}

	if client == nil {
		client = &http.Client{
			Timeout: updateCheckTimeout,
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				if len(via) >= 3 {
					return errors.New("desktopui: too many redirects")
				}

				host := strings.ToLower(req.URL.Hostname())
				if req.URL.Scheme != "https" || (host != "api.github.com" && host != "github.com") {
					return errors.New("desktopui: unexpected redirect host")
				}

				return nil
			},
		}
	}

	reqCtx, cancel := context.WithTimeout(ctx, updateCheckTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, endpoint, http.NoBody)
	if err != nil {
		return ReleaseInfo{}, fmt.Errorf("desktopui: build update request: %w", err)
	}

	req.Header.Set("Accept", "application/vnd.github+json")

	if userAgent == "" {
		userAgent = "Toolsusy"
	}

	req.Header.Set("User-Agent", userAgent)

	resp, err := client.Do(req)
	if err != nil {
		return ReleaseInfo{}, fmt.Errorf("desktopui: check updates: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return ReleaseInfo{}, fmt.Errorf("desktopui: GitHub answered %s", resp.Status)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxReleaseBodyBytes))
	if err != nil {
		return ReleaseInfo{}, fmt.Errorf("desktopui: read update response: %w", err)
	}

	var payload struct {
		TagName string `json:"tag_name"`
		HTMLURL string `json:"html_url"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return ReleaseInfo{}, fmt.Errorf("desktopui: decode update response: %w", err)
	}

	tag := strings.TrimSpace(payload.TagName)
	if tag == "" {
		return ReleaseInfo{}, errors.New("desktopui: release tag missing")
	}

	url := strings.TrimSpace(payload.HTMLURL)
	if !strings.HasPrefix(url, releasePagePrefix) {
		url = releasePagePrefix + "tag/" + tag
	}

	return ReleaseInfo{Tag: tag, URL: url}, nil
}

// isNewerVersion reports whether latest is strictly newer than current using
// major.minor.patch comparison. Non-semver builds (e.g. "dev") treat any valid
// release tag as available so developers can still test the flow.
func isNewerVersion(current, latest string) bool {
	lat, ok := parseSemver(latest)
	if !ok {
		return false
	}

	cur, ok := parseSemver(current)
	if !ok {
		return true
	}

	for i := range 3 {
		if lat[i] != cur[i] {
			return lat[i] > cur[i]
		}
	}

	return false
}

func parseSemver(raw string) ([3]int, bool) {
	var out [3]int

	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "v")
	s, _, _ = strings.Cut(s, "-")
	s, _, _ = strings.Cut(s, "+")

	parts := strings.Split(s, ".")
	if len(parts) != 3 {
		return out, false
	}

	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return out, false
		}

		out[i] = n
	}

	return out, true
}

// CheckForUpdates asks GitHub for the latest release off the UI thread.
func (a *App) CheckForUpdates() {
	if a.updates.busy.Peek() {
		return
	}

	ctx, cancel := context.WithCancel(context.Background())

	a.updates.mu.Lock()
	a.updates.cancel = cancel
	a.updates.mu.Unlock()

	a.updates.busy.Set(true)
	a.updates.err.Set("")

	endpoint := a.backend.updateEndpoint
	client := a.backend.updateHTTP
	current := a.Version()
	post := a.sessionPost()

	a.run(func() {
		defer func() {
			a.updates.mu.Lock()
			a.updates.cancel = nil
			a.updates.mu.Unlock()
			cancel()
		}()

		info, err := CheckLatestRelease(ctx, client, endpoint, "Toolsusy/"+current)

		post(func() {
			a.updates.busy.Set(false)

			if err != nil {
				if !errors.Is(err, context.Canceled) {
					a.updates.status.Set(UpdateError)
					a.updates.err.Set(a.t("settings.update_check_failed"))
				}
				return
			}

			a.updates.latest.Set(info.Tag)
			a.updates.url.Set(info.URL)

			if isNewerVersion(current, info.Tag) {
				a.updates.status.Set(UpdateAvailable)
			} else {
				a.updates.status.Set(UpdateUpToDate)
			}
		})
	})
}

// OpenUpdateDownload opens the GitHub release page in the user's browser.
func (a *App) OpenUpdateDownload() {
	url := a.updates.url.Peek()
	if !strings.HasPrefix(url, releasePagePrefix) {
		url = "https://github.com/AlexGalhardo/toolsusy/releases/latest"
	}

	if err := a.host.OpenURL(url); err != nil {
		a.updates.err.Set(err.Error())
	}
}
