package desktopui

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/AlexGalhardo/toolsusy/app/abilities"
)

func TestCheckLatestReleaseAndSemverComparison(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Accept") != "application/vnd.github+json" {
			t.Errorf("Accept = %q", r.Header.Get("Accept"))
		}
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(map[string]string{
			"tag_name": "v0.12.0",
			"html_url": "https://github.com/AlexGalhardo/toolsusy/releases/tag/v0.12.0",
		}); err != nil {
			t.Errorf("encode release response: %v", err)
		}
	}))
	defer srv.Close()

	info, err := CheckLatestRelease(t.Context(), srv.Client(), srv.URL, "Toolsusy/v0.10.0")
	if err != nil {
		t.Fatalf("CheckLatestRelease: %v", err)
	}

	if info.Tag != "v0.12.0" {
		t.Fatalf("Tag = %q, want v0.12.0", info.Tag)
	}

	if !isNewerVersion("v0.10.0", "v0.12.0") {
		t.Error("expected v0.12.0 to be newer than v0.10.0")
	}

	if isNewerVersion("v0.12.0", "v0.12.0") || isNewerVersion("v0.13.0", "v0.12.0") {
		t.Error("same or older release should not be newer")
	}

	b := openWith(t, BackendOptions{
		DataDir:        dataDirFor(t),
		Version:        "v0.10.0",
		UpdateEndpoint: srv.URL,
		UpdateHTTP:     srv.Client(),
	})
	signUp(t, b, "u@example.com")

	host := &fakeHost{}
	app, err := NewApp(t.Context(), b, host)
	if err != nil {
		t.Fatal(err)
	}

	tt := ui.NewTester(app.View, 1366, 840)
	t.Cleanup(tt.Close)

	app.SignedIn.Set(true)
	app.OpenSettings()
	app.CheckForUpdates()
	waitFor(t, tt, "update check", func() bool { return !app.updates.busy.Peek() })

	if app.updates.status.Peek() != UpdateAvailable || app.updates.latest.Peek() != "v0.12.0" {
		t.Fatalf("update state = %q %q", app.updates.status.Peek(), app.updates.latest.Peek())
	}

	app.OpenUpdateDownload()
	if got := host.opened(); len(got) != 1 || got[0] != info.URL {
		t.Fatalf("OpenURL recorded %v, want [%s]", got, info.URL)
	}
}

func TestAssistantsMCPKeyAndSnippets(t *testing.T) {
	b := openWith(t, BackendOptions{DataDir: dataDirFor(t)})
	signUp(t, b, "mcp@example.com")

	if _, err := b.CreateMCPKey(t.Context(), nil); err == nil {
		t.Fatal("expected empty ability list to be refused")
	}

	if _, err := b.CreateMCPKey(t.Context(), []string{"not:an-ability"}); err == nil {
		t.Fatal("expected unknown ability to be refused")
	}

	if _, err := b.CreateMCPKey(t.Context(), []string{abilities.ImageConvert, abilities.TokensManage}); err == nil {
		t.Fatal("expected tokens:manage to be refused for desktop MCP keys")
	}

	wanted := []string{abilities.ImageConvert, abilities.PDFCompress}
	key, err := b.CreateMCPKey(t.Context(), wanted)
	if err != nil {
		t.Fatalf("CreateMCPKey: %v", err)
	}

	if !strings.HasPrefix(key, "vk_") {
		t.Fatalf("unexpected key format: %q", key)
	}

	tok, err := b.accounts.Tokens.Find(t.Context(), key)
	if err != nil {
		t.Fatalf("Tokens.Find: %v", err)
	}

	if !tok.Can(abilities.ImageConvert) || !tok.Can(abilities.PDFCompress) {
		t.Fatalf("minted key missing requested abilities: %v", tok.Abilities)
	}

	if tok.Can(abilities.VideoDownload) || tok.Can(abilities.PDFSecurity) || tok.Can(abilities.TokensManage) {
		t.Fatalf("minted key granted unselected/privileged abilities: %v", tok.Abilities)
	}

	for _, tc := range []struct {
		client MCPClient
		file   string
		want   string
	}{
		{MCPClaudeDesktop, "claude_desktop_config.json", `"TOOLSUSY_API_KEY": "` + key + `"`},
		{MCPClaudeCode, "terminal", "claude mcp add toolsusy -e TOOLSUSY_API_KEY=" + key},
		{MCPCursor, ".cursor/mcp.json", `"command": "toolsusy"`},
		{MCPGeminiCLI, "~/.gemini/settings.json", `"mcpServers"`},
	} {
		file, snippet := mcpSnippetFor(tc.client, key)
		if file != tc.file || !strings.Contains(snippet, tc.want) {
			t.Errorf("client %d: got (%q, %q), want file %q containing %q", tc.client, file, snippet, tc.file, tc.want)
		}
	}

	// Verify UI scope toggles mint only selected abilities and refuse empty selection.
	app, err := NewApp(t.Context(), b, &fakeHost{})
	if err != nil {
		t.Fatal(err)
	}

	tt := ui.NewTester(app.View, 1366, 840)
	t.Cleanup(tt.Close)

	app.SignedIn.Set(true)
	app.OpenAssistants()
	tt.Frame()

	for _, fam := range MCPAbilityFamilies {
		app.AssistantsScopes[fam.ID].Set(false)
	}
	tt.Frame()

	app.GenerateMCPKey()
	tt.Frame()
	if app.AssistantsError.Peek() == "" || app.AssistantsKey.Peek() != "" {
		t.Fatalf(
			"expected empty scope selection error, got key=%q err=%q",
			app.AssistantsKey.Peek(),
			app.AssistantsError.Peek(),
		)
	}

	app.AssistantsScopes["archives"].Set(true)
	tt.Frame()

	app.GenerateMCPKey()
	waitFor(t, tt, "scoped MCP key", func() bool { return !app.AssistantsBusy.Peek() })

	scopedKey := app.AssistantsKey.Peek()
	if !strings.HasPrefix(scopedKey, "vk_") {
		t.Fatalf("expected scoped MCP key, got %q (err=%q)", scopedKey, app.AssistantsError.Peek())
	}

	scopedTok, err := b.accounts.Tokens.Find(t.Context(), scopedKey)
	if err != nil {
		t.Fatalf("Tokens.Find scoped: %v", err)
	}

	if !slices.Equal(scopedTok.Abilities, []string{abilities.Archive}) {
		t.Fatalf("scoped abilities = %v, want [%s]", scopedTok.Abilities, abilities.Archive)
	}

	checkHygiene(t, tt)
}

func TestTranscribeScreenShowsSpeechModelsPanel(t *testing.T) {
	b := openWith(t, BackendOptions{DataDir: dataDirFor(t)})
	signUp(t, b, "speech@example.com")

	app, err := NewApp(t.Context(), b, &fakeHost{})
	if err != nil {
		t.Fatal(err)
	}

	tt := ui.NewTester(app.View, 1366, 840)
	t.Cleanup(tt.Close)

	app.SignedIn.Set(true)
	app.OpenTool("transcribe")
	tt.Frame()

	if !tt.HasText("Speech models (whisper.cpp)") || !tt.HasText("base") {
		t.Fatal("expected transcription screen to list whisper.cpp speech models")
	}

	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked reads: %v", u)
	}
}

type httpSpeechModelStore struct {
	baseURL string
	client  *http.Client

	mu        sync.Mutex
	installed []string
}

func (s *httpSpeechModelStore) Installed() ([]string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	return slices.Clone(s.installed), nil
}

func (s *httpSpeechModelStore) Download(
	ctx context.Context,
	name string,
	progress func(done, total int64),
) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.baseURL+"/"+name, http.NoBody)
	if err != nil {
		return "", err
	}

	resp, err := s.client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("HTTP %d", resp.StatusCode)
	}

	buf := make([]byte, 1024)
	var done int64
	total := resp.ContentLength

	for {
		n, readErr := resp.Body.Read(buf)
		if n > 0 {
			done += int64(n)
			if progress != nil {
				progress(done, total)
			}
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			return "", readErr
		}
	}

	s.mu.Lock()
	if !slices.Contains(s.installed, name) {
		s.installed = append(s.installed, name)
	}
	s.mu.Unlock()

	return name, nil
}

func TestSpeechModelDownloadAndCancel(t *testing.T) {
	startedSlow := make(chan struct{})
	var cancelledSlow atomic.Bool

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/tiny":
			body := []byte("fake-tiny-ggml-weights")
			w.Header().Set("Content-Length", strconv.Itoa(len(body)))
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(body)
		case "/base":
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("chunk"))
			if f, ok := w.(http.Flusher); ok {
				f.Flush()
			}
			close(startedSlow)
			<-r.Context().Done()
			cancelledSlow.Store(true)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	b := openWith(t, BackendOptions{
		DataDir: dataDirFor(t),
		Secrets: newMemorySecrets(),
	})
	signUp(t, b, "models@example.com")

	app, err := NewApp(t.Context(), b, &fakeHost{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = app.Close(t.Context()) })

	store := &httpSpeechModelStore{baseURL: srv.URL, client: srv.Client()}
	app.speechModels.openStore = func() (speechModelStore, error) { return store, nil }

	tt := ui.NewTester(app.View, 1366, 840)
	t.Cleanup(tt.Close)

	app.OpenTool("transcribe")
	tt.Frame()

	// 1. Download tiny model to completion.
	app.DownloadSpeechModel("tiny")
	waitFor(t, tt, "tiny download complete", func() bool {
		return app.speechModels.downloading.Peek() == "" && slices.Contains(app.speechModels.installed.Peek(), "tiny")
	})

	if app.speechModels.err.Peek() != "" {
		t.Fatalf("unexpected download error: %q", app.speechModels.err.Peek())
	}

	// 2. Start slow download and cancel it.
	app.DownloadSpeechModel("base")
	<-startedSlow
	tt.Frame()

	app.CancelSpeechModelDownload()
	waitFor(t, tt, "base download cancelled", func() bool {
		return app.speechModels.downloading.Peek() == ""
	})

	if !cancelledSlow.Load() {
		t.Error("expected server request context to be cancelled")
	}
	if slices.Contains(app.speechModels.installed.Peek(), "base") {
		t.Error("cancelled model should not be marked installed")
	}
	if app.speechModels.err.Peek() != "" {
		t.Errorf("cancelled download should not set error, got %q", app.speechModels.err.Peek())
	}

	checkHygiene(t, tt)
}

type blockingRoundTripper struct {
	started chan struct{}
	once    sync.Once
}

func (rt *blockingRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	rt.once.Do(func() { close(rt.started) })
	<-req.Context().Done()
	return nil, req.Context().Err()
}

func TestSignOutResetsSpeechWhisperAndUpdateState(t *testing.T) {
	speechStarted := make(chan struct{})
	speechSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		if f, ok := w.(http.Flusher); ok {
			f.Flush()
		}
		close(speechStarted)
		<-r.Context().Done()
	}))
	defer speechSrv.Close()

	updateRT := &blockingRoundTripper{started: make(chan struct{})}
	b := openWith(t, BackendOptions{
		DataDir:        dataDirFor(t),
		Secrets:        newMemorySecrets(),
		UpdateEndpoint: "https://example.invalid/latest",
		UpdateHTTP:     &http.Client{Transport: updateRT},
	})
	signUp(t, b, "signout@example.com")

	app, err := NewApp(t.Context(), b, &fakeHost{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = app.Close(t.Context()) })

	store := &httpSpeechModelStore{baseURL: speechSrv.URL, client: speechSrv.Client()}
	app.speechModels.openStore = func() (speechModelStore, error) { return store, nil }

	tt := ui.NewTester(app.View, 1366, 840)
	t.Cleanup(tt.Close)

	// Start in-flight speech model download.
	app.DownloadSpeechModel("tiny")
	<-speechStarted

	// Start in-flight update check.
	app.CheckForUpdates()
	<-updateRT.started

	// Simulate an active whisper install with cancel func.
	whisperCtx, whisperCancel := context.WithCancel(context.Background())
	app.whisperInstall.mu.Lock()
	app.whisperInstall.cancel = whisperCancel
	app.whisperInstall.mu.Unlock()
	app.whisperInstall.busy.Set(true)
	app.whisperInstall.doneBytes.Set(4096)
	app.whisperInstall.totalBytes.Set(8192)
	app.whisperInstall.status.Set("Downloading...")
	app.whisperInstall.err.Set("prior error")

	tt.Frame()

	if app.speechModels.downloading.Peek() == "" || !app.updates.busy.Peek() || !app.whisperInstall.busy.Peek() {
		t.Fatal("expected all three background tasks to be active before SignOut")
	}

	app.SignOut()
	tt.Frame()

	if whisperCtx.Err() == nil {
		t.Error("expected SignOut to cancel active whisperInstall context")
	}
	if app.speechModels.downloading.Peek() != "" || app.speechModels.doneBytes.Peek() != 0 ||
		app.speechModels.err.Peek() != "" {
		t.Errorf("speechModels not reset on SignOut: downloading=%q done=%d err=%q",
			app.speechModels.downloading.Peek(), app.speechModels.doneBytes.Peek(), app.speechModels.err.Peek())
	}
	if app.whisperInstall.busy.Peek() || app.whisperInstall.status.Peek() != "" ||
		app.whisperInstall.doneBytes.Peek() != 0 ||
		app.whisperInstall.err.Peek() != "" {
		t.Errorf(
			"whisperInstall not reset on SignOut: busy=%v status=%q done=%d err=%q",
			app.whisperInstall.busy.Peek(),
			app.whisperInstall.status.Peek(),
			app.whisperInstall.doneBytes.Peek(),
			app.whisperInstall.err.Peek(),
		)
	}
	if app.updates.busy.Peek() || app.updates.status.Peek() != UpdateIdle || app.updates.err.Peek() != "" {
		t.Errorf("updates not reset on SignOut: busy=%v status=%q err=%q",
			app.updates.busy.Peek(), app.updates.status.Peek(), app.updates.err.Peek())
	}

	checkHygiene(t, tt)
}

func TestSaveTextCancelWritesNothingAndSaveWritesFile(t *testing.T) {
	b := openWith(t, BackendOptions{
		DataDir: dataDirFor(t),
		Secrets: newMemorySecrets(),
	})
	signUp(t, b, "save@example.com")

	outDir := filepath.Join(t.TempDir(), "output")
	if err := os.MkdirAll(outDir, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := b.SetOutputDir(outDir); err != nil {
		t.Fatal(err)
	}

	host := &fakeHost{}
	app, err := NewApp(t.Context(), b, host)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = app.Close(t.Context()) })

	tt := ui.NewTester(app.View, 1366, 840)
	t.Cleanup(tt.Close)

	// 1. Dialog cancel (SaveFile returns "") must write nothing to OutputDir.
	host.savedPath = ""
	var cancelCalled atomic.Bool
	app.saveText("do not write", "notes.txt", func(string, bool) { cancelCalled.Store(true) })
	app.background.Wait()
	tt.Frame()

	entries, err := os.ReadDir(outDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("expected OutputDir to stay empty on cancel, found %d files", len(entries))
	}
	if cancelCalled.Load() {
		t.Error("say callback should not be invoked when SaveFile dialog is cancelled")
	}

	// 2. Real chosen path writes content and reports success.
	chosen := filepath.Join(t.TempDir(), "chosen.txt")
	host.savedPath = chosen

	var (
		mu       sync.Mutex
		saidText string
		saidFail bool
		saidDone bool
	)
	app.saveText("saved content", "notes.txt", func(text string, failed bool) {
		mu.Lock()
		saidText, saidFail, saidDone = text, failed, true
		mu.Unlock()
	})

	waitFor(t, tt, "saveText completion", func() bool {
		mu.Lock()
		defer mu.Unlock()
		return saidDone
	})

	mu.Lock()
	gotText, gotFail := saidText, saidFail
	mu.Unlock()

	if gotFail || !strings.Contains(gotText, "chosen.txt") {
		t.Fatalf("saveText reported (%q, failed=%v)", gotText, gotFail)
	}

	raw, err := os.ReadFile(chosen)
	if err != nil || string(raw) != "saved content" {
		t.Fatalf("chosen file = %q (%v)", raw, err)
	}

	checkHygiene(t, tt)
}

func TestSettingsThemeSyncAndAssistantsErrorAndChangelogInstalled(t *testing.T) {
	entries := LoadChangelog()
	if len(entries) < 2 {
		t.Fatalf("expected at least 2 changelog entries, got %d", len(entries))
	}
	secondVersion := entries[1].Version

	b := openWith(t, BackendOptions{
		DataDir: dataDirFor(t),
		Secrets: newMemorySecrets(),
		Version: secondVersion,
	})
	signUp(t, b, "ui-bugs@example.com")

	app, err := NewApp(t.Context(), b, &fakeHost{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = app.Close(t.Context()) })

	tt := ui.NewTester(app.View, 1366, 1600)
	t.Cleanup(tt.Close)

	// 1. Settings theme sync when sidebar ToggleTheme updates ThemeMode.
	app.OpenSettings()
	tt.Frame()
	beforeDark := app.Dark.Peek()
	app.ToggleTheme()
	tt.Frame()
	if app.Dark.Peek() == beforeDark {
		t.Fatal("expected ToggleTheme to flip Dark mode")
	}
	app.ToggleTheme()
	tt.Frame()

	// 2. Changelog "Installed" badge matches app.Version() rather than index 0.
	app.OpenChangelog()
	tt.Frame()
	if !tt.HasText("Installed") {
		t.Fatalf("expected Installed badge for matching version %q", secondVersion)
	}

	// Non-matching version must not show Installed badge.
	b.version = "v0.0.1-unlisted"
	app.OpenHome("", "home")
	tt.Frame()
	app.OpenChangelog()
	tt.Frame()
	if tt.HasText("Installed") {
		t.Fatal("Installed badge should not appear when Version does not match any release")
	}

	// 3. Assistants error renders via AssistantsError instead of AssistantsCopied.
	app.OpenAssistants()
	tt.Frame()
	if err := b.SignOut(); err != nil {
		t.Fatal(err)
	}
	app.GenerateMCPKey()
	waitFor(t, tt, "MCP key error", func() bool { return !app.AssistantsBusy.Peek() })

	if app.AssistantsError.Peek() == "" {
		t.Fatal("expected AssistantsError to be populated on CreateMCPKey failure")
	}
	if app.AssistantsCopied.Peek() != "" {
		t.Fatalf("AssistantsCopied must stay empty on error, got %q", app.AssistantsCopied.Peek())
	}
	if !tt.HasText(app.AssistantsError.Peek()) {
		t.Fatalf("expected AssistantsError text %q to render", app.AssistantsError.Peek())
	}

	checkHygiene(t, tt)
}
