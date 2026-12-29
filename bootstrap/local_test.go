package bootstrap

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func lookup(env map[string]string) func(string) (string, bool) {
	return func(k string) (string, bool) {
		v, ok := env[k]

		return v, ok
	}
}

func TestOnlyAppModeLocalSelectsLocalMode(t *testing.T) {
	t.Parallel()

	for env, want := range map[string]bool{
		"local":      true,
		"":           false,
		"production": false,
		"LOCAL":      false,
	} {
		if got := IsLocal(lookup(map[string]string{"APP_MODE": env})); got != want {
			t.Errorf("APP_MODE=%q: IsLocal = %v, want %v", env, got, want)
		}
	}

	if IsLocal(lookup(nil)) {
		t.Error("an unset APP_MODE selected local mode")
	}
}

func TestLocalEnvKeepsEverythingUnderTheDataDirectory(t *testing.T) {
	t.Parallel()

	dir := filepath.Join(t.TempDir(), "data")
	env := LocalEnv(dir)

	if !strings.HasPrefix(env["DATABASE_URL"], "file:") || !strings.HasSuffix(env["DATABASE_URL"], "/transylo.db") {
		t.Errorf("DATABASE_URL = %q, want a SQLite file URL", env["DATABASE_URL"])
	}

	for _, k := range []string{"STORAGE_DIR", "UPLOAD_DIR", "WORK_DIR"} {
		if !strings.HasPrefix(env[k], dir+string(filepath.Separator)) {
			t.Errorf("%s = %q is outside %q", k, env[k], dir)
		}
	}

	if env["S3_BUCKET"] != "" {
		t.Errorf("S3_BUCKET = %q, local mode has no bucket", env["S3_BUCKET"])
	}

	if env["QUEUE_CONNECTION"] != "database" || env["QUEUE_IN_SERVE"] != "true" {
		t.Errorf("the worker must run in the serve process on the database queue: %v", env)
	}
}

func TestTheDatabaseURLEscapesWhatAFileURIReads(t *testing.T) {
	t.Parallel()

	got := LocalEnv(`/home/a b/100%/x#y?z`)["DATABASE_URL"]
	if strings.ContainsAny(strings.TrimPrefix(got, "file:"), "?#") || !strings.Contains(got, "100%25") {
		t.Errorf("DATABASE_URL = %q, want %%, # and ? escaped", got)
	}
}

// A data directory is private to its owner and is never inside the working
// directory.
func TestDataDirIsPrivateAndOutsideTheWorkingDirectory(t *testing.T) {
	config := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", config)
	t.Setenv("APPDATA", config)
	t.Setenv("HOME", config)

	dir, err := DataDir()
	if err != nil {
		t.Fatal(err)
	}

	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}

	if strings.HasPrefix(dir, wd) {
		t.Errorf("data directory %q is inside the working directory %q", dir, wd)
	}

	info, err := os.Stat(dir)
	if err != nil {
		t.Fatal(err)
	}

	if runtime.GOOS != "windows" && info.Mode().Perm() != 0o700 {
		t.Errorf("data directory mode = %v, want 0700", info.Mode().Perm())
	}
}

func TestTheLocalKeyIsGeneratedOnceAndKeptPrivate(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()

	first, err := localKey(dir)
	if err != nil {
		t.Fatal(err)
	}

	if first == "" {
		t.Fatal("empty key")
	}

	second, err := localKey(dir)
	if err != nil {
		t.Fatal(err)
	}

	if first != second {
		t.Error("the key changed between runs, which would end every session")
	}

	info, err := os.Stat(filepath.Join(dir, keyFile))
	if err != nil {
		t.Fatal(err)
	}

	if runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Errorf("key file mode = %v, want 0600", info.Mode().Perm())
	}
}

func TestANonLocalRunGetsNoLocalOption(t *testing.T) {
	t.Parallel()

	_, local, err := localOption(lookup(map[string]string{"APP_MODE": "production"}))
	if err != nil || local {
		t.Fatalf("localOption = %v, %v, want not local", local, err)
	}
}

// Sign-in with Google needs the network, so a local install that a .env turned
// password sign-in off for (as the hosted service does) would have no way in.
func TestLocalEnvTurnsPasswordSignInOn(t *testing.T) {
	t.Parallel()

	if got := LocalEnv(t.TempDir())["PASSWORD_AUTH"]; got != "on" {
		t.Errorf("PASSWORD_AUTH = %q, want on", got)
	}
}

// configBase points os.UserConfigDir at a directory of the test's own and
// returns what it answers there.
func configBase(t *testing.T) string {
	t.Helper()

	config := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", config)
	t.Setenv("APPDATA", config)
	t.Setenv("HOME", config)

	base, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}

	return base
}

func seed(t *testing.T, dir string, names ...string) {
	t.Helper()

	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}

	for _, name := range names {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("kept\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

// The product was called vukem-tools before it was Transylo. An install made
// then keeps its database, key and files.
func TestDataDirKeepsUsingAnEarlierInstall(t *testing.T) {
	cases := map[string]struct {
		current, legacy []string
		legacyDir       bool // the earlier directory exists, even when empty
		want            string
	}{
		"a fresh machine": {want: "transylo"},
		"an earlier install": {
			legacy:    []string{keyFile, "vukem-tools.db"},
			legacyDir: true,
			want:      "vukem-tools",
		},
		"an earlier install, key only": {legacy: []string{keyFile}, legacyDir: true, want: "vukem-tools"},
		"an earlier database, no key":  {legacy: []string{"vukem-tools.db"}, legacyDir: true, want: "vukem-tools"},
		"an empty earlier directory":   {legacyDir: true, want: "transylo"},
		"both have data": {
			current:   []string{keyFile},
			legacy:    []string{keyFile},
			legacyDir: true,
			want:      "transylo",
		},
		"an empty new beside real data": {
			current:   []string{},
			legacy:    []string{keyFile},
			legacyDir: true,
			want:      "vukem-tools",
		},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			base := configBase(t)

			if tc.current != nil {
				seed(t, filepath.Join(base, "transylo"), tc.current...)
			}

			if tc.legacyDir {
				seed(t, filepath.Join(base, "vukem-tools"), tc.legacy...)
			}

			dir, err := DataDir()
			if err != nil {
				t.Fatal(err)
			}

			if want := filepath.Join(base, tc.want); dir != want {
				t.Errorf("DataDir = %q, want %q", dir, want)
			}
		})
	}
}

func TestLocalEnvOpensTheDatabaseThatIsThere(t *testing.T) {
	t.Parallel()

	for name, tc := range map[string]struct {
		files []string
		want  string
	}{
		"a fresh directory":   {want: "/transylo.db"},
		"an earlier database": {files: []string{"vukem-tools.db"}, want: "/vukem-tools.db"},
		"both: the new one":   {files: []string{"transylo.db", "vukem-tools.db"}, want: "/transylo.db"},
	} {
		dir := t.TempDir()
		seed(t, dir, tc.files...)

		if got := LocalEnv(dir)["DATABASE_URL"]; !strings.HasSuffix(got, tc.want) {
			t.Errorf("%s: DATABASE_URL = %q, want it to end in %s", name, got, tc.want)
		}
	}
}
