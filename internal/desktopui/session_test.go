package desktopui

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/AlexGalhardo/transylo/app/tools"
)

const testPassword = "StrongPass!2026"

// memorySecrets stands in for the system credential store, which tests must not
// write to.
type memorySecrets struct {
	mu     sync.Mutex
	values map[string]string
}

func newMemorySecrets() *memorySecrets { return &memorySecrets{values: map[string]string{}} }

func (m *memorySecrets) Get(key string) ([]byte, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	v, ok := m.values[key]
	if !ok {
		return nil, errors.New("no secret")
	}

	return []byte(v), nil
}

func (m *memorySecrets) Set(key string, value []byte) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.values[key] = string(value)

	return nil
}

func (m *memorySecrets) Delete(key string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.values, key)

	return nil
}

func (m *memorySecrets) only(t *testing.T) (key, value string) {
	t.Helper()

	m.mu.Lock()
	defer m.mu.Unlock()

	if len(m.values) != 1 {
		t.Fatalf("secrets = %d, want 1", len(m.values))
	}

	for k, v := range m.values {
		key, value = k, v
	}

	return key, value
}

func openWith(t *testing.T, opts BackendOptions) *Backend {
	t.Helper()

	opts.FastHash = true

	b, err := OpenBackend(t.Context(), opts)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { closeBackend(t, b) })

	return b
}

func signUp(t *testing.T, b *Backend, email string) {
	t.Helper()

	if _, err := b.CreateAccount(t.Context(), "Person", email, testPassword, testPassword); err != nil {
		t.Fatal(err)
	}
}

func restored(t *testing.T, b *Backend) (string, bool) {
	t.Helper()

	u, ok, err := b.RestoredUser(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	return u.Email, ok
}

// Editing a number in the preferences file used to sign in as any account.
func TestTheRememberedSignInCannotBeForgedFromTheDataDirectory(t *testing.T) {
	dir := t.TempDir()
	secrets := newMemorySecrets()

	first, err := OpenBackend(t.Context(), BackendOptions{DataDir: dir, FastHash: true, Secrets: secrets})
	if err != nil {
		t.Fatal(err)
	}

	signUp(t, first, "a@example.com")
	closeBackend(t, first)

	if err := os.WriteFile(filepath.Join(dir, prefsFileName), []byte(`{"remember_user_id":1}`), 0o600); err != nil {
		t.Fatal(err)
	}

	forged := openWith(t, BackendOptions{DataDir: dir, Secrets: newMemorySecrets()})
	if email, ok := restored(t, forged); ok {
		t.Fatalf("a preferences file signed in as %s", email)
	}
}

func TestTheRememberTokenIsSingleUseHashedAndExpires(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	secrets := newMemorySecrets()
	dir := t.TempDir()
	b := openWith(t, BackendOptions{DataDir: dir, Secrets: secrets, Now: func() time.Time { return now }})
	signUp(t, b, "a@example.com")

	key, issued := secrets.only(t)
	_, secret, _ := strings.Cut(issued, ".")

	var stored string
	if err := b.accounts.DB.QueryRowContext(t.Context(), "SELECT hash FROM remember_tokens").Scan(&stored); err != nil {
		t.Fatal(err)
	}

	if strings.Contains(stored, secret) {
		t.Error("the database holds the secret itself")
	}

	prefs, err := os.ReadFile(filepath.Join(dir, prefsFileName))
	if err == nil && strings.Contains(string(prefs), secret) {
		t.Error("the preferences file holds the secret")
	}

	if email, ok := restored(t, b); !ok || email != "a@example.com" {
		t.Fatalf("restore = %q, %v", email, ok)
	}

	if _, next := secrets.only(t); next == issued {
		t.Error("the token was not replaced after use")
	}

	// A copy of the used token is worthless.
	_, current := secrets.only(t)
	if err := secrets.Set(key, []byte(issued)); err != nil {
		t.Fatal(err)
	}

	if _, ok := restored(t, b); ok {
		t.Error("a used token signed in again")
	}

	if err := secrets.Set(key, []byte(current)); err != nil {
		t.Fatal(err)
	}

	now = now.Add(rememberFor + time.Second)

	if _, ok := restored(t, b); ok {
		t.Error("an expired token signed in")
	}
}

func TestSignOutAndPasswordChangeRevokeTheRememberedSignIn(t *testing.T) {
	secrets := newMemorySecrets()
	b := openWith(t, BackendOptions{DataDir: t.TempDir(), Secrets: secrets})
	signUp(t, b, "a@example.com")

	key, issued := secrets.only(t)

	if err := b.SignOut(); err != nil {
		t.Fatal(err)
	}

	if err := secrets.Set(key, []byte(issued)); err != nil {
		t.Fatal(err)
	}

	if _, ok := restored(t, b); ok {
		t.Fatal("signing out left the token usable")
	}

	user, err := b.SignIn(t.Context(), "a@example.com", testPassword, true)
	if err != nil {
		t.Fatal(err)
	}

	if err := b.accounts.ChangePassword(t.Context(), user, "Another!2027pw", ""); err != nil {
		t.Fatal(err)
	}

	if _, ok := restored(t, b); ok {
		t.Error("a token from before the password change signed in")
	}

	// Not asking to be remembered forgets whoever was.
	if _, err := b.SignIn(t.Context(), "a@example.com", "Another!2027pw", true); err != nil {
		t.Fatal(err)
	}

	if _, err := b.SignIn(t.Context(), "a@example.com", "Another!2027pw", false); err != nil {
		t.Fatal(err)
	}

	if _, ok := restored(t, b); ok {
		t.Error("a sign-in without remember me left a token behind")
	}
}

func TestSignInHasTheWebLoginsLimitsAndSaysNothingAboutTheAccount(t *testing.T) {
	b := openWith(t, BackendOptions{DataDir: t.TempDir()})
	signUp(t, b, "a@example.com")

	_, unknown := b.SignIn(t.Context(), "nobody@example.com", testPassword, false)
	_, wrong := b.SignIn(t.Context(), "a@example.com", "Wrong!2026pw", false)

	if !errors.Is(unknown, ErrBadCredentials) || !errors.Is(wrong, ErrBadCredentials) {
		t.Fatalf("unknown = %v, wrong = %v", unknown, wrong)
	}

	for range 4 {
		_, _ = b.SignIn(t.Context(), "a@example.com", "Wrong!2026pw", false)
	}

	// Five a minute: the right password is refused too, so guessing gains nothing.
	_, err := b.SignIn(t.Context(), "A@Example.com ", testPassword, false)

	throttled, ok := errors.AsType[*ThrottledError](err)
	if !ok || throttled.RetryAfter <= 0 {
		t.Fatalf("err = %v, want a *ThrottledError with a wait", err)
	}
}

func TestAccountDataNeedsASignedInAccountAndStaysWithIt(t *testing.T) {
	b := openWith(t, BackendOptions{DataDir: t.TempDir()})

	if err := b.SetOutputDir("x"); !errors.Is(err, ErrSignedOut) {
		t.Errorf("err = %v, want ErrSignedOut", err)
	}

	dirA := t.TempDir()

	signUp(t, b, "a@example.com")

	if err := b.SetOutputDir(dirA); err != nil {
		t.Fatal(err)
	}

	if _, err := b.ToggleFavorite("pdf-split"); err != nil {
		t.Fatal(err)
	}

	if _, err := b.RecordRun(RecentRun{ID: "a-run", Name: "a-secret.png"}); err != nil {
		t.Fatal(err)
	}

	if err := b.SignOut(); err != nil {
		t.Fatal(err)
	}

	signUp(t, b, "b@example.com")

	p := b.Prefs()
	if p.OutputDir == dirA || slices.Contains(p.Favorites, "pdf-split") || len(p.RecentRuns) != 0 {
		t.Errorf("the second account sees the first one's data: %+v", p)
	}

	if _, err := b.SignIn(t.Context(), "a@example.com", testPassword, false); err != nil {
		t.Fatal(err)
	}

	p = b.Prefs()
	if p.OutputDir != dirA || !slices.Contains(p.Favorites, "pdf-split") || len(p.RecentRuns) != 1 {
		t.Errorf("the first account lost its data: %+v", p)
	}

	raw, err := os.ReadFile(filepath.Join(b.dataDir, prefsFileName))
	if err != nil || !json.Valid(raw) {
		t.Fatalf("preferences file: %v", err)
	}
}

// heldConverter finishes only when the test lets it, even after cancellation,
// like a job that was already past its last check.
type heldConverter struct {
	ImageConverter
	started chan struct{}
	finish  chan struct{}
	dir     string
}

func (h *heldConverter) ConvertFile(
	_ context.Context, info ImageFileInfo, _ tools.ImageConvertOptions, _ string,
) (ConvertOutcome, error) {
	h.started <- struct{}{}
	<-h.finish

	return ConvertOutcome{
		OutputPath: filepath.Join(h.dir, "a-result.jpg"),
		OutputName: "a-result.jpg",
		BytesIn:    info.SizeBytes,
		BytesOut:   1,
	}, nil
}

func TestNothingOfAnAccountSurvivesSignOutNotEvenALateJob(t *testing.T) {
	held := &heldConverter{
		ImageConverter: NewLocalImageConverter(t.Context(), t.TempDir()),
		started:        make(chan struct{}, 1),
		finish:         make(chan struct{}),
		dir:            t.TempDir(),
	}
	b := openWith(t, BackendOptions{DataDir: t.TempDir(), ImageConverter: held})
	signUp(t, b, "a@example.com")

	if err := b.SetOutputDir(held.dir); err != nil {
		t.Fatal(err)
	}

	app, err := NewApp(t.Context(), b, &fakeHost{})
	if err != nil {
		t.Fatal(err)
	}

	tt := ui.NewTester(app.View, 1366, 840)
	t.Cleanup(tt.Close)

	signIn := func(email string) {
		app.AuthMode.Set(AuthSignIn)
		app.AuthEmail.Set(email)
		app.AuthPassword.Set(testPassword)
		app.SubmitAuth()
		waitFor(t, tt, "sign-in", func() bool { return !app.AuthBusy.Peek() })

		if !app.SignedIn.Peek() {
			t.Fatalf("sign-in failed: %s", app.AuthError.Peek())
		}
	}

	signIn("a@example.com")

	app.OpenTool("image-convert")
	app.AddImagePaths([]string{writeSeedPNG(t, t.TempDir(), "a-photo.png", 8, 8)})
	app.DataInput.Set(`{"a":"secret"}`)
	app.SearchQuery.Set("a search")
	app.PDFOutputName.Set("a-merged")
	app.StartBatch(false)

	select {
	case <-held.started:
	case <-time.After(10 * time.Second):
		t.Fatal("the job did not start")
	}

	app.SignOut()
	tt.Frame()

	if _, err := b.CreateAccount(t.Context(), "Other", "b@example.com", testPassword, testPassword); err != nil {
		t.Fatal(err)
	}

	if err := b.SignOut(); err != nil {
		t.Fatal(err)
	}

	signIn("b@example.com")
	close(held.finish)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	done := make(chan struct{})

	go func() { app.background.Wait(); close(done) }()

	select {
	case <-done:
	case <-ctx.Done():
		t.Fatal("the job never ended")
	}

	tt.Frame()

	if len(app.Files.Peek()) != 0 || app.BatchStatus.Peek() != BatchEmpty || app.BatchSummary.Peek() != "" {
		t.Errorf("files of the earlier account: %+v %q", app.Files.Peek(), app.BatchStatus.Peek())
	}

	if app.DataInput.Peek() != DefaultSampleJSON || app.SearchQuery.Peek() != "" || app.PDFOutputName.Peek() != "merged" {
		t.Errorf("drafts of the earlier account are still there")
	}

	if app.OutputDir.Peek() == held.dir || len(app.RecentRuns.Peek()) != 0 || len(b.Prefs().RecentRuns) != 0 {
		t.Errorf("history or folder of the earlier account: %q %+v", app.OutputDir.Peek(), app.RecentRuns.Peek())
	}

	if err := app.Close(ctx); err != nil {
		t.Fatal(err)
	}
}
