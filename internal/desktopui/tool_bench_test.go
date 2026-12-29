package desktopui

import (
	"archive/zip"
	"context"
	"image"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/AlexGalhardo/toolsusy/internal/files"
	"github.com/AlexGalhardo/toolsusy/internal/jobs"
)

type toolFixture struct {
	backend *Backend
	app     *App
	host    *fakeHost
	tt      *ui.Tester
	out     string
}

// newToolFixture is a signed-in app. With no held or extra stubs, every tool
// that needs no engine is the real one.
func newToolFixture(t *testing.T, extra func(*files.Store) []jobs.Tool) toolFixture {
	t.Helper()

	b := openWith(
		t,
		BackendOptions{
			DataDir: dataDirFor(t),
			Secrets: newMemorySecrets(),
			Tools: func(store *files.Store) []jobs.Tool {
				registered := stubs(nil)(store)
				if extra != nil {
					registered = append(registered, extra(store)...)
				}

				return registered
			},
		},
	)
	signUp(t, b, "a@example.com")

	out := filepath.Join(t.TempDir(), "results")
	if err := b.SetOutputDir(out); err != nil {
		t.Fatalf("SetOutputDir: %v", err)
	}

	host := &fakeHost{}

	app, err := NewApp(context.Background(), b, host)
	if err != nil {
		t.Fatalf("NewApp: %v", err)
	}

	t.Cleanup(func() {
		if err := app.Close(context.Background()); err != nil {
			t.Errorf("close the app: %v", err)
		}
	})

	tt := ui.NewTester(app.View, 1366, 840)
	t.Cleanup(tt.Close)

	return toolFixture{backend: b, app: app, host: host, tt: tt, out: out}
}

func (f toolFixture) open(slug string) *toolBench {
	f.app.OpenTool(slug)
	f.tt.Frame()

	return f.app.bench(slug)
}

func (f toolFixture) start(t *testing.T, bench *toolBench) {
	t.Helper()

	if err := f.tt.Click("Start"); err != nil {
		t.Fatalf("click Start: %v (error=%q)", err, bench.errText.Peek())
	}

	waitFor(t, f.tt, "the run to end", func() bool { return bench.status.Peek() != BatchRunning })
}

func checkHygiene(t *testing.T, tt *ui.Tester) {
	t.Helper()

	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("MyGo untracked signal reads: %v", u)
	}
	if ow := tt.OwnedWrites(); len(ow) > 0 {
		t.Errorf("MyGo owned writes: %v", ow)
	}
	if dm := tt.DisposedMemos(); len(dm) > 0 {
		t.Errorf("MyGo disposed memos: %v", dm)
	}
}

// Every tool of the catalogue opens a screen of its own: the data tool, a
// developer screen, or one that can take its input and start it.
func TestEveryCatalogToolOpensAScreen(t *testing.T) {
	f := newToolFixture(t, nil)

	for _, e := range LoadCatalog() {
		f.app.OpenTool(e.Name)
		f.tt.Frame()

		route := f.app.ActiveRoute.Peek()

		switch {
		case e.Name == "json-format" || e.Name == "data-convert":
			if route != RouteDataTool {
				t.Errorf("%s: route %q, want the data tool", e.Name, route)
			}
		case e.Name == "api-client":
			if route != RouteAPIClient {
				t.Errorf("%s: route %q, want %q", e.Name, route, RouteAPIClient)
			}
		case e.Client:
			if route != RouteDev || f.app.ActiveTool.Peek() != e.Name || devScreens[e.Name] == nil {
				t.Errorf("%s: route %q of %q, want its developer screen", e.Name, route, f.app.ActiveTool.Peek())
				continue
			}

			if !f.tt.HasText(e.Title) || !f.tt.HasText(Translate(LocaleEN, "dev.subtitle."+e.Name)) {
				t.Errorf("%s: the screen has no title or subtitle: %q", e.Name, f.tt.Texts())
			}
		case ownScreens[e.Name] != "":
			if route != ownScreens[e.Name] {
				t.Errorf("%s: route %q, want %q", e.Name, route, ownScreens[e.Name])
			}
		default:
			if route != RouteTool || f.app.ActiveTool.Peek() != e.Name {
				t.Errorf("%s: route %q of %q, want its own screen", e.Name, route, f.app.ActiveTool.Peek())
				continue
			}

			if !f.tt.HasText(e.Title) {
				t.Errorf("%s: the screen has no title: %q", e.Name, f.tt.Texts())
			}

			input := "Drop files here"
			switch toolSpecs[e.Name].max {
			case 0:
				input = "Link"
			case 1:
				input = "Drop a file here"
			}

			if !f.tt.HasText(input) || !f.tt.HasText("Start") {
				t.Errorf("%s: no input %q or no Start button: %q", e.Name, input, f.tt.Texts())
			}
		}

		if t.Failed() {
			break
		}
	}

	checkHygiene(t, f.tt)
}

func TestAScreenNamesTheMissingEngineAndDoesNotStart(t *testing.T) {
	f := newToolFixture(t, nil)
	f.backend.work.has = func(string) bool { return false }

	for _, e := range pipelineEntries() {
		if ownScreens[e.Name] != "" || len(toolSpecs[e.Name].engines) == 0 {
			continue
		}

		bench := f.open(e.Name)

		for _, engine := range toolSpecs[e.Name].engines {
			if !slices.ContainsFunc(f.tt.Texts(), func(s string) bool {
				return strings.Contains(s, engineTitles[engine])
			}) {
				t.Errorf("%s: does not name %s: %q", e.Name, engine, f.tt.Texts())
			}
		}

		f.app.RunTool(e.Name)
		if bench.status.Peek() == BatchRunning {
			t.Errorf("%s: started without its engine", e.Name)
		}
	}

	checkHygiene(t, f.tt)
}

func TestPixelArtToSVGRunsFromTheScreen(t *testing.T) {
	f := newToolFixture(t, nil)
	bench := f.open("pixels-to-svg")

	f.app.AddToolPaths("pixels-to-svg", []string{writeSeedPNG(t, t.TempDir(), "sprite.png", 16, 16)})
	f.tt.Frame()

	if !f.tt.HasText("sprite.png") {
		t.Fatalf("the file is not listed (error=%q)", bench.errText.Peek())
	}

	f.start(t, bench)

	results := bench.results.Peek()
	if bench.status.Peek() != BatchFinished || len(results) != 1 {
		t.Fatalf("status %q, error %q", bench.status.Peek(), bench.errText.Peek())
	}

	raw, err := os.ReadFile(results[0].Path)
	if err != nil || !strings.Contains(string(raw), "<svg") {
		t.Fatalf("result %s is not an SVG: %v", results[0].Path, err)
	}

	if !f.tt.HasText(results[0].Name) {
		t.Errorf("the result is not listed: %q", f.tt.Texts())
	}

	openFile := "Open " + results[0].Name
	if err := f.tt.Click(openFile); err == nil {
		t.Errorf("an SVG runs scripts in a browser and must not be offered to open")
	}

	if err := f.tt.Click("Open output folder"); err != nil {
		t.Fatalf("open the folder: %v", err)
	}
	waitFor(t, f.tt, "the folder to open", func() bool { return len(f.host.opened()) == 1 })

	runs := f.app.RecentRuns.Peek()
	if len(runs) != 1 || runs[0].ToolName != "pixels-to-svg" || !runs[0].Success {
		t.Errorf("history = %+v", runs)
	}

	checkHygiene(t, f.tt)
}

func TestSpriteSheetIsSplitAndBuiltBack(t *testing.T) {
	f := newToolFixture(t, nil)

	split := f.open("sprite-split")
	split.form.text["cell_w"].Set("16")
	split.form.text["cell_h"].Set("16")
	// The builder takes a zip of frames and nothing else.
	split.form.flags["metadata/json-hash"].Set(false)
	f.app.AddToolPaths("sprite-split", []string{writeSeedPNG(t, t.TempDir(), "sheet.png", 32, 16)})
	f.tt.Frame()
	f.start(t, split)

	results := split.results.Peek()
	if split.status.Peek() != BatchFinished || len(results) == 0 {
		t.Fatalf("split: status %q, error %q", split.status.Peek(), split.errText.Peek())
	}

	frames := slices.IndexFunc(results, func(r savedFile) bool { return filepath.Ext(r.Name) == ".zip" })
	if frames < 0 {
		t.Fatalf("split gave no zip of frames: %+v", results)
	}

	build := f.open("sprite-build")
	f.app.AddToolPaths("sprite-build", []string{results[frames].Path})
	f.tt.Frame()
	f.start(t, build)

	built := build.results.Peek()
	png := slices.IndexFunc(built, func(r savedFile) bool { return filepath.Ext(r.Name) == ".png" })
	if build.status.Peek() != BatchFinished || png < 0 {
		t.Fatalf("build: status %q, error %q, results %+v", build.status.Peek(), build.errText.Peek(), built)
	}

	checkHygiene(t, f.tt)
}

func TestArchiveIsCreatedAndExtracted(t *testing.T) {
	f := newToolFixture(t, nil)
	in := t.TempDir()

	create := f.open("archive-create")
	f.app.AddToolPaths("archive-create", []string{
		writeSeedPNG(t, in, "one.png", 8, 8), writeSeedPNG(t, in, "two.png", 8, 8),
	})
	create.form.text["format"].Set("gz")
	f.tt.Frame()

	// gz holds one file, which the form says before spending a conversion.
	f.app.RunTool("archive-create")
	f.tt.Frame()
	if create.status.Peek() == BatchRunning || create.errText.Peek() == "" {
		t.Fatalf("gz of two files: status %q, error %q", create.status.Peek(), create.errText.Peek())
	}

	create.form.text["format"].Set("zip")
	create.form.text["name"].Set("pair")
	f.tt.Frame()
	f.start(t, create)

	results := create.results.Peek()
	if create.status.Peek() != BatchFinished || len(results) != 1 || results[0].Name != "pair.zip" {
		t.Fatalf("create: status %q, error %q, results %+v", create.status.Peek(), create.errText.Peek(), results)
	}

	extract := f.open("archive-extract")
	f.app.AddToolPaths("archive-extract", []string{results[0].Path})
	f.tt.Frame()
	f.start(t, extract)

	if extract.status.Peek() != BatchFinished || len(extract.results.Peek()) != 2 {
		t.Fatalf("extract: status %q, error %q", extract.status.Peek(), extract.errText.Peek())
	}

	for _, r := range extract.results.Peek() {
		file, err := os.Open(r.Path)
		if err != nil {
			t.Fatal(err)
		}
		_, format, err := image.DecodeConfig(file)
		_ = file.Close()
		if err != nil || format != "png" {
			t.Errorf("%s: %q, %v", r.Name, format, err)
		}
	}

	checkHygiene(t, f.tt)
}

// What comes out of an archive is whatever somebody put in it, so the desktop
// must never hand one of those files to its default application.
func TestExtractedFilesAreNeverOpenedDirectly(t *testing.T) {
	f := newToolFixture(t, nil)

	path := filepath.Join(t.TempDir(), "hostile.zip")
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}

	w := zip.NewWriter(file)
	for _, name := range []string{"run.bat", "photo.png"} {
		member, err := w.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := member.Write([]byte("@echo off\r\n")); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}

	bench := f.open("archive-extract")
	f.app.AddToolPaths("archive-extract", []string{path})
	f.tt.Frame()
	f.start(t, bench)

	for _, r := range bench.results.Peek() {
		if canOpenResult("archive-extract", r.Name) {
			t.Errorf("%s from an archive can be opened", r.Name)
		}
		f.app.OpenResult("archive-extract", r.Path)
	}

	for name, want := range map[string]bool{
		"a.pdf": true, "a.PNG": true, "a.mp4": true, "a.bat": false, "a.exe": false, "a.lnk": false,
		"a.svg": false, "a.html": false, "a": false,
	} {
		if got := canOpenResult("pdf-rotate", name); got != want {
			t.Errorf("canOpenResult(%q) = %v, want %v", name, got, want)
		}
	}

	if len(f.host.opened()) != 0 {
		t.Errorf("opened %v", f.host.opened())
	}
}

func TestABadInputIsExplainedOnTheScreen(t *testing.T) {
	f := newToolFixture(t, func(store *files.Store) []jobs.Tool {
		return []jobs.Tool{&stubTool{
			name: "pdf-sign", store: store, convert: joined,
			accepted: []string{"application/pdf", "application/x-pkcs12"},
		}}
	})
	dir := t.TempDir()
	text := filepath.Join(dir, "notes.png")
	if err := os.WriteFile(text, []byte("just some words"), 0o600); err != nil {
		t.Fatal(err)
	}

	bench := f.open("pixels-to-svg")
	f.app.AddToolPaths("pixels-to-svg", []string{text})
	f.tt.Frame()

	if len(bench.files.Peek()) != 0 || bench.errText.Peek() == "" || !f.tt.HasText(bench.errText.Peek()) {
		t.Fatalf("files %v, error %q", bench.files.Peek(), bench.errText.Peek())
	}

	// A tool that takes one file replaces it; one that takes two refuses a third.
	png := writeSeedPNG(t, dir, "a.png", 8, 8)
	other := writeSeedPNG(t, dir, "b.png", 8, 8)
	f.app.AddToolPaths("pixels-to-svg", []string{png})
	f.app.AddToolPaths("pixels-to-svg", []string{other})
	if got := bench.files.Peek(); len(got) != 1 || got[0].Name != "b.png" {
		t.Errorf("files = %+v", got)
	}

	compare := f.open("pdf-compare")
	pdfs := make([]string, 3)
	for i := range pdfs {
		pdfs[i] = filepath.Join(dir, string(rune('a'+i))+".pdf")
		if err := os.WriteFile(pdfs[i], []byte(minimalPDF), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	f.app.AddToolPaths("pdf-compare", pdfs)
	f.tt.Frame()
	if len(compare.files.Peek()) != 2 || compare.errText.Peek() == "" {
		t.Errorf("files = %d, error %q", len(compare.files.Peek()), compare.errText.Peek())
	}

	sign := f.open("pdf-sign")
	f.app.AddToolPaths("pdf-sign", pdfs[:2])
	sign.form.text["password"].Set("secret")
	f.app.RunTool("pdf-sign")
	if sign.status.Peek() == BatchRunning || !strings.Contains(sign.errText.Peek(), ".p12") {
		t.Errorf("two PDFs and no certificate: status %q, error %q", sign.status.Peek(), sign.errText.Peek())
	}

	checkHygiene(t, f.tt)
}

// The password of a protected PDF must not stay in the local database after the
// conversion that used it.
func TestSecretOptionsDoNotOutliveTheRun(t *testing.T) {
	f := newToolFixture(t, func(store *files.Store) []jobs.Tool {
		return []jobs.Tool{&stubTool{
			name: "pdf-protect", store: store, convert: joined, accepted: []string{"application/pdf"},
		}}
	})

	doc := filepath.Join(t.TempDir(), "doc.pdf")
	if err := os.WriteFile(doc, []byte(minimalPDF), 0o600); err != nil {
		t.Fatal(err)
	}

	bench := f.open("pdf-protect")
	f.app.AddToolPaths("pdf-protect", []string{doc})
	bench.form.text["owner_password"].Set("Owner-Secret-123")
	bench.form.text["user_password"].Set("User-Secret-456")
	f.tt.Frame()

	if f.tt.HasText("Owner-Secret-123") {
		t.Error("the password is drawn in clear")
	}

	f.start(t, bench)

	if bench.status.Peek() != BatchFinished {
		t.Fatalf("status %q, error %q", bench.status.Peek(), bench.errText.Peek())
	}

	for _, options := range storedOptions(t, f.backend) {
		if strings.Contains(options, "Secret") {
			t.Errorf("the conversion row still holds a password: %s", options)
		}
	}

	f.app.SignOut()
	if got := f.app.bench("pdf-protect"); got != nil && got.form.text["owner_password"].Peek() != "" {
		t.Error("the password stayed in memory after sign-out")
	}
}

func TestStartupScrubsOrphanedSecretConversionRows(t *testing.T) {
	dir := dataDirFor(t)
	secrets := newMemorySecrets()

	b1, err := OpenBackend(t.Context(), BackendOptions{
		DataDir:  dir,
		FastHash: true,
		Secrets:  secrets,
		Tools:    stubs(nil),
	})
	if err != nil {
		t.Fatalf("OpenBackend(1): %v", err)
	}

	signUp(t, b1, "crash@example.com")
	userID := b1.signedInID()
	now := time.Now().UTC()
	exp := now.Add(24 * time.Hour)

	type seedRow struct {
		id      string
		tool    string
		status  string
		options string
	}

	seeds := []seedRow{
		{
			id:      "01ORPHANPENDING00000000001",
			tool:    "pdf-protect",
			status:  string(jobs.Pending),
			options: `{"owner_password":"Owner-Secret-1","user_password":"User-Secret-1"}`,
		},
		{
			id:      "01ORPHANRUNNING00000000002",
			tool:    "pdf-protect",
			status:  string(jobs.Running),
			options: `{"owner_password":"Owner-Secret-2"}`,
		},
		{
			id:      "01DONESECRET00000000000003",
			tool:    "pdf-unlock",
			status:  string(jobs.Finished),
			options: `{"password":"Unlock-Secret-3"}`,
		},
		{
			id:      "01NONSECRET000000000000004",
			tool:    "pixels-to-svg",
			status:  string(jobs.Finished),
			options: `{"scale":2}`,
		},
	}

	for _, s := range seeds {
		_, err := b1.accounts.DB.ExecContext(
			t.Context(),
			`INSERT INTO conversions (id, user_id, tool, status, progress, phase, bytes_in, bytes_out, cpu_ms, options, expires_at, created_at, updated_at)
			 VALUES (?, ?, ?, ?, 0, '', 0, 0, 0, ?, ?, ?, ?)`,
			s.id,
			userID,
			s.tool,
			s.status,
			s.options,
			exp,
			now,
			now,
		)
		if err != nil {
			t.Fatalf("seed %s: %v", s.id, err)
		}
	}

	closeCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := b1.Close(closeCtx); err != nil {
		t.Fatalf("Close(1): %v", err)
	}

	b2 := openWith(t, BackendOptions{
		DataDir: dir,
		Secrets: secrets,
		Tools:   stubs(nil),
	})

	want := map[string]struct {
		status  string
		options string
	}{
		"01ORPHANPENDING00000000001": {status: string(jobs.Cancelled), options: "{}"},
		"01ORPHANRUNNING00000000002": {status: string(jobs.Cancelled), options: "{}"},
		"01DONESECRET00000000000003": {status: string(jobs.Finished), options: "{}"},
		"01NONSECRET000000000000004": {status: string(jobs.Finished), options: `{"scale":2}`},
	}

	for id, expRow := range want {
		var status, options string
		err := b2.accounts.DB.QueryRowContext(
			t.Context(),
			"SELECT status, options FROM conversions WHERE id = ?",
			id,
		).Scan(&status, &options)
		if err != nil {
			t.Fatalf("query %s: %v", id, err)
		}

		if status != expRow.status || options != expRow.options {
			t.Errorf("%s: got (status=%q, options=%q), want (status=%q, options=%q)",
				id, status, options, expRow.status, expRow.options)
		}
	}
}

func storedOptions(t *testing.T, b *Backend) []string {
	t.Helper()

	rows, err := b.accounts.DB.QueryContext(t.Context(), "SELECT options FROM conversions")
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = rows.Close() }()

	var out []string

	for rows.Next() {
		var options string
		if err := rows.Scan(&options); err != nil {
			t.Fatal(err)
		}

		out = append(out, options)
	}

	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}

	if len(out) == 0 {
		t.Fatal("no conversion was recorded")
	}

	return out
}

func TestARunningToolCanBeCancelled(t *testing.T) {
	held := newHeldRun()
	f := newToolFixture(t, func(store *files.Store) []jobs.Tool {
		return []jobs.Tool{&stubTool{
			name: "pdf-repair", store: store, convert: joined, accepted: []string{"application/pdf"}, held: held,
		}}
	})

	doc := filepath.Join(t.TempDir(), "doc.pdf")
	if err := os.WriteFile(doc, []byte(minimalPDF), 0o600); err != nil {
		t.Fatal(err)
	}

	bench := f.open("pdf-repair")
	f.app.AddToolPaths("pdf-repair", []string{doc})
	f.tt.Frame()

	if err := f.tt.Click("Start"); err != nil {
		t.Fatalf("click Start: %v", err)
	}

	<-held.started
	f.tt.Frame()

	// The history screen lists it while it runs, and can stop it.
	f.app.OpenHistory()
	f.tt.Frame()
	if !f.tt.HasText("Repair a PDF") {
		t.Errorf("the running tool is not in the history: %q", f.tt.Texts())
	}

	f.open("pdf-repair")
	if err := f.tt.Click("Cancel"); err != nil {
		t.Fatalf("click Cancel: %v", err)
	}

	waitFor(t, f.tt, "the cancel", func() bool { return bench.status.Peek() != BatchRunning })
	close(held.finish)
	<-held.done

	if bench.status.Peek() != BatchError || bench.errText.Peek() != "Cancelled." {
		t.Errorf("status %q, error %q", bench.status.Peek(), bench.errText.Peek())
	}

	checkHygiene(t, f.tt)
}
