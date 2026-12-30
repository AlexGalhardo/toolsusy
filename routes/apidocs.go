package routes

import (
	"maps"
	"net/http"
	"strings"

	"github.com/AlexGalhardo/vukem"
	"github.com/AlexGalhardo/vukem/apidocs"
	"github.com/AlexGalhardo/vukem/openapi"
	"github.com/AlexGalhardo/vukem/router"
	"github.com/AlexGalhardo/vukem/web"

	"github.com/AlexGalhardo/toolsusy/app/abilities"
	"github.com/AlexGalhardo/toolsusy/app/tools"
	"github.com/AlexGalhardo/toolsusy/internal/detect"
	"github.com/AlexGalhardo/toolsusy/internal/httpx"
	"github.com/AlexGalhardo/toolsusy/internal/jobs"
)

// The security scheme names used by the OpenAPI document. Both authenticate
// the same opaque key; a client sends one or the other.
const (
	// SchemeBearer is "Authorization: Bearer <key>". It is the name vukem
	// predefines, so api.Op.Security may use it.
	SchemeBearer = "bearer"
	// SchemeAPIKey is the X-API-Key header (internal/httpx).
	SchemeAPIKey = "apiKey"
)

// The OpenAPI tags, so the reference groups the operations.
const (
	tagTokens    = "API keys"
	tagAbilities = "Abilities"
	tagAccount   = "Account"
)

// APIPrefix is the path the document covers: /openapi.json describes the
// JSON API, not the Inertia pages.
const APIPrefix = "/api/v1"

// OpenAPIPath and DocsPath are where the document and the reference live.
const (
	OpenAPIPath = "/openapi.json"
	DocsPath    = "/docs"
)

const apiDescription = "The JSON API of Toolsusy.\n\n" +
	"Authenticate every call with an API key, either as `Authorization: Bearer <key>` or as the " +
	"`" + httpx.APIKeyHeader + "` header. Issue a key with `POST /api/v1/tokens`; it carries only the " +
	"abilities you asked for, and the secret is shown once.\n\n" +
	"Errors are RFC 9457 problem documents (`application/problem+json`). A `422` adds an `errors` " +
	"object mapping each rejected field to its messages.\n\n" +
	"Rate limits: 120 requests per minute per IP, 60 per minute per key, and 5 key issues per " +
	"minute per IP. Over the limit is a `429` with `Retry-After`.\n\n" +
	"See /docs for the reference and https://alexgalhardo.github.io/toolsusy/docs/api/overview/ for the overview."

// APIDocs serves the OpenAPI document and the Scalar API reference.
//
// Both are public: they describe a public API and contain no secret. The
// document is built per request, from the live route table, so a route added
// without a description cannot go unnoticed (tests/openapi_test.go diffs the
// two).
func APIDocs(r *router.Router, app *vukem.App) error {
	r.Get(OpenAPIPath, func(c *web.Ctx) error {
		doc, err := OpenAPIDocument(app)
		if err != nil {
			return err
		}

		return c.JSON(http.StatusOK, doc)
	}).Name("openapi").Doc(openapi.Skip{})

	// InProduction: the reference is the documentation of a public API, and
	// the Scalar bundle is embedded, so serving it costs no network call.
	apidocs.Serve(app, r, DocsPath, apidocs.Config{
		Title:   app.Config.Name + " API",
		SpecURL: OpenAPIPath,
		// No Theme: Scalar's default theme follows the system colour scheme,
		// and vukem/apidocs ships its AA contrast fix for that theme only.
		Authentication: map[string]any{"preferredSecurityScheme": SchemeBearer},
		InProduction:   true,
	})

	return nil
}

// OpenAPIInfo is the base metadata passed to vukem.WithOpenAPI at boot.
func OpenAPIInfo() openapi.Info {
	return openapi.Info{
		Description: apiDescription,
		PathPrefix:  APIPrefix,
	}
}

// EnrichOpenAPI is the vukem.WithOpenAPIHook post-processor shared across
// /openapi.json, export and codegen:client.
func EnrichOpenAPI(doc *openapi.Document) {
	if doc.Info.Title != "" && !strings.HasSuffix(doc.Info.Title, " API") {
		doc.Info.Title += " API"
	}

	describeSecurity(doc)
	describeExamples(doc)
}

// OpenAPIDocument builds the OpenAPI 3.1 document for the JSON API through
// app.OpenAPI, which applies OpenAPIInfo and EnrichOpenAPI.
func OpenAPIDocument(app *vukem.App) (*openapi.Document, error) {
	return app.OpenAPI()
}

// describeSecurity documents the X-API-Key alternative.
//
// Every Op names only "bearer", and the second scheme is attached to the
// finished document here. That is **not** a framework limitation, and the
// comment that used to say so was wrong: vukem.WithOpenAPI takes an
// openapi.Info whose SecuritySchemes App.OpenAPI() then carries, so an Op
// could name "apiKey" directly. This app has simply never passed that option.
//
// Adopting it means declaring both schemes at boot and widening every Op's
// Security list, which is a change to a security-relevant surface for a
// cosmetic gain; it is recorded as follow-up work in docs/vukem-audit.md
// rather than done in passing.
func describeSecurity(doc *openapi.Document) {
	if doc.Components.SecuritySchemes == nil {
		return // nothing secured: no scheme to extend
	}

	doc.Components.SecuritySchemes[SchemeBearer] = openapi.Schema{
		"type":         "http",
		"scheme":       "bearer",
		"bearerFormat": "opaque",
		"description":  "An API key from POST /api/v1/tokens, sent as `Authorization: Bearer <key>`.",
	}
	doc.Components.SecuritySchemes[SchemeAPIKey] = openapi.Schema{
		"type": "apiKey",
		"in":   "header",
		"name": httpx.APIKeyHeader,
		"description": "The same API key in the `" + httpx.APIKeyHeader +
			"` header. `Authorization` wins when both are sent.",
	}

	for _, methods := range doc.Paths {
		for _, op := range methods {
			if len(op.Security) == 0 {
				continue // a public operation stays public
			}

			// A second entry in the list is an alternative, not an extra
			// requirement: either header authenticates the call.
			op.Security = append(op.Security, map[string][]string{SchemeAPIKey: {}})
		}
	}
}

// describeExamples attaches one example to every request body and response.
//
// The examples go into the schema's own JSON Schema `examples` keyword, which
// is what tests/openapi_test.go asserts on. That is a choice this app made
// early and has not revisited, **not** a framework limitation: openapi.MediaType
// carries Example and Examples (proper OpenAPI Example Objects), and an
// `example:"..."` struct tag feeds a field's example. The comment that used to
// claim otherwise was wrong on both counts.
//
// Moving to MediaType.Example means changing hasExample in
// tests/openapi_test.go and every example site at the same time, which is a
// repo-wide sweep; docs/vukem-audit.md records it as follow-up work.
func describeExamples(doc *openapi.Document) {
	for name, ex := range componentExamples() {
		if sc, ok := doc.Components.Schemas[name]; ok {
			sc["examples"] = []any{ex}
		}
	}

	// Both shared error responses reference the one Problem schema, so each
	// gets its example through an allOf wrapper rather than on the component.
	exampleResponse(doc, "Problem", problemExample())
	exampleResponse(doc, "ValidationError", validationProblemExample())

	// Parameters describe and illustrate themselves from their input type's
	// `doc` and `example` tags, which the generator honours for a path
	// parameter as well as a query one. Only request bodies need help here.
	for _, methods := range doc.Paths {
		for _, op := range methods {
			ex, ok := requestExamples()[op.OperationID]
			if !ok || op.RequestBody == nil {
				continue
			}

			for _, mt := range op.RequestBody.Content {
				mt.Schema["examples"] = []any{ex}
			}
		}
	}

	// Each domain keeps its own examples in its own route file, so adding a
	// tool is one line here instead of a conflict in the map above.
	applyDomainExamples(doc, DomainExamples{
		Components: map[string]any{
			"SpriteCapabilities": spriteCapabilitiesExample(),
			"CapabilitiesView":   capabilitiesExample(),
			"EngineView":         engineExample(),
		},
	})
}

// DomainExamples is one domain's contribution to the document: examples for
// its component schemas and for its request bodies.
type DomainExamples struct {
	Components map[string]any
	Requests   map[string]any
}

// applyDomainExamples attaches one domain's examples to the document.
func applyDomainExamples(doc *openapi.Document, ex DomainExamples) {
	for name, example := range ex.Components {
		if schema, ok := doc.Components.Schemas[name]; ok {
			schema["examples"] = []any{example}
		}
	}

	for _, methods := range doc.Paths {
		for _, op := range methods {
			example, ok := ex.Requests[op.OperationID]
			if !ok || op.RequestBody == nil {
				continue
			}

			for _, mt := range op.RequestBody.Content {
				mt.Schema["examples"] = []any{example}
			}
		}
	}
}

func capabilitiesExample() map[string]any {
	return map[string]any{
		"engines": []any{
			engineExample(),
			map[string]any{"name": "gs", "present": true, "version": "10.05.1"},
		},
		"tools": []any{"pixels-to-svg", "image-convert", "pdf-merge"},
	}
}

func engineExample() map[string]any {
	return map[string]any{"name": "vips", "present": true, "version": "8.16.1"}
}

// exampleResponse gives one shared response its own example without touching
// the schema the other one references.
func exampleResponse(doc *openapi.Document, name string, ex any) {
	resp, ok := doc.Components.Responses[name]
	if !ok {
		return
	}

	for ct, mt := range resp.Content {
		resp.Content[ct] = openapi.MediaType{
			Schema: openapi.Schema{"allOf": []any{mt.Schema}, "examples": []any{ex}},
		}
	}
}

// requestExamples maps an operationId to its request body example.
//
// Built from this file's own entries plus one map per domain, so a domain can
// document its tools without every other domain's examples being in the way.
func requestExamples() map[string]any {
	out := map[string]any{
		"tools.pixels-to-svg": map[string]any{
			"file_id":         "01JQ8Z5X0K7M3N9P2R4T6V8W0Y",
			"idempotency_key": "sprite-batch-7",
			"options": map[string]any{
				"mode":       "rect",
				"alpha":      "opacity",
				"max_colors": 64,
				"tolerance":  0,
				"scale":      1,
				"simplify":   0,
			},
		},
		"devicelinks.start": map[string]any{
			"client":      "telegram",
			"device_name": "Telegram: ana",
		},
		"devicelinks.token": map[string]any{
			"device_code": "kV3x0Zp8mQ1sT9nL2aR7wYc4HbU6eGdJ5oFiNtX-AqE",
		},
		"tokens.store": map[string]any{
			"email":       "you@example.com",
			"password":    "your-account-password",
			"device_name": "cli",
			"abilities":   []any{abilities.ImageConvert, abilities.PDFCompress},
		},

		// The S4 media tools. Each example is a request that would actually
		// be accepted by the validation in app/tools, so somebody who copies
		// it out of the reference and sends it gets a conversion rather than
		// a 422: the enum values are real members, the geometry is
		// consistent, and no bit rate is set on a lossless format.
		"tools.image-convert": map[string]any{
			"file_id":         "01JQ8Z5X0K7M3N9P2R4T6V8W0Y",
			"idempotency_key": "avatar-batch-3",
			"options": map[string]any{
				"to":            "webp",
				"quality":       82,
				"resize":        "fit",
				"width":         1024,
				"height":        1024,
				"keep_metadata": false,
			},
		},
		"tools.image-compress": map[string]any{
			"file_id":         "01JQ8Z5X0K7M3N9P2R4T6V8W0Y",
			"idempotency_key": "gallery-shrink-12",
			"options": map[string]any{
				"mode":    "lossy",
				"quality": 80,
				"effort":  0,
			},
		},
		"tools.image-vectorize": map[string]any{
			"file_id":         "01JQ8Z5X0K7M3N9P2R4T6V8W0Y",
			"idempotency_key": "logo-vector-2",
			"options": map[string]any{
				"preset":          "poster",
				"mode":            "spline",
				"hierarchical":    "stacked",
				"filter_speckle":  4,
				"color_precision": 6,
				"gradient_step":   16,
				"max_colors":      0,
			},
		},
		"tools.image-resize": map[string]any{
			"file_id":         "01JQ8Z5X0K7M3N9P2R4T6V8W0Y",
			"idempotency_key": "resize-banner-1",
			"options": map[string]any{
				"width":   1200,
				"height":  630,
				"mode":    "fill",
				"upscale": false,
			},
		},
		"tools.image-crop": map[string]any{
			"file_id":         "01JQ8Z5X0K7M3N9P2R4T6V8W0Y",
			"idempotency_key": "crop-square-1",
			"options": map[string]any{
				"aspect":  "1:1",
				"gravity": "center",
			},
		},
		"tools.image-rotate": map[string]any{
			"file_id":         "01JQ8Z5X0K7M3N9P2R4T6V8W0Y",
			"idempotency_key": "rotate-portrait-1",
			"options": map[string]any{
				"degrees": 90,
				"flip":    "horizontal",
			},
		},
		"tools.image-watermark": map[string]any{
			"file_id":         "01JQ8Z5X0K7M3N9P2R4T6V8W0Y",
			"idempotency_key": "watermark-proof-1",
			"options": map[string]any{
				"text":     "DRAFT",
				"position": "bottom-right",
				"opacity":  0.45,
				"scale":    3,
				"color":    "white",
			},
		},
		"tools.image-meme": map[string]any{
			"file_id":         "01JQ8Z5X0K7M3N9P2R4T6V8W0Y",
			"idempotency_key": "meme-1",
			"options": map[string]any{
				"top_text":    "WHEN TESTS PASS",
				"bottom_text": "ON THE FIRST RUN",
				"uppercase":   true,
			},
		},
		"tools.image-blur": map[string]any{
			"file_id":         "01JQ8Z5X0K7M3N9P2R4T6V8W0Y",
			"idempotency_key": "blur-redact-1",
			"options": map[string]any{
				"effect":   "pixelate",
				"strength": 12,
				"left":     100,
				"top":      80,
				"width":    240,
				"height":   180,
			},
		},
		"tools.image-adjust": map[string]any{
			"file_id":         "01JQ8Z5X0K7M3N9P2R4T6V8W0Y",
			"idempotency_key": "adjust-photo-1",
			"options": map[string]any{
				"filter":     "warm",
				"brightness": 8,
				"contrast":   12,
				"sharpen":    20,
			},
		},
		"tools.image-upscale": map[string]any{
			"file_id":         "01JQ8Z5X0K7M3N9P2R4T6V8W0Y",
			"idempotency_key": "upscale-2x-1",
			"options": map[string]any{
				"scale":   2,
				"sharpen": 35,
			},
		},
		"tools.image-remove-bg": map[string]any{
			"file_id":         "01JQ8Z5X0K7M3N9P2R4T6V8W0Y",
			"idempotency_key": "remove-bg-1",
			"options": map[string]any{
				"tolerance": 24,
				"mode":      "edges",
				"color":     "auto",
				"feather":   2,
			},
		},
	}

	maps.Copy(out, pdfRequestExamples())
	maps.Copy(out, archiveRequestExamples())
	maps.Copy(out, spriteRequestExamples())

	return out
}

// examplePlaceholderKey shows the shape of an issued key, "vk_<id>.<secret>",
// without being one: a real secret comes from crypto/rand.Text (base32), so a
// hyphenated sentence cannot be mistaken for one, and
// TestNoExampleLeaksACredential asserts it.
const examplePlaceholderKey = "vk_7f3c1b9e.replace-this-with-the-key-you-receive"

// componentExamples maps a component schema name to its example. Nothing here
// is a real credential: the keys are obvious placeholders and the addresses
// use the reserved example.com domain (RFC 2606).
func componentExamples() map[string]any {
	return map[string]any{
		"TokenIssued": map[string]any{
			"id":         "k_7f3c1b9e",
			"token":      examplePlaceholderKey,
			"type":       "Bearer",
			"abilities":  []any{abilities.ImageConvert, abilities.PDFCompress},
			"expires_at": "2026-02-04T10:00:00Z",
		},
		"LinkStarted": map[string]any{
			"device_code":      "kV3x0Zp8mQ1sT9nL2aR7wYc4HbU6eGdJ5oFiNtX-AqE",
			"user_code":        "BCDF-2346",
			"verification_url": "https://tools.example.com/account/link?code=BCDF-2346",
			"expires_in":       600,
			"interval":         3,
		},
		"LinkToken": map[string]any{
			"status":     "approved",
			"id":         "k_7f3c1b9e",
			"token":      examplePlaceholderKey,
			"type":       "Bearer",
			"abilities":  []any{abilities.ImageConvert, abilities.PDFCompress},
			"expires_at": "2026-02-04T10:00:00Z",
		},
		"UsageView": map[string]any{
			"unlimited":         false,
			"budget_seconds":    1800,
			"spent_seconds":     120,
			"remaining_seconds": 1680,
			"resets_at":         "2026-01-06T00:00:00Z",
		},
		"TokenList":         map[string]any{"data": []any{tokenExample()}},
		"Token":             tokenExample(),
		"AbilityList":       map[string]any{"data": toAny(abilities.All())},
		"ToolList":          map[string]any{"data": []any{"pixels-to-svg"}},
		"TypeList":          map[string]any{"data": toAny(detect.Types())},
		"UploadList":        map[string]any{"data": []any{uploadExample()}},
		"UploadView":        uploadExample(),
		"ResultList":        map[string]any{"data": []any{resultExample()}},
		"ResultFile":        resultExample(),
		"ConversionView":    conversionExample(),
		"ConversionList":    map[string]any{"data": []any{conversionExample()}},
		"ErrorCatalog":      map[string]any{"data": errorCatalogExample()},
		"ErrorCatalogEntry": errorCatalogExample()[0],
		"User": map[string]any{
			"id":                1,
			"created_at":        "2026-01-05T09:58:12Z",
			"updated_at":        "2026-01-05T09:58:12Z",
			"name":              "Ada Lovelace",
			"email":             "you@example.com",
			"email_verified_at": "2026-01-05T10:01:44Z",
		},

		// The S4 media capability responses. These show what the production
		// image actually answers, which is the point of the endpoints: AVIF
		// and HEIC are read and not written, because Debian's libheif ships
		// no encoder, and an example that implied otherwise would undo the
		// probing it exists to publish.
		"MediaCapabilities": mediaCapabilitiesExample(),
		"ImageFormat":       imageFormatExample(),
	}
}

// mediaCapabilitiesExample is the image-convert capability answer, abridged to
// three formats: enough to show a readable-and-writable one, a write-only
// shape and a read-only one, without repeating the whole table.
func mediaCapabilitiesExample() map[string]any {
	return map[string]any{
		"formats": []any{
			imageFormatExample(),
			map[string]any{
				"name": "avif", "label": "AVIF", "mime": "image/avif",
				"extension": ".avif", "read": true, "write": false, "animated": false,
			},
			map[string]any{
				"name": "bmp", "label": "BMP", "mime": "image/bmp",
				"extension": ".bmp", "read": true, "write": false, "animated": false,
			},
		},
		"writable":     []any{"jpeg", "png", "webp", "jxl", "gif", "tiff"},
		"readable":     []any{"image/jpeg", "image/png", "image/webp", "image/gif", "image/tiff"},
		"resize_modes": toAny(tools.ImageResizeModes()),
		"flips":        toAny(tools.ImageFlips()),
		"rotations":    []any{0, 90, 180, 270},
	}
}

// imageFormatExample is one format a client can both send and receive.
func imageFormatExample() map[string]any {
	return map[string]any{
		"name": "webp", "label": "WebP", "mime": "image/webp",
		"extension": ".webp", "read": true, "write": true, "animated": true,
	}
}

// conversionExample is one conversion, shown mid-run so every field that is
// null before a conversion ends is visible rather than guessed at.
func conversionExample() map[string]any {
	return map[string]any{
		"id":            "01JQ8Z5X0K7M3N9P2R4T6V8W0Y",
		"tool":          "pixels-to-svg",
		"status":        "running",
		"progress":      60,
		"phase":         "tracing",
		"bytes_in":      18_452,
		"bytes_out":     0,
		"error_type":    "",
		"error_message": "",
		"started_at":    "2026-02-03T10:00:02Z",
		"finished_at":   nil,
		"expires_at":    "2026-02-03T11:00:02Z",
		"created_at":    "2026-02-03T10:00:00Z",
	}
}

// uploadExample is one stored upload, shown with the size and type the server
// detected rather than the ones a client claimed.
func uploadExample() map[string]any {
	return map[string]any{
		"id":         "01JQ8Z5X0K7M3N9P2R4T6V8W0Y",
		"name":       "sprite.png",
		"mime":       "image/png",
		"size_bytes": 18_452,
		"expires_at": "2026-02-04T10:00:00Z",
		"created_at": "2026-02-03T10:00:00Z",
	}
}

// resultExample is a finished conversion's output. The URL shows the shape of
// a signed link without being one: the signature is a placeholder, and
// TestNoExampleLeaksACredential asserts no example is usable.
func resultExample() map[string]any {
	return map[string]any{
		"name":       "sprite.svg",
		"mime":       "image/svg+xml",
		"size_bytes": 2_914,
		"url": "https://tools.example.com/files/01JQ8Z5X0K7M3N9P2R4T6V8W0Y" +
			"?expires=1770199200&signature=replace-this-with-the-signature-you-receive",
		"expires_at": "2026-02-03T10:05:02Z",
	}
}

// errorCatalogExample is the real taxonomy, built from the same source the
// endpoint serves, so the example cannot drift from the answer.
func errorCatalogExample() []any {
	out := make([]any, 0, len(jobs.Catalog()))
	for _, info := range jobs.Catalog() {
		out = append(out, map[string]any{
			"type":    string(info.Type),
			"message": info.Message,
			"retry":   info.Retry,
		})
	}

	return out
}

// tokenExample is one row of GET /api/v1/tokens. user_id is empty because the
// listing query does not select it.
func tokenExample() map[string]any {
	return map[string]any{
		"id":           "k_7f3c1b9e",
		"user_id":      "",
		"name":         "cli",
		"abilities":    []any{abilities.ImageConvert, abilities.PDFCompress},
		"last_used_at": "2026-01-06T14:22:03Z",
		"expires_at":   "2026-02-04T10:00:00Z",
		"revoked_at":   nil,
	}
}

func problemExample() map[string]any {
	return map[string]any{
		"type":       "about:blank",
		"title":      "Unauthorized",
		"status":     401,
		"detail":     "This action requires authentication.",
		"instance":   "/api/v1/me",
		"request_id": "01JQZ8R4T6WQ2N9K3V5Y7B0C1D",
	}
}

func validationProblemExample() map[string]any {
	return map[string]any{
		"type":       "about:blank",
		"title":      "Validation failed",
		"status":     422,
		"detail":     "1 field(s) are invalid.",
		"instance":   "/api/v1/tokens",
		"request_id": "01JQZ8R4T6WQ2N9K3V5Y7B0C1D",
		"errors": map[string]any{
			"abilities": []any{"Unknown abilities: image:resize. Allowed: " + abilities.All()[0] + ", ..."},
		},
	}
}

func toAny(in []string) []any {
	out := make([]any, len(in))
	for i, v := range in {
		out[i] = v
	}

	return out
}
