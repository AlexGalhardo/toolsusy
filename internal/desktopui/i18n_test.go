package desktopui

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestI18nCatalogComplete(t *testing.T) {
	if len(messagesEN) == 0 {
		t.Fatal("messagesEN is empty")
	}

	for key, val := range messagesEN {
		if strings.TrimSpace(val) == "" {
			t.Errorf("en key %q has empty translation", key)
		}
	}

	for _, loc := range SupportedLocales {
		table, ok := i18nCatalog[loc]
		if !ok {
			t.Fatalf("locale %q missing from i18nCatalog", loc)
		}
		if loc == LocaleEN {
			continue
		}

		var missing, empty, extra []string
		for key := range messagesEN {
			val, exists := table[key]
			if !exists {
				missing = append(missing, key)
			} else if strings.TrimSpace(val) == "" {
				empty = append(empty, key)
			}
		}
		for key := range table {
			if _, exists := messagesEN[key]; !exists {
				extra = append(extra, key)
			}
		}

		slices.Sort(missing)
		slices.Sort(empty)
		slices.Sort(extra)

		if len(missing) > 0 {
			t.Errorf("locale %q missing %d keys: %v", loc, len(missing), missing)
		}
		if len(empty) > 0 {
			t.Errorf("locale %q has %d empty keys: %v", loc, len(empty), empty)
		}
		if len(extra) > 0 {
			t.Errorf("locale %q has %d unknown extra keys: %v", loc, len(extra), extra)
		}
	}

	// Verify every literal translation key referenced in package Go files exists in messagesEN.
	keyCallRe := regexp.MustCompile(`(?:\.t|Translate\([^,]+,)\s*\(\s*"([^"]+)"|Translate\([^,]+,\s*"([^"]+)"`)
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatalf("glob desktopui go files: %v", err)
	}
	for _, file := range files {
		if strings.HasSuffix(file, "_test.go") {
			continue
		}
		raw, err := os.ReadFile(file)
		if err != nil {
			t.Fatalf("read %s: %v", file, err)
		}
		for _, m := range keyCallRe.FindAllStringSubmatch(string(raw), -1) {
			key := m[1]
			if key == "" {
				key = m[2]
			}
			// A literal ending in a dot is the start of a name built at run
			// time; TestEveryDeveloperMessageIsTranslated covers those.
			if key == "" || strings.HasSuffix(key, ".") {
				continue
			}
			if _, ok := messagesEN[key]; !ok {
				t.Errorf("%s references unknown i18n key %q", file, key)
			}
		}
	}
}

func TestI18nPlaceholderParity(t *testing.T) {
	keys := make([]string, 0, len(messagesEN))
	for k := range messagesEN {
		keys = append(keys, k)
	}
	slices.Sort(keys)

	for _, key := range keys {
		want := extractFmtVerbs(messagesEN[key])
		for _, loc := range SupportedLocales {
			if loc == LocaleEN {
				continue
			}
			got := extractFmtVerbs(i18nCatalog[loc][key])
			if !slices.Equal(want, got) {
				t.Errorf("placeholder mismatch for key %q in %q: got %v, want %v (en=%q, %s=%q)",
					key, loc, got, want, messagesEN[key], loc, i18nCatalog[loc][key])
			}
		}
	}
}

// extractFmtVerbs returns the ordered Go fmt verb placeholders in s (e.g. "%s",
// "%d", "%.1f"), skipping escaped "%%" and non-verb percent literals like "%PDF-".
func extractFmtVerbs(s string) []string {
	var verbs []string
	for i := 0; i < len(s); i++ {
		if s[i] != '%' {
			continue
		}
		if i+1 >= len(s) {
			break
		}
		if s[i+1] == '%' {
			i++
			continue
		}

		j := i + 1
		// Flags: +, -, #, 0 (intentionally omit space so literal prose like "0% saved" is not misparsed as "% s")
		for j < len(s) && strings.ContainsRune("+-#0", rune(s[j])) {
			j++
		}
		// Optional argument index [n]
		if j < len(s) && s[j] == '[' {
			k := j + 1
			for k < len(s) && s[k] >= '0' && s[k] <= '9' {
				k++
			}
			if k > j+1 && k < len(s) && s[k] == ']' {
				j = k + 1
			}
		}
		// Optional width
		for j < len(s) && s[j] >= '0' && s[j] <= '9' {
			j++
		}
		// Optional precision
		if j < len(s) && s[j] == '.' {
			j++
			for j < len(s) && s[j] >= '0' && s[j] <= '9' {
				j++
			}
		}
		if j < len(s) && strings.ContainsRune("vTtbcdoOqxXUeEfFgGsp", rune(s[j])) {
			verbs = append(verbs, s[i:j+1])
			i = j
		}
	}
	return verbs
}

func TestParseLocaleAndTranslateFallback(t *testing.T) {
	cases := []struct {
		in   string
		want Locale
	}{
		{"", LocaleEN},
		{"en", LocaleEN},
		{"English", LocaleEN},
		{"pt-BR", LocalePTBR},
		{"pt_br", LocalePTBR},
		{"Português (BR)", LocalePTBR},
		{"es", LocaleES},
		{"Español", LocaleES},
		{"unknown", LocaleEN},
	}
	for _, tc := range cases {
		if got := ParseLocale(tc.in); got != tc.want {
			t.Errorf("ParseLocale(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}

	if got := Translate(LocalePTBR, "nonexistent.key"); got != "nonexistent.key" {
		t.Errorf("missing key fallback = %q, want key itself", got)
	}
	if got := Translate(LocaleEN, "image.many_images", 5); got != "5 images" {
		t.Errorf("formatted en = %q, want '5 images'", got)
	}
	if got := Translate(LocalePTBR, "image.many_images", 5); got != "5 imagens" {
		t.Errorf("formatted pt-BR = %q, want '5 imagens'", got)
	}
	if got := Translate(LocaleES, "image.many_images", 5); got != "5 imágenes" {
		t.Errorf("formatted es = %q, want '5 imágenes'", got)
	}
}

func TestI18nReactiveLanguageSwitchAndPersistence(t *testing.T) {
	ctx := context.Background()
	dataDir := dataDirFor(t)

	secrets := newMemorySecrets()

	b1, err := OpenBackend(ctx, BackendOptions{
		DataDir:  dataDir,
		Version:  "v0.11.0-i18n",
		FastHash: true,
		Secrets:  secrets,
		Tools:    stubs(nil),
	})
	if err != nil {
		t.Fatalf("OpenBackend b1: %v", err)
	}

	if _, err := b1.CreateAccount(ctx, "Alex", "alex@example.com", "StrongPass!2026", "StrongPass!2026"); err != nil {
		_ = b1.Close(ctx)
		t.Fatalf("CreateAccount: %v", err)
	}

	app1, err := NewApp(ctx, b1, &fakeHost{})
	if err != nil {
		_ = b1.Close(ctx)
		t.Fatalf("NewApp: %v", err)
	}

	tt := ui.NewTester(app1.View, 1366, 840)

	// Starts in English.
	if !tt.HasText("What do you need to do?") {
		t.Fatalf("expected English Home heading, texts=%q", tt.Texts())
	}

	// Open Settings and click Português (BR).
	if err := tt.Click("Settings"); err != nil {
		t.Fatalf("click Settings: %v", err)
	}
	if !tt.HasText("CPU cores for parallel work") {
		t.Fatalf("expected English Settings heading, texts=%q", tt.Texts())
	}

	if err := tt.Click("Português (BR)"); err != nil {
		t.Fatalf("click Português (BR): %v", err)
	}
	tt.Frame()

	if !tt.HasText("Configurações") || !tt.HasText("Núcleos de CPU para trabalho paralelo") {
		t.Fatalf("expected Portuguese Settings immediately after click, texts=%q", tt.Texts())
	}

	// Verify major screens render in Portuguese.
	app1.OpenHome("", "home")
	tt.Frame()
	if !tt.HasText("O que você precisa fazer?") {
		t.Fatalf("expected Portuguese Home heading, texts=%q", tt.Texts())
	}

	app1.OpenTool("image-convert")
	tt.Frame()
	if !tt.HasText("Solte imagens aqui") {
		t.Fatalf("expected Portuguese Image Convert drop text, texts=%q", tt.Texts())
	}

	app1.OpenTool("pdf-merge")
	tt.Frame()
	if !tt.HasText("Solte PDFs aqui") {
		t.Fatalf("expected Portuguese PDF Merge drop text, texts=%q", tt.Texts())
	}

	app1.OpenTool("video-compress")
	tt.Frame()
	if !tt.HasText("Solte vídeos ou áudios aqui") {
		t.Fatalf("expected Portuguese Video Compress drop text, texts=%q", tt.Texts())
	}

	app1.OpenTool("json-format")
	tt.Frame()
	if !tt.HasText("Formatar, validar e converter dados") || !tt.HasText("JSON válido") {
		t.Fatalf("expected Portuguese Data tool texts, texts=%q", tt.Texts())
	}

	app1.OpenHistory()
	tt.Frame()
	if !tt.HasText("Fila e histórico") {
		t.Fatalf("expected Portuguese History title, texts=%q", tt.Texts())
	}

	app1.OpenLearn()
	tt.Frame()
	if !tt.HasText("PNG, JPEG, WebP ou AVIF?") {
		t.Fatalf("expected Portuguese Learn title, texts=%q", tt.Texts())
	}

	app1.OpenAssistants()
	tt.Frame()
	if !tt.HasText("Assistentes (MCP)") {
		t.Fatalf("expected Portuguese Assistants title, texts=%q", tt.Texts())
	}

	app1.OpenChangelog()
	tt.Frame()
	if !tt.HasText("Novidades") {
		t.Fatalf("expected Portuguese Changelog title, texts=%q", tt.Texts())
	}

	// Switch to Spanish via Settings segmented control.
	app1.OpenSettings()
	tt.Frame()
	if err := tt.Click("Español"); err != nil {
		t.Fatalf("click Español: %v", err)
	}
	tt.Frame()
	if !tt.HasText("Ajustes") || !tt.HasText("Núcleos de CPU para trabajo paralelo") {
		t.Fatalf("expected Spanish Settings immediately after click, texts=%q", tt.Texts())
	}

	app1.OpenHome("", "home")
	tt.Frame()
	if !tt.HasText("¿Qué necesitas hacer?") {
		t.Fatalf("expected Spanish Home heading, texts=%q", tt.Texts())
	}

	// Switch to Portuguese via BCP-47 code and verify reactive hygiene before closing.
	app1.SetLanguage("pt-BR")
	tt.Frame()
	if !tt.HasText("O que você precisa fazer?") {
		t.Fatalf("expected Portuguese Home after SetLanguage('pt-BR'), texts=%q", tt.Texts())
	}

	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("MyGo untracked signal reads: %v", u)
	}
	if ow := tt.OwnedWrites(); len(ow) > 0 {
		t.Errorf("MyGo owned writes: %v", ow)
	}
	if dm := tt.DisposedMemos(); len(dm) > 0 {
		t.Errorf("MyGo disposed memos: %v", dm)
	}

	tt.Close()
	if err := app1.Close(ctx); err != nil {
		t.Fatalf("app1.Close: %v", err)
	}
	if err := b1.Close(ctx); err != nil {
		t.Fatalf("b1.Close: %v", err)
	}

	// Reopen backend with the same credential store and verify persisted
	// language restores straight into Portuguese on the signed-in Home screen.
	b2, err := OpenBackend(ctx, BackendOptions{
		DataDir:  dataDir,
		Version:  "v0.11.0-i18n",
		FastHash: true,
		Secrets:  secrets,
		Tools:    stubs(nil),
	})
	if err != nil {
		t.Fatalf("OpenBackend b2: %v", err)
	}
	t.Cleanup(func() { _ = b2.Close(context.Background()) })

	app2, err := NewApp(ctx, b2, &fakeHost{})
	if err != nil {
		t.Fatalf("NewApp b2: %v", err)
	}
	t.Cleanup(func() { _ = app2.Close(context.Background()) })

	tt2 := ui.NewTester(app2.View, 1366, 840)
	t.Cleanup(tt2.Close)

	if !tt2.HasText("O que você precisa fazer?") {
		t.Fatalf("expected reopened app to render Home in Portuguese, texts=%q", tt2.Texts())
	}
	// Sign out and verify the auth screen also stays in Portuguese.
	if err := tt2.Click("Sair"); err != nil {
		t.Fatalf("click Sair: %v", err)
	}
	tt2.Frame()
	if !tt2.HasText("Seus arquivos ficam neste computador.") || !tt2.HasText("Entrar") {
		t.Fatalf("expected Portuguese Sign-in screen after sign-out, texts=%q", tt2.Texts())
	}
	if u := tt2.Untracked(); len(u) > 0 {
		t.Errorf("reopened MyGo untracked signal reads: %v", u)
	}
	if ow := tt2.OwnedWrites(); len(ow) > 0 {
		t.Errorf("reopened MyGo owned writes: %v", ow)
	}
	if dm := tt2.DisposedMemos(); len(dm) > 0 {
		t.Errorf("reopened MyGo disposed memos: %v", dm)
	}
}
