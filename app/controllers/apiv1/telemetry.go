package apiv1

import (
	"errors"
	"maps"
	"net/http"
	"strings"
	"time"

	"github.com/AlexGalhardo/vukem/crypt"
	"github.com/AlexGalhardo/vukem/errs"
	"github.com/AlexGalhardo/vukem/web"

	"github.com/AlexGalhardo/toolsusy/internal/errorreport"
)

const telemetryTokenAD = "errorreport:github_token"

type cryptSealer struct {
	enc *crypt.Encrypter
}

// NewCryptSealer wraps a vukem crypt.Encrypter as an errorreport.Sealer so the
// optional GitHub PAT is encrypted at rest on disk.
func NewCryptSealer(enc *crypt.Encrypter) errorreport.Sealer {
	if enc == nil {
		return nil
	}

	return &cryptSealer{enc: enc}
}

func (s *cryptSealer) Seal(plaintext []byte) ([]byte, error) {
	return []byte(s.enc.Seal(plaintext, []byte(telemetryTokenAD))), nil
}

func (s *cryptSealer) Unseal(ciphertext []byte) ([]byte, error) {
	return s.enc.Open(string(ciphertext), []byte(telemetryTokenAD))
}

// Telemetry serves the privacy-safe error-reporting endpoints backed by
// internal/errorreport.
type Telemetry struct {
	reporter *errorreport.Reporter
}

// NewTelemetry constructs a Telemetry controller backed by reporter.
func NewTelemetry(reporter *errorreport.Reporter) *Telemetry {
	return &Telemetry{reporter: reporter}
}

// TelemetryReportView is one sanitized recent error report returned to the UI.
type TelemetryReportView struct {
	ID          string            `json:"id"`
	Fingerprint string            `json:"fingerprint"`
	Area        string            `json:"area"`
	Target      string            `json:"target,omitempty"`
	Title       string            `json:"title"`
	Message     string            `json:"message"`
	AppVersion  string            `json:"app_version,omitempty"`
	OS          string            `json:"os"`
	Arch        string            `json:"arch"`
	Context     map[string]string `json:"context,omitempty"`
	OccurredAt  time.Time         `json:"occurred_at"`
	IssueURL    string            `json:"issue_url,omitempty"`
	IssueNumber int               `json:"issue_number,omitempty"`
	SubmittedAt *time.Time        `json:"submitted_at,omitempty"`
	Markdown    string            `json:"markdown"`
}

func viewTelemetryReport(r errorreport.Report) TelemetryReportView {
	return TelemetryReportView{
		ID:          r.ID,
		Fingerprint: r.Fingerprint,
		Area:        r.Area,
		Target:      r.Target,
		Title:       r.Title,
		Message:     r.Message,
		AppVersion:  r.AppVersion,
		OS:          r.OS,
		Arch:        r.Arch,
		Context:     r.Context,
		OccurredAt:  r.OccurredAt,
		IssueURL:    r.IssueURL,
		IssueNumber: r.IssueNumber,
		SubmittedAt: r.SubmittedAt,
		Markdown:    errorreport.FormatMarkdown(r),
	}
}

// Show returns telemetry status and recent sanitized error reports without ever
// returning a stored GitHub token: GET /api/v1/telemetry.
func (h *Telemetry) Show(c *web.Ctx) error {
	if h.reporter == nil {
		return c.JSON(http.StatusOK, map[string]any{
			"enabled":   false,
			"has_token": false,
			"recent":    []TelemetryReportView{},
		})
	}

	recent := h.reporter.Recent(10)
	out := make([]TelemetryReportView, 0, len(recent))

	for i := range recent {
		out = append(out, viewTelemetryReport(recent[i]))
	}

	return c.JSON(http.StatusOK, map[string]any{
		"enabled":   h.reporter.Enabled(),
		"has_token": h.reporter.HasToken(),
		"recent":    out,
	})
}

type telemetryEnabledInput struct {
	Enabled bool `json:"enabled"`
}

// SetEnabled toggles error-report capturing: PUT /api/v1/telemetry/enabled.
func (h *Telemetry) SetEnabled(c *web.Ctx) error {
	if h.reporter == nil {
		return errs.NewKey(http.StatusServiceUnavailable, "telemetry.unavailable",
			"Error reporting is not initialized.", nil)
	}

	var in telemetryEnabledInput
	if err := decodeJSONBody(c, &in); err != nil {
		return err
	}

	if err := h.reporter.SetEnabled(in.Enabled); err != nil {
		return err
	}

	return c.JSON(http.StatusOK, map[string]any{
		"enabled":   h.reporter.Enabled(),
		"has_token": h.reporter.HasToken(),
	})
}

type telemetryTokenInput struct {
	Token string `json:"token"`
}

// SaveToken validates and stores an optional fine-grained GitHub PAT:
// PUT /api/v1/telemetry/token.
func (h *Telemetry) SaveToken(c *web.Ctx) error {
	if h.reporter == nil {
		return errs.NewKey(http.StatusServiceUnavailable, "telemetry.unavailable",
			"Error reporting is not initialized.", nil)
	}

	var in telemetryTokenInput
	if err := decodeJSONBody(c, &in); err != nil {
		return err
	}

	if err := h.reporter.SaveToken(in.Token); err != nil {
		if errors.Is(err, errorreport.ErrEmptyToken) || errors.Is(err, errorreport.ErrInvalidToken) {
			return errs.NewKey(http.StatusUnprocessableEntity, "telemetry.invalid_token",
				"Please provide a valid GitHub token without line breaks.", nil)
		}

		return err
	}

	return c.JSON(http.StatusOK, map[string]any{
		"has_token": h.reporter.HasToken(),
	})
}

// DeleteToken deletes any stored GitHub PAT: DELETE /api/v1/telemetry/token.
func (h *Telemetry) DeleteToken(c *web.Ctx) error {
	if h.reporter == nil {
		return errs.NewKey(http.StatusServiceUnavailable, "telemetry.unavailable",
			"Error reporting is not initialized.", nil)
	}

	if err := h.reporter.DeleteToken(); err != nil {
		return err
	}

	return c.JSON(http.StatusOK, map[string]any{
		"has_token": false,
	})
}

// TestToken verifies that the stored GitHub PAT has repository access without
// opening an issue: POST /api/v1/telemetry/token/test.
func (h *Telemetry) TestToken(c *web.Ctx) error {
	if h.reporter == nil {
		return errs.NewKey(http.StatusServiceUnavailable, "telemetry.unavailable",
			"Error reporting is not initialized.", nil)
	}

	if err := h.reporter.TestToken(c.Context()); err != nil {
		if errors.Is(err, errorreport.ErrNoToken) {
			return errs.NewKey(http.StatusUnprocessableEntity, "telemetry.no_token",
				"No GitHub token is saved yet.", nil)
		}

		return errs.NewKey(http.StatusUnprocessableEntity, "telemetry.token_test_failed",
			errorreport.Sanitize(err.Error()), nil)
	}

	return c.JSON(http.StatusOK, map[string]any{"ok": true})
}

type browserErrorInput struct {
	Area    string            `json:"area"`
	Target  string            `json:"target"`
	Title   string            `json:"title"`
	Message string            `json:"message"`
	Stack   string            `json:"stack"`
	URL     string            `json:"url"`
	Context map[string]string `json:"context"`
}

// BrowserError sanitizes and records an uncaught browser error:
// POST /api/v1/telemetry/browser-error.
func (h *Telemetry) BrowserError(c *web.Ctx) error {
	if h.reporter == nil {
		return c.JSON(http.StatusOK, map[string]any{"recorded": false})
	}

	var in browserErrorInput
	if err := decodeJSONBody(c, &in); err != nil {
		return err
	}

	if strings.TrimSpace(in.Message) == "" {
		return errs.NewKey(http.StatusUnprocessableEntity, "telemetry.message_required",
			"Error message is required.", nil)
	}

	area := strings.TrimSpace(in.Area)
	if area == "" {
		area = "web"
	}

	ctxMap := make(map[string]string, len(in.Context)+1)
	maps.Copy(ctxMap, in.Context)

	if strings.TrimSpace(in.URL) != "" {
		ctxMap["page"] = in.URL
	}

	rep, recorded := h.reporter.Record(c.Context(), errorreport.Event{
		Area:    area,
		Target:  strings.TrimSpace(in.Target),
		Title:   strings.TrimSpace(in.Title),
		Message: in.Message,
		Stack:   in.Stack,
		Context: ctxMap,
	})
	if !recorded || rep == nil {
		return c.JSON(http.StatusOK, map[string]any{"recorded": false})
	}

	return c.JSON(http.StatusCreated, map[string]any{
		"recorded": true,
		"report":   viewTelemetryReport(*rep),
	})
}

// SubmitReport submits a stored sanitized report to GitHub using the saved PAT:
// POST /api/v1/telemetry/reports/{id}/submit.
func (h *Telemetry) SubmitReport(c *web.Ctx) error {
	if h.reporter == nil {
		return errs.NewKey(http.StatusServiceUnavailable, "telemetry.unavailable",
			"Error reporting is not initialized.", nil)
	}

	res, err := h.reporter.Submit(c.Context(), c.Param("id"))
	if err != nil {
		switch {
		case errors.Is(err, errorreport.ErrReportNotFound):
			return errs.New(http.StatusNotFound, "Error report not found.")
		case errors.Is(err, errorreport.ErrNoToken):
			return errs.NewKey(http.StatusUnprocessableEntity, "telemetry.no_token",
				"Save a GitHub token first, or use Report on GitHub to open a pre-filled issue.", nil)
		default:
			return errs.NewKey(http.StatusBadGateway, "telemetry.submit_failed",
				errorreport.Sanitize(err.Error()), nil)
		}
	}

	return c.JSON(http.StatusOK, res)
}
