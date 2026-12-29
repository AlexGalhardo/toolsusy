package desktopui

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestCheckLatestReleaseAndSemverComparison(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Accept") != "application/vnd.github+json" {
			t.Errorf("Accept = %q", r.Header.Get("Accept"))
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{
			"tag_name": "v0.12.0",
			"html_url": "https://github.com/AlexGalhardo/toolsusy/releases/tag/v0.12.0",
		})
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

	key, err := b.CreateMCPKey(t.Context())
	if err != nil {
		t.Fatalf("CreateMCPKey: %v", err)
	}

	if !strings.HasPrefix(key, "vk_") {
		t.Fatalf("unexpected key format: %q", key)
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
