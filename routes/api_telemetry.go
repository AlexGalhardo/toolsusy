package routes

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"time"

	vukem "github.com/AlexGalhardo/vukem"
	"github.com/AlexGalhardo/vukem/auth"
	"github.com/AlexGalhardo/vukem/middleware"
	"github.com/AlexGalhardo/vukem/openapi"
	"github.com/AlexGalhardo/vukem/ratelimit"
	"github.com/AlexGalhardo/vukem/router"

	"github.com/AlexGalhardo/toolsusy/app/accounts"
	"github.com/AlexGalhardo/toolsusy/app/controllers/apiv1"
	"github.com/AlexGalhardo/toolsusy/internal/errorreport"
	"github.com/AlexGalhardo/toolsusy/internal/httpx"
)

// TelemetryAPI registers the authenticated error-reporting endpoints backed by
// internal/errorreport.
func TelemetryAPI(r *router.Router, app *vukem.App) error {
	acc, err := accounts.New(app)
	if err != nil {
		return err
	}

	limiters, err := app.RateLimiters()
	if err != nil {
		return err
	}

	reporter := errorreport.Default()
	if reporter == nil {
		dir, err := telemetryDataDir(app)
		if err != nil {
			return err
		}

		reporter, err = errorreport.New(errorreport.Config{
			DataDir:       dir,
			AppVersion:    app.Source.Get("APP_VERSION"),
			GitHubBaseURL: app.Source.Get("TELEMETRY_GITHUB_BASE_URL"),
			Sealer:        apiv1.NewCryptSealer(app.Crypt),
			Now:           app.Now,
		})
		if err != nil {
			return err
		}
	}

	h := apiv1.NewTelemetry(reporter)

	perIP := ratelimit.Middleware(limiters("api.ip", 120, time.Minute), ratelimit.ByIP)
	perToken := ratelimit.Middleware(limiters("api.token", 60, time.Minute), ratelimit.ByToken)
	browserErrLimit := ratelimit.Middleware(limiters("api.telemetry.browser", 20, time.Minute), ratelimit.ByToken)

	r.Group("/api/v1/telemetry", func(g *router.Group) {
		g.Use(middleware.JSONOnly(), httpx.AcceptAPIKeyHeader, perIP, auth.Required(acc.Web, acc.API), perToken)

		g.Get("", h.Show).Name("telemetry.show").Doc(openapi.Skip{})
		g.Put("/enabled", h.SetEnabled).Name("telemetry.enabled").Doc(openapi.Skip{})
		g.Put("/token", h.SaveToken).Name("telemetry.token.save").Doc(openapi.Skip{})
		g.Delete("/token", h.DeleteToken).Name("telemetry.token.delete").Doc(openapi.Skip{})
		g.Post("/token/test", h.TestToken).Name("telemetry.token.test").Doc(openapi.Skip{})
		g.Post("/browser-error", h.BrowserError).
			Name("telemetry.browser_error").
			Use(browserErrLimit).
			Doc(openapi.Skip{})
		g.Post("/reports/{id}/submit", h.SubmitReport).Name("telemetry.reports.submit").Doc(openapi.Skip{})
	}).Name("api.v1.")

	return nil
}

func telemetryDataDir(app *vukem.App) (string, error) {
	if dir := strings.TrimSpace(app.Source.Get("DATA_DIR")); dir != "" {
		return dir, nil
	}

	if dir := strings.TrimSpace(app.Source.Get("STORAGE_DIR")); dir != "" {
		return filepath.Join(dir, "telemetry"), nil
	}

	tmp, err := os.MkdirTemp("", "toolsusy-telemetry-*")
	if err != nil {
		return "", err
	}

	app.OnShutdown(func(context.Context) error {
		return os.RemoveAll(tmp)
	})

	return tmp, nil
}
