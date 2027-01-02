package tests

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/AlexGalhardo/vukem/vukemtest"

	"github.com/AlexGalhardo/toolsusy/app/abilities"
	"github.com/AlexGalhardo/toolsusy/bootstrap"
)

func TestSuiteQRNotesTodosAndRegexEndpoints(t *testing.T) {
	t.Parallel()

	app := vukemtest.New(t, bootstrap.New)
	key := issueKey(t, app, "suite-user@example.com", abilities.ImageConvert)
	client := app.Client(t).WithToken(key)

	// 1. QR Code generator (base + multi-format WebP & PDF exports + embed HTML + share link)
	qrRes := client.PostJSON("/api/v1/suite/qr", map[string]any{
		"type":     "wifi",
		"ssid":     "Studio-5G",
		"password": "secret-passphrase",
		"security": "WPA",
		"level":    "M",
		"size":     256,
		"format":   "webp",
	})
	qrRes.AssertOK()
	var qrOut struct {
		Version      int    `json:"version"`
		SVG          string `json:"svg"`
		PNGBase64    string `json:"png_base64"`
		EmbedHTML    string `json:"embed_html"`
		ShareLink    string `json:"share_link"`
		ExportBase64 string `json:"export_base64"`
		ExportMIME   string `json:"export_mime"`
		ExportExt    string `json:"export_ext"`
	}
	if err := json.Unmarshal([]byte(qrRes.Body()), &qrOut); err != nil {
		t.Fatalf("decode qr response: %v", err)
	}
	if qrOut.Version < 1 || !strings.HasPrefix(qrOut.SVG, "<svg ") || qrOut.PNGBase64 == "" ||
		!strings.Contains(qrOut.EmbedHTML, "<img src=\"data:image/png;base64,") ||
		qrOut.ShareLink == "" || qrOut.ExportBase64 == "" || qrOut.ExportMIME != "image/webp" || qrOut.ExportExt != "webp" {
		t.Fatalf(
			"unexpected qr response: version=%d svgLen=%d pngLen=%d mime=%q ext=%q",
			qrOut.Version,
			len(qrOut.SVG),
			len(qrOut.PNGBase64),
			qrOut.ExportMIME,
			qrOut.ExportExt,
		)
	}

	qrPDF := client.PostJSON("/api/v1/suite/qr", map[string]any{
		"type":    "text",
		"payload": "https://alexgalhardo.github.io/toolsusy/",
		"format":  "pdf",
	})
	qrPDF.AssertOK()
	if !strings.Contains(qrPDF.Body(), `"export_mime":"application/pdf"`) {
		t.Fatalf("expected PDF export mime, got: %s", qrPDF.Body())
	}

	// 2. Markdown Notes CRUD + XSS-safe render
	fRes := client.PostJSON("/api/v1/suite/notes/folders", map[string]any{"name": "Projects"})
	fRes.AssertStatus(201)
	var folder struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal([]byte(fRes.Body()), &folder)

	nRes := client.PostJSON("/api/v1/suite/notes", map[string]any{
		"folder_id": folder.ID,
		"title":     "Plan 023",
		"content":   "# Plan 023\n\nSee [[Release]] #go <script>alert(1)</script>",
	})
	nRes.AssertOK()

	listNotes := client.Get("/api/v1/suite/notes")
	listNotes.AssertOK()
	if !strings.Contains(listNotes.Body(), "Plan 023") {
		t.Fatalf("expected created note in list: %s", listNotes.Body())
	}

	renderRes := client.PostJSON("/api/v1/suite/notes/render", map[string]any{
		"content": "# Hi\n\n<script>alert(1)</script> [[Target]] #tag1",
	})
	renderRes.AssertOK()
	if strings.Contains(renderRes.Body(), "<script>") {
		t.Fatalf("XSS script leaked in markdown render: %s", renderRes.Body())
	}

	// 3. Categorized TodoList CRUD
	catRes := client.PostJSON("/api/v1/suite/todos/categories", map[string]any{
		"name":  "Filmes 2027",
		"color": "#86abff",
	})
	catRes.AssertOK()
	var cat struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal([]byte(catRes.Body()), &cat)

	taskRes := client.PostJSON("/api/v1/suite/todos/items", map[string]any{
		"category_id": cat.ID,
		"title":       "Dune: Messiah",
		"priority":    "high",
	})
	taskRes.AssertOK()

	listTodos := client.Get("/api/v1/suite/todos")
	listTodos.AssertOK()
	if !strings.Contains(listTodos.Body(), "Filmes 2027") || !strings.Contains(listTodos.Body(), "Dune: Messiah") {
		t.Fatalf("unexpected todos list: %s", listTodos.Body())
	}

	// 4. Go RE2 Regex evaluation
	rxRes := client.PostJSON("/api/v1/suite/regex", map[string]any{
		"pattern":     `(?P<user>[a-z]+)@(?P<host>[a-z.]+)`,
		"text":        "mail alex@toolsusy.dev",
		"flags":       "gi",
		"replacement": "${user}/${host}",
		"do_replace":  true,
	})
	rxRes.AssertOK()
	if !strings.Contains(rxRes.Body(), "alex/toolsusy.dev") {
		t.Fatalf("unexpected regex output: %s", rxRes.Body())
	}
}

func TestSuiteLocalOnlyAndSSRFBoundaries(t *testing.T) {
	t.Parallel()

	// Server mode (default): local-only tools MUST return 403 Forbidden and SSRF MUST block loopback/metadata.
	serverApp := appWithEnv(t, map[string]string{"APP_MODE": "server"})
	sKey := issueKey(t, serverApp, "server-user@example.com", abilities.ImageConvert)
	sClient := serverApp.Client(t).WithToken(sKey)

	sClient.Get("/api/v1/suite/wifi").AssertForbidden()
	sClient.PostJSON("/api/v1/suite/wifi/reveal", map[string]any{"ssid": "Studio"}).AssertForbidden()
	sClient.Get("/api/v1/suite/network/local-ports").AssertForbidden()
	sClient.Get("/api/v1/suite/sysinfo").AssertForbidden()

	// SSRF private IP blocked in server mode.
	sClient.PostJSON("/api/v1/suite/network/ports", map[string]any{
		"host":     "169.254.169.254",
		"ports":    []int{80},
		"protocol": "tcp",
	}).AssertForbidden()

	// Local mode: sysinfo succeeds cleanly on local loopback/test client.
	lApp, _ := localApp(t)
	lKey := issueKey(t, lApp, "local-user@example.com", abilities.ImageConvert)
	lClient := lApp.Client(t).WithToken(lKey)

	sysRes := lClient.Get("/api/v1/suite/sysinfo")
	sysRes.AssertOK()
	if !strings.Contains(sysRes.Body(), "# System Information") {
		t.Fatalf("unexpected sysinfo response: %s", sysRes.Body())
	}

	// A tunnel or proxy on this machine connects from loopback for a remote client.
	for _, header := range []string{"X-Forwarded-For", "Forwarded", "Via"} {
		relayed := lApp.Client(t).WithToken(lKey).WithHeader(header, "203.0.113.9")
		relayed.Get("/api/v1/suite/wifi").AssertForbidden()
		relayed.PostJSON("/api/v1/suite/wifi/reveal", map[string]any{"ssid": "Studio"}).AssertForbidden()
	}

	lanClient := lApp.Client(t).WithToken(lKey).WithIP("192.168.0.20")
	lanClient.PostJSON("/api/v1/suite/wifi/reveal", map[string]any{"ssid": "Studio"}).AssertForbidden()

	// A spelling bootstrap does not take for local mode must not open these either.
	shouting := appWithEnv(t, map[string]string{"APP_MODE": "LOCAL"})
	shoutingKey := issueKey(t, shouting, "shouting-user@example.com", abilities.ImageConvert)
	shouting.Client(t).WithToken(shoutingKey).Get("/api/v1/suite/sysinfo").AssertForbidden()
}
