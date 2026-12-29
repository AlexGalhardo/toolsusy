package routes

import (
	"time"

	vukem "github.com/AlexGalhardo/vukem"
	"github.com/AlexGalhardo/vukem/auth"
	"github.com/AlexGalhardo/vukem/inertia"
	"github.com/AlexGalhardo/vukem/middleware"
	"github.com/AlexGalhardo/vukem/openapi"
	"github.com/AlexGalhardo/vukem/ratelimit"
	"github.com/AlexGalhardo/vukem/router"
	"github.com/AlexGalhardo/vukem/ulid"
	"github.com/AlexGalhardo/vukem/web"

	"github.com/AlexGalhardo/toolsusy/app/accounts"
	"github.com/AlexGalhardo/toolsusy/app/catalog"
	"github.com/AlexGalhardo/toolsusy/app/controllers/apiv1"
	"github.com/AlexGalhardo/toolsusy/internal/apiclientstore"
	"github.com/AlexGalhardo/toolsusy/internal/httpx"
)

// APIClient registers the Web API Client Workbench page (/tools/api-client),
// per-user collections/requests/environments/history CRUD endpoints, and the
// SSRF-hardened server relay endpoints (gated behind APICLIENT_RELAY=on).
func APIClient(r *router.Router, app *vukem.App) error {
	acc, err := accounts.New(app)
	if err != nil {
		return err
	}

	db, err := app.DB()
	if err != nil {
		return err
	}

	limiters, err := app.RateLimiters()
	if err != nil {
		return err
	}

	store, err := apiclientstore.New(apiclientstore.Options{
		DB:    db,
		IDs:   ulid.NewGenerator(),
		Crypt: app.Crypt,
		Now:   app.Now,
	})
	if err != nil {
		return err
	}

	relayEnabled := apiv1.APIClientRelayEnabled(app.Source.Get("APICLIENT_RELAY"))
	h := apiv1.NewAPIClient(store, relayEnabled, nil)

	perIP := ratelimit.Middleware(limiters("api.ip", 120, time.Minute), ratelimit.ByIP)
	perToken := ratelimit.Middleware(limiters("api.token", 60, time.Minute), ratelimit.ByToken)
	relayLimit := ratelimit.Middleware(limiters("api.apiclient.relay", 30, time.Minute), ratelimit.ByToken)

	r.Group("/api/v1/apiclient", func(g *router.Group) {
		g.Use(middleware.JSONOnly(), httpx.AcceptAPIKeyHeader, perIP, auth.Required(acc.Web, acc.API), perToken)

		// SSRF-hardened server relay (requires apiclient:send ability + APICLIENT_RELAY=on).
		g.Post("/send", h.Send).
			Name("apiclient.send").
			Use(relayLimit).
			Doc(openapi.Skip{})
		g.Post("/graphql/introspect", h.GraphQLIntrospect).
			Name("apiclient.graphql.introspect").
			Use(relayLimit).
			Doc(openapi.Skip{})

		// Collections CRUD.
		g.Get("/collections", h.ListCollections).Name("apiclient.collections.index").Doc(openapi.Skip{})
		g.Post("/collections", h.CreateCollection).Name("apiclient.collections.store").Doc(openapi.Skip{})
		g.Put("/collections/{id}", h.UpdateCollection).Name("apiclient.collections.update").Doc(openapi.Skip{})
		g.Delete("/collections/{id}", h.DeleteCollection).Name("apiclient.collections.destroy").Doc(openapi.Skip{})

		// Saved requests CRUD.
		g.Get("/requests", h.ListRequests).Name("apiclient.requests.index").Doc(openapi.Skip{})
		g.Post("/requests", h.SaveRequest).Name("apiclient.requests.store").Doc(openapi.Skip{})
		g.Delete("/requests/{id}", h.DeleteRequest).Name("apiclient.requests.destroy").Doc(openapi.Skip{})

		// Environments CRUD (secret values sealed at rest and masked on read).
		g.Get("/environments", h.ListEnvironments).Name("apiclient.environments.index").Doc(openapi.Skip{})
		g.Post("/environments", h.SaveEnvironment).Name("apiclient.environments.store").Doc(openapi.Skip{})
		g.Put("/environments/{id}/active", h.SetActiveEnvironment).
			Name("apiclient.environments.active").
			Doc(openapi.Skip{})
		g.Delete("/environments/{id}", h.DeleteEnvironment).
			Name("apiclient.environments.destroy").
			Doc(openapi.Skip{})

		// Scrubbed execution history.
		g.Get("/history", h.ListHistory).Name("apiclient.history.index").Doc(openapi.Skip{})
		g.Post("/history", h.RecordHistory).Name("apiclient.history.store").Doc(openapi.Skip{})
		g.Delete("/history", h.ClearHistory).Name("apiclient.history.destroy").Doc(openapi.Skip{})
	}).Name("api.v1.")

	// Dedicated Inertia page for the 3-pane API Client Workbench.
	r.Get("/tools/api-client", func(c *web.Ctx) error {
		entry, _ := catalog.Find("api-client")

		return inertia.Render(c, "Tools/ApiClient", inertia.Props{
			"tool":         entry,
			"relayEnabled": relayEnabled,
		})
	}).Name("page.api-client").Use(auth.Required(acc.Web)).Doc(openapi.Skip{})

	return nil
}
