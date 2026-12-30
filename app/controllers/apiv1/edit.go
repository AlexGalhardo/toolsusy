package apiv1

import (
	"github.com/AlexGalhardo/vukem/web"

	"github.com/AlexGalhardo/toolsusy/internal/engine"
	"github.com/AlexGalhardo/toolsusy/internal/jobs"
)

// EngineView is one external program and whether this server actually has it.
type EngineView struct {
	Name    string `json:"name"    doc:"The engine, as the configuration names it."`
	Present bool   `json:"present" doc:"Whether it was resolved at startup."`
	// Version is what the program reported when it was resolved, empty when
	// it is absent. It is the figure to check a deploy against what the
	// Dockerfile pinned.
	Version string `json:"version" doc:"The version it reported, empty when absent."`
}

// CapabilitiesView is the answer to GET /api/v1/capabilities.
type CapabilitiesView struct {
	// Engines is every external program this service can use, present or
	// not. It is the honest answer to "why can I not see that tool": an
	// engine the image does not carry hides its tools.
	Engines []EngineView `json:"engines" doc:"Every external program, and whether this server has it."`
	// Tools names the conversions that are actually registered, which is
	// the same list GET /api/v1/tools returns, repeated here so one request
	// answers the whole question.
	Tools []string `json:"tools" doc:"Every tool that can be submitted."`
}

// Capabilities reports which engines are present and which tools are live.
type Capabilities struct {
	engines *engine.Registry
	pipe    *jobs.Pipeline
}

// NewCapabilities returns the capabilities handler.
func NewCapabilities(engines *engine.Registry, pipe *jobs.Pipeline) *Capabilities {
	return &Capabilities{engines: engines, pipe: pipe}
}

// declaredEngines is the order the endpoint lists engines in. It is written
// out rather than read from the registry so an engine that is missing is
// still *listed* as missing: the registry only knows what it found.
var declaredEngines = []string{
	"vips",
	"vipsheader",
	"gs",
	"pdftoppm",
	"pdftotext",
	"qpdf",
	"soffice",
	"ocrmypdf",
	"tesseract",
	"vtracer",
}

// Show answers GET /api/v1/capabilities.
func (h *Capabilities) Show(_ *web.Ctx, _ struct{}) (CapabilitiesView, error) {
	out := CapabilitiesView{
		Engines: make([]EngineView, 0, len(declaredEngines)),
		Tools:   h.pipe.Tools(),
	}

	for _, name := range declaredEngines {
		out.Engines = append(out.Engines, EngineView{
			Name:    name,
			Present: h.engines != nil && h.engines.Has(name),
			Version: h.version(name),
		})
	}

	return out, nil
}

// version is what an engine reported, or "" when it is absent.
func (h *Capabilities) version(name string) string {
	if h.engines == nil || !h.engines.Has(name) {
		return ""
	}

	return h.engines.Version(name)
}
