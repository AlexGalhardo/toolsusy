package tests

import (
	"os"
	"testing"

	"github.com/AlexGalhardo/vukem/vukemtest"

	"github.com/AlexGalhardo/toolsusy/bootstrap"
)

var suiteSchemaCache *vukemtest.SchemaCache

func TestMain(m *testing.M) {
	suiteSchemaCache = vukemtest.NewSchemaCache(bootstrap.New)
	code := m.Run()
	_ = suiteSchemaCache.Close()
	os.Exit(code)
}

// newTestApp boots an isolated Toolsusy test instance backed by the suite's
// pre-migrated SQLite SchemaCache so tests clone the schema once per package
// instead of re-running every migration from scratch.
func newTestApp(t *testing.T) *vukemtest.App {
	t.Helper()

	return vukemtest.New(t, bootstrap.New, vukemtest.Options{SchemaCache: suiteSchemaCache})
}
