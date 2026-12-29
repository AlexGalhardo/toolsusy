package controllers

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/AlexGalhardo/vukem/web"

	"github.com/AlexGalhardo/transylo/internal/devtools/lookup"
)

// Lookup proxies the two public Brazilian registries the developer tools use.
//
// It is a proxy rather than a browser call so the page works under the site's
// CSP (connect-src is 'self') and a provider's outage is one error message here
// rather than a CORS failure there. The request itself is
// internal/devtools/lookup, which the desktop app uses too.
type Lookup struct {
	client *lookup.Client
}

// NewLookup returns the handlers using client. A nil client gets one with a
// timeout.
func NewLookup(client *http.Client) *Lookup {
	return &Lookup{client: lookup.New(client)}
}

// CEP answers GET /lookup/cep/{cep} with ViaCEP's record.
func (l *Lookup) CEP(c *web.Ctx) error {
	return relay(c, l.client.CEP, c.Param("cep"), relayMessages{
		invalid: "A CEP is eight digits.", notFound: "No address has that CEP.", provider: "ViaCEP",
	})
}

// CNPJ answers GET /lookup/cnpj/{cnpj} with BrasilAPI's record.
func (l *Lookup) CNPJ(c *web.Ctx) error {
	return relay(c, l.client.CNPJ, c.Param("cnpj"), relayMessages{
		invalid: "A CNPJ is fourteen characters.", notFound: "No company has that CNPJ.", provider: "BrasilAPI",
	})
}

type relayMessages struct{ invalid, notFound, provider string }

// relay answers with a provider's record, and turns a failure into the message
// the page shows. A provider's own error text is not forwarded.
func relay(
	c *web.Ctx,
	find func(context.Context, string) (json.RawMessage, error),
	value string,
	say relayMessages,
) error {
	fail := func(status int, message string) error {
		return c.JSON(status, map[string]string{"error": message})
	}

	body, err := find(c.Request().Context(), value)

	switch {
	case err == nil:
		c.SetHeader("Cache-Control", "private, max-age=3600")

		return c.JSON(http.StatusOK, body)
	case errors.Is(err, lookup.ErrInvalid):
		return fail(http.StatusUnprocessableEntity, say.invalid)
	case errors.Is(err, lookup.ErrNotFound):
		return fail(http.StatusNotFound, say.notFound)
	case errors.Is(err, lookup.ErrFailed):
		return fail(http.StatusBadGateway, "The lookup service failed. Try again.")
	default:
		return fail(http.StatusBadGateway, say.provider+" did not answer. Try again in a moment.")
	}
}
