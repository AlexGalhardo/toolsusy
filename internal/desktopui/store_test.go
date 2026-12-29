package desktopui

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// dataDirFor is t.TempDir for a data directory. Windows can report one "not
// empty" for a moment after every file in it was deleted, while a scanner still
// holds one, and testing does not retry that error.
func dataDirFor(t *testing.T) string {
	t.Helper()

	dir := filepath.Join(t.TempDir(), "data")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}

	// Registered before the backend's own cleanup, so it runs after the close.
	t.Cleanup(func() {
		deadline := time.Now().Add(10 * time.Second)

		for err := os.RemoveAll(dir); err != nil; err = os.RemoveAll(dir) {
			if time.Now().After(deadline) {
				t.Errorf("remove the data directory: %v", err)
				return
			}

			time.Sleep(100 * time.Millisecond)
		}
	})

	return dir
}

func openTestBackend(t *testing.T, fastHash bool) *Backend {
	t.Helper()

	dir := dataDirFor(t)
	b, err := OpenBackend(context.Background(), BackendOptions{
		DataDir:  dir,
		Version:  "v0.11.0-test",
		FastHash: fastHash,
		Secrets:  newMemorySecrets(),
		Tools:    stubs(nil),
	})
	if err != nil {
		t.Fatalf("OpenBackend: %v", err)
	}

	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := b.Close(ctx); err != nil {
			t.Errorf("Close backend: %v", err)
		}
	})

	return b
}

func TestLocalSQLiteAuthCreateSignInAndRestore(t *testing.T) {
	// Exercise real Argon2id password hashing against a real temp SQLite DB.
	b := openTestBackend(t, false)
	ctx := context.Background()

	has, err := b.HasAnyUser(ctx)
	if err != nil {
		t.Fatalf("HasAnyUser: %v", err)
	}
	if has {
		t.Fatal("fresh SQLite DB should have no users")
	}

	// Weak password is rejected by Toolsusy's real password policy.
	if _, err := b.CreateAccount(ctx, "Alex", "alex@example.com", "weak", "weak"); err == nil {
		t.Fatal("expected weak password to be rejected")
	}

	// Mismatched confirmation is rejected.
	if _, err := b.CreateAccount(ctx, "Alex", "alex@example.com", "StrongPass!99", "Different!99"); err == nil {
		t.Fatal("expected mismatched confirmation to be rejected")
	}

	// Valid registration creates the local account and remembers it.
	created, err := b.CreateAccount(ctx, "Alex", "Alex@Example.com", "StrongPass!99", "StrongPass!99")
	if err != nil {
		t.Fatalf("CreateAccount: %v", err)
	}
	if created.Email != "alex@example.com" || created.Name != "Alex" {
		t.Fatalf("unexpected user: %+v", created)
	}

	has, err = b.HasAnyUser(ctx)
	if err != nil || !has {
		t.Fatalf("HasAnyUser after create = %v, %v; want true", has, err)
	}

	// Duplicate local account is refused cleanly.
	if _, err := b.CreateAccount(ctx, "Alex 2", "alex@example.com", "StrongPass!99", "StrongPass!99"); err == nil {
		t.Fatal("expected duplicate email to fail in local mode")
	}

	// Remembered user restores on next launch.
	restored, ok, err := b.RestoredUser(ctx)
	if err != nil || !ok || restored.ID != created.ID {
		t.Fatalf("RestoredUser = %+v, %v, %v; want user ID %d", restored, ok, err, created.ID)
	}

	// SignOut clears remembered user.
	if err := b.SignOut(); err != nil {
		t.Fatalf("SignOut: %v", err)
	}
	if _, ok, err := b.RestoredUser(ctx); err != nil || ok {
		t.Fatalf("after SignOut RestoredUser = ok:%v err:%v; want false, nil", ok, err)
	}

	// Wrong password fails.
	if _, err := b.SignIn(ctx, "alex@example.com", "WrongPass!99", true); err == nil {
		t.Fatal("expected wrong password to fail")
	}

	// Unknown user fails without leaking details.
	if _, err := b.SignIn(ctx, "nobody@example.com", "StrongPass!99", true); err == nil {
		t.Fatal("expected unknown email to fail")
	}

	// Correct credentials succeed and re-remember.
	signedIn, err := b.SignIn(ctx, "ALEX@example.com", "StrongPass!99", true)
	if err != nil {
		t.Fatalf("SignIn: %v", err)
	}
	if signedIn.ID != created.ID {
		t.Fatalf("signed in ID %d, want %d", signedIn.ID, created.ID)
	}
}

func TestPrefsPersistAcrossReopen(t *testing.T) {
	dir := dataDirFor(t)
	ctx := context.Background()

	b1, err := OpenBackend(ctx, BackendOptions{DataDir: dir, Version: "v1.0.0", FastHash: true})
	if err != nil {
		t.Fatalf("open b1: %v", err)
	}

	// Favorites, folder and history belong to an account.
	if _, err := b1.CreateAccount(ctx, "Alex", "alex@example.com", "StrongPass!99", "StrongPass!99"); err != nil {
		t.Fatalf("CreateAccount: %v", err)
	}

	if err := b1.SetDarkTheme(false); err != nil {
		t.Fatalf("SetDarkTheme: %v", err)
	}
	if err := b1.SetThemeMode(ThemeSystem); err != nil {
		t.Fatalf("SetThemeMode: %v", err)
	}
	if err := b1.SetLanguage("Español"); err != nil {
		t.Fatalf("SetLanguage: %v", err)
	}
	if err := b1.SetCoreBudget(2); err != nil {
		t.Fatalf("SetCoreBudget: %v", err)
	}
	if err := b1.SetCheckUpdatesAtStart(true); err != nil {
		t.Fatalf("SetCheckUpdatesAtStart: %v", err)
	}
	if _, err := b1.ToggleFavorite("pdf-split"); err != nil {
		t.Fatalf("ToggleFavorite: %v", err)
	}
	if err := b1.SetOutputDir(dir); err != nil {
		t.Fatalf("SetOutputDir: %v", err)
	}
	if _, err := b1.RecordRun(RecentRun{
		ID:      "r1",
		Name:    "photo.png",
		Tool:    "Convert to JPEG",
		Success: true,
		At:      time.Now(),
	}); err != nil {
		t.Fatalf("RecordRun: %v", err)
	}

	if err := b1.Close(ctx); err != nil {
		t.Fatalf("close b1: %v", err)
	}

	b2, err := OpenBackend(ctx, BackendOptions{DataDir: dir, Version: "v1.0.0", FastHash: true})
	if err != nil {
		t.Fatalf("open b2: %v", err)
	}
	t.Cleanup(func() { _ = b2.Close(context.Background()) })

	if _, err := b2.SignIn(ctx, "alex@example.com", "StrongPass!99", false); err != nil {
		t.Fatalf("SignIn: %v", err)
	}

	p := b2.Prefs()
	if p.ThemeMode != ThemeSystem {
		t.Errorf("ThemeMode = %q, want system", p.ThemeMode)
	}
	if p.Language != "Español" {
		t.Errorf("Language = %q, want Español", p.Language)
	}
	if p.CoreBudget != 2 {
		t.Errorf("CoreBudget = %d, want 2", p.CoreBudget)
	}
	if !p.CheckUpdatesAtStart {
		t.Error("expected CheckUpdatesAtStart=true to persist")
	}
	if p.OutputDir != dir {
		t.Errorf("OutputDir = %q, want %q", p.OutputDir, dir)
	}
	if !slices.Contains(p.Favorites, "pdf-split") {
		t.Errorf("expected pdf-split in persisted favorites, got %v", p.Favorites)
	}
	if runs := b2.RecentRuns(); len(runs) != 1 || runs[0].Name != "photo.png" {
		t.Errorf("unexpected persisted RecentRuns: %+v", runs)
	}
	if err := b2.ClearRecentRuns(); err != nil {
		t.Fatalf("ClearRecentRuns: %v", err)
	}
	if len(b2.RecentRuns()) != 0 {
		t.Error("expected RecentRuns cleared")
	}
}

func TestPasswordStrength(t *testing.T) {
	score, msg, tone := PasswordStrength("")
	if score != 0 || tone != ToneMuted || msg == "" {
		t.Errorf("empty password: got %d %q %q", score, msg, tone)
	}

	score, _, tone = PasswordStrength("abc")
	if tone != ToneWarn || score > 2 {
		t.Errorf("short password: got score=%d tone=%q", score, tone)
	}

	score, msg, tone = PasswordStrength("StrongPass!2026")
	if score != 4 || tone != ToneOk || !strings.Contains(msg, "Strong") {
		t.Errorf("strong password: got score=%d tone=%q msg=%q", score, tone, msg)
	}
}
