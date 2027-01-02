package routes

import (
	"time"

	vukem "github.com/AlexGalhardo/vukem"
	"github.com/AlexGalhardo/vukem/auth"
	"github.com/AlexGalhardo/vukem/middleware"
	"github.com/AlexGalhardo/vukem/openapi"
	"github.com/AlexGalhardo/vukem/ratelimit"
	"github.com/AlexGalhardo/vukem/router"
	"github.com/AlexGalhardo/vukem/ulid"

	"github.com/AlexGalhardo/toolsusy/app/accounts"
	"github.com/AlexGalhardo/toolsusy/app/controllers/apiv1"
	"github.com/AlexGalhardo/toolsusy/app/services"
	"github.com/AlexGalhardo/toolsusy/internal/httpx"
	"github.com/AlexGalhardo/toolsusy/internal/notes"
	"github.com/AlexGalhardo/toolsusy/internal/todos"
)

// Suite registers the Phase 2 API endpoints for QR Code, Markdown Notes,
// Connected Wi-Fi Password Viewer (local-only), Categorized TodoList, Network
// Diagnostics, System Information (local-only), and Go RE2 Regex Playground.
func Suite(r *router.Router, app *vukem.App) error {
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

	ids := ulid.NewGenerator()
	notesStore, err := notes.New(notes.Options{DB: db, IDs: ids, Now: app.Now})
	if err != nil {
		return err
	}
	todosStore, err := todos.New(todos.Options{DB: db, IDs: ids, Now: app.Now})
	if err != nil {
		return err
	}

	h := apiv1.NewSuite(notesStore, todosStore, services.IsLocal(app))

	perIP := ratelimit.Middleware(limiters("api.suite.ip", 120, time.Minute), ratelimit.ByIP)
	netLimit := ratelimit.Middleware(limiters("api.suite.net", 20, time.Minute), ratelimit.ByIP)

	r.Group("/api/v1/suite", func(g *router.Group) {
		g.Use(middleware.JSONOnly(), httpx.AcceptAPIKeyHeader, perIP, auth.Required(acc.Web, acc.API))

		// QR Code
		g.Post("/qr", h.GenerateQR).Name("suite.qr").Doc(openapi.Skip{})

		// Markdown Notes
		g.Get("/notes", h.ListNotes).Name("suite.notes.index").Doc(openapi.Skip{})
		g.Post("/notes/folders", h.CreateNoteFolder).Name("suite.notes.folders.store").Doc(openapi.Skip{})
		g.Delete("/notes/folders/{id}", h.DeleteNoteFolder).Name("suite.notes.folders.destroy").Doc(openapi.Skip{})
		g.Post("/notes", h.SaveNote).Name("suite.notes.store").Doc(openapi.Skip{})
		g.Delete("/notes/{id}", h.DeleteNote).Name("suite.notes.destroy").Doc(openapi.Skip{})
		g.Post("/notes/render", h.RenderMarkdown).Name("suite.notes.render").Doc(openapi.Skip{})

		// Categorized TodoList
		g.Get("/todos", h.ListTodos).Name("suite.todos.index").Doc(openapi.Skip{})
		g.Post("/todos/categories", h.SaveTodoCategory).Name("suite.todos.categories.store").Doc(openapi.Skip{})
		g.Delete("/todos/categories/{id}", h.DeleteTodoCategory).
			Name("suite.todos.categories.destroy").
			Doc(openapi.Skip{})
		g.Post("/todos/items", h.SaveTodoItem).Name("suite.todos.items.store").Doc(openapi.Skip{})
		g.Delete("/todos/items/{id}", h.DeleteTodoItem).Name("suite.todos.items.destroy").Doc(openapi.Skip{})

		// Wi-Fi Password Viewer (local-only)
		g.Get("/wifi", h.InspectWiFi).Name("suite.wifi.index").Doc(openapi.Skip{})
		g.Post("/wifi/reveal", h.RevealWiFiProfile).Name("suite.wifi.reveal").Doc(openapi.Skip{})

		// Network & Diagnostics
		g.Post("/network/dns", h.NetworkDNS).Name("suite.network.dns").Use(netLimit).Doc(openapi.Skip{})
		g.Post("/network/ping", h.NetworkPing).Name("suite.network.ping").Use(netLimit).Doc(openapi.Skip{})
		g.Post("/network/traceroute", h.NetworkTraceroute).
			Name("suite.network.traceroute").
			Use(netLimit).
			Doc(openapi.Skip{})
		g.Post("/network/ports", h.NetworkPorts).Name("suite.network.ports").Use(netLimit).Doc(openapi.Skip{})
		g.Get("/network/local-ports", h.NetworkLocalPorts).Name("suite.network.local_ports").Doc(openapi.Skip{})

		// System Information (local-only)
		g.Get("/sysinfo", h.SystemInfo).Name("suite.sysinfo").Doc(openapi.Skip{})

		// Regex Playground (Go RE2)
		g.Post("/regex", h.EvalRegex).Name("suite.regex").Doc(openapi.Skip{})
	}).Name("api.v1.")

	return nil
}
