package desktopui

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestAuthLayoutCenteredWithFooterThemeToggleAndDoClipValidation(t *testing.T) {
	b := openTestBackend(t, true)
	host := &fakeHost{}
	app, err := NewApp(t.Context(), b, host)
	if err != nil {
		t.Fatalf("NewApp: %v", err)
	}

	tt := ui.NewTester(app.View, 1280, 800)
	defer tt.Close()
	tt.Frame()

	// Left marketing panel must be gone ("Your files stay on this computer.").
	if tt.HasText("Your files stay on this computer.") {
		t.Fatal("left brand headline should be removed from centered auth view")
	}

	// Theme toggle lives in the auth form footer and switches theme cleanly.
	wasDark := app.Dark.Peek()
	if err := tt.Click("Toggle theme"); err != nil {
		t.Fatalf("expected Toggle theme button in auth form footer: %v", err)
	}
	tt.Frame()
	if app.Dark.Peek() == wasDark {
		t.Fatal("clicking footer Toggle theme button did not toggle Dark state")
	}

	// Live lowercase normalization on Name field.
	app.AuthName.Set("AlexUser")
	tt.Frame()
	if got := app.AuthName.Peek(); got != "alexuser" {
		t.Fatalf("AuthName = %q, want auto-lowercased %q", got, "alexuser")
	}

	// Validation rules (DoClip): reject short/special name, short email, and >32-char password.
	if _, err := b.CreateAccount(
		t.Context(), "ab!", "validuser@example.com", "StrongPass!9", "StrongPass!9",
	); err == nil {
		t.Fatal("expected CreateAccount to reject invalid name")
	}
	if _, err := b.CreateAccount(
		t.Context(), "alex", "a@b.co", "StrongPass!9", "StrongPass!9",
	); err == nil {
		t.Fatal("expected CreateAccount to reject email shorter than 12 chars")
	}
	if _, err := b.CreateAccount(
		t.Context(), "alex", "validuser@example.com",
		"Aa1!aaaaaaaaaaaaaaaaaaaaaaaaaaaaa", "Aa1!aaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
	); err == nil {
		t.Fatal("expected CreateAccount to reject password longer than 32 chars")
	}
	if _, err := b.CreateAccount(
		t.Context(), "alexuser", "validuser@example.com", "StrongPass!9", "StrongPass!9",
	); err != nil {
		t.Fatalf("expected valid DoClip-compliant signup to succeed: %v", err)
	}

	checkHygiene(t, tt)
}

func TestF11TogglesFullscreenAndSettingsZoomPersists(t *testing.T) {
	dir := t.TempDir()
	secrets := newMemorySecrets()
	b, err := OpenBackend(t.Context(), BackendOptions{DataDir: dir, FastHash: true, Secrets: secrets})
	if err != nil {
		t.Fatalf("OpenBackend: %v", err)
	}
	signUp(t, b, "zoomuser@example.com")

	host := &fakeHost{}
	app, err := NewApp(t.Context(), b, host)
	if err != nil {
		t.Fatalf("NewApp: %v", err)
	}

	tt := ui.NewTester(app.View, 1280, 800)
	defer tt.Close()
	tt.Frame()

	// Default zoom is 100%.
	if got := app.ZoomPct.Peek(); got != ZoomDefault {
		t.Fatalf("default ZoomPct = %d, want %d", got, ZoomDefault)
	}

	// Pressing F11 toggles fullscreen on and off.
	if app.FullScreen.Peek() {
		t.Fatal("expected FullScreen to start false")
	}
	tt.Key(0, ui.KeyF11)
	tt.Frame()
	if !app.FullScreen.Peek() || !host.IsFullScreen() {
		t.Fatal("pressing F11 did not enter fullscreen")
	}
	tt.Key(0, ui.KeyF11)
	tt.Frame()
	if app.FullScreen.Peek() || host.IsFullScreen() {
		t.Fatal("pressing F11 again did not exit fullscreen")
	}

	// Navigate to Settings and switch zoom to 80%, 120%, and verify persistence.
	app.OpenSettings()
	tt.Frame()

	if err := tt.Click("80%"); err != nil {
		t.Fatalf("click 80%% zoom segment: %v", err)
	}
	tt.Frame()
	if got := app.ZoomPct.Peek(); got != ZoomCompact {
		t.Fatalf("ZoomPct after 80%% = %d, want 80", got)
	}

	if err := tt.Click("120%"); err != nil {
		t.Fatalf("click 120%% zoom segment: %v", err)
	}
	tt.Frame()
	if got := app.ZoomPct.Peek(); got != ZoomLarge {
		t.Fatalf("ZoomPct after 120%% = %d, want 120", got)
	}

	checkHygiene(t, tt)

	// Verify ZoomPct persists across backend reopen.
	closeBackend(t, b)
	b2, err := OpenBackend(t.Context(), BackendOptions{DataDir: dir, FastHash: true, Secrets: secrets})
	if err != nil {
		t.Fatalf("reopen Backend: %v", err)
	}
	defer closeBackend(t, b2)

	if got := b2.Prefs().ZoomPct; got != ZoomLarge {
		t.Fatalf("reopened Prefs.ZoomPct = %d, want 120", got)
	}
}
