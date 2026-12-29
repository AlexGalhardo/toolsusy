package services_test

import (
	"testing"

	vukem "github.com/AlexGalhardo/vukem"
	"github.com/AlexGalhardo/vukem/config"

	"github.com/AlexGalhardo/toolsusy/app/services"
)

// WorkRoot follows WORK_DIR -> ENGINE_WORKDIR -> storage/work so containers
// setting ENGINE_WORKDIR=/app/work use the mounted volume while explicit
// WORK_DIR overrides still win.
func TestWorkRootPrecedence(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		env  map[string]string
		want string
	}{
		{
			name: "default when unset",
			env:  map[string]string{},
			want: "storage/work",
		},
		{
			name: "ENGINE_WORKDIR overrides default",
			env: map[string]string{
				"ENGINE_WORKDIR": "/app/work",
			},
			want: "/app/work",
		},
		{
			name: "WORK_DIR overrides default",
			env: map[string]string{
				"WORK_DIR": "/custom/work",
			},
			want: "/custom/work",
		},
		{
			name: "WORK_DIR wins over ENGINE_WORKDIR",
			env: map[string]string{
				"WORK_DIR":       "/custom/work",
				"ENGINE_WORKDIR": "/app/work",
			},
			want: "/custom/work",
		},
		{
			name: "blank WORK_DIR falls back to ENGINE_WORKDIR",
			env: map[string]string{
				"WORK_DIR":       "   ",
				"ENGINE_WORKDIR": "/app/work",
			},
			want: "/app/work",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			app := &vukem.App{Source: config.MapSource(tc.env)}
			if got := services.WorkRoot(app); got != tc.want {
				t.Fatalf("WorkRoot() = %q, want %q", got, tc.want)
			}
		})
	}
}
