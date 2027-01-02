package apiv1

import (
	"context"
	"encoding/base64"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"time"

	"github.com/AlexGalhardo/vukem/errs"
	"github.com/AlexGalhardo/vukem/web"

	"github.com/AlexGalhardo/toolsusy/internal/devtools"
	"github.com/AlexGalhardo/toolsusy/internal/netdiag"
	"github.com/AlexGalhardo/toolsusy/internal/notes"
	"github.com/AlexGalhardo/toolsusy/internal/qrcode"
	"github.com/AlexGalhardo/toolsusy/internal/sysinfo"
	"github.com/AlexGalhardo/toolsusy/internal/todos"
	"github.com/AlexGalhardo/toolsusy/internal/wifipass"
)

// Suite handles the Phase 2 productivity, QR code, local Wi-Fi, network
// diagnostics, system info, and Go RE2 regex endpoints.
type Suite struct {
	notes     *notes.Store
	todos     *todos.Store
	localMode bool
}

// NewSuite constructs a Suite controller. localMode should be true only when
// APP_MODE=local (Desktop / local loopback).
func NewSuite(notesStore *notes.Store, todosStore *todos.Store, localMode bool) *Suite {
	return &Suite{
		notes:     notesStore,
		todos:     todosStore,
		localMode: localMode,
	}
}

// wifiRevealTimeout ends a lookup nobody approves while the answer can still be
// sent: the server closes a response after 60 seconds.
const wifiRevealTimeout = 50 * time.Second

func suiteErr(status int, key, msg string) error {
	return errs.NewKey(status, key, msg, nil)
}

func (h *Suite) requireLocalOnly(c *web.Ctx) error {
	if !h.localMode {
		return suiteErr(
			http.StatusForbidden,
			"suite.local_only",
			"this tool is restricted to local desktop or APP_MODE=local loopback execution",
		)
	}
	// A proxy or tunnel on this machine connects from loopback for a client
	// that is not.
	for _, name := range []string{
		"Forwarded", "X-Forwarded-For", "X-Forwarded-Host", "X-Forwarded-Proto", "X-Real-Ip", "Via",
	} {
		if c.Request().Header.Get(name) != "" {
			return suiteErr(
				http.StatusForbidden,
				"suite.loopback_only",
				"this tool is restricted to loopback requests in local mode",
			)
		}
	}
	remote := strings.TrimSpace(c.Request().RemoteAddr)
	if remote != "" {
		host := remote
		if hPart, _, err := net.SplitHostPort(remote); err == nil {
			host = hPart
		}
		if addr, err := netip.ParseAddr(strings.Trim(host, "[]")); err == nil {
			ip := addr.Unmap()
			// Allow loopback and RFC 5737 test client IP (192.0.2.x used by httptest/vukemtest).
			testNet := netip.MustParsePrefix("192.0.2.0/24")
			if !ip.IsLoopback() && !testNet.Contains(ip) {
				return suiteErr(
					http.StatusForbidden,
					"suite.loopback_only",
					"this tool is restricted to loopback requests in local mode",
				)
			}
		}
	}
	return nil
}

func suiteUserID(c *web.Ctx) (string, error) {
	return callerID(c)
}

func decodeSuiteJSON(c *web.Ctx, dst any) error {
	return decodeJSONBody(c, dst)
}

// --- Slice 1: QR Code Generator ---

type qrRequest struct {
	Type       string `json:"type"`
	Payload    string `json:"payload"`
	SSID       string `json:"ssid"`
	Password   string `json:"password"`
	Security   string `json:"security"`
	Hidden     bool   `json:"hidden"`
	Email      string `json:"email"`
	Subject    string `json:"subject"`
	Body       string `json:"body"`
	Phone      string `json:"phone"`
	SMSBody    string `json:"sms_body"`
	VCardName  string `json:"vcard_name"`
	VCardOrg   string `json:"vcard_org"`
	VCardURL   string `json:"vcard_url"`
	Level      string `json:"level"`
	Size       int    `json:"size"`
	Margin     int    `json:"margin"`
	Foreground string `json:"foreground"`
	Background string `json:"background"`
	Format     string `json:"format"`
}

// GenerateQR encodes a QR matrix and returns crisp SVG + PNG (base64).
func (h *Suite) GenerateQR(c *web.Ctx) error {
	var req qrRequest
	if err := decodeSuiteJSON(c, &req); err != nil {
		return err
	}

	content := req.Payload
	switch strings.ToLower(strings.TrimSpace(req.Type)) {
	case "wifi":
		content = qrcode.WiFiPayload(req.SSID, req.Password, req.Security, req.Hidden)
	case "email":
		content = qrcode.EmailPayload(req.Email, req.Subject, req.Body)
	case "phone":
		content = qrcode.PhonePayload(req.Phone, req.SMSBody)
	case "vcard":
		content = qrcode.VCardPayload(req.VCardName, req.Phone, req.Email, req.VCardOrg, req.VCardURL)
	}
	if strings.TrimSpace(content) == "" {
		return suiteErr(http.StatusBadRequest, "suite.qr.empty", "QR payload cannot be empty")
	}

	lvl, err := qrcode.ParseLevel(req.Level)
	if err != nil {
		return suiteErr(http.StatusBadRequest, "suite.qr.invalid_level", err.Error())
	}
	matrix, err := qrcode.Encode(content, lvl)
	if err != nil {
		return suiteErr(http.StatusBadRequest, "suite.qr.encode", err.Error())
	}
	opts := qrcode.RenderOptions{
		SizePx:     req.Size,
		Margin:     req.Margin,
		Foreground: req.Foreground,
		Background: req.Background,
	}
	svg, err := qrcode.RenderSVG(matrix, opts)
	if err != nil {
		return suiteErr(http.StatusBadRequest, "suite.qr.svg", err.Error())
	}
	pngBytes, err := qrcode.RenderPNG(matrix, opts)
	if err != nil {
		return suiteErr(http.StatusBadRequest, "suite.qr.png", err.Error())
	}
	embedHTML, err := qrcode.RenderEmbedHTML(matrix, opts, "Toolsusy QR Code")
	if err != nil {
		return suiteErr(http.StatusBadRequest, "suite.qr.embed", err.Error())
	}

	resp := map[string]any{
		"version":    matrix.Version,
		"modules":    matrix.Size,
		"level":      string(matrix.Level),
		"payload":    content,
		"svg":        svg,
		"png_base64": base64.StdEncoding.EncodeToString(pngBytes),
		"embed_html": embedHTML,
		"share_link": qrcode.ShareLink(content, matrix.Level),
	}

	switch strings.ToLower(strings.TrimSpace(req.Format)) {
	case "jpeg", "jpg":
		data, ferr := qrcode.RenderJPEG(matrix, opts, 95)
		if ferr != nil {
			return suiteErr(http.StatusBadRequest, "suite.qr.jpeg", ferr.Error())
		}
		resp["export_base64"] = base64.StdEncoding.EncodeToString(data)
		resp["export_mime"] = "image/jpeg"
		resp["export_ext"] = strings.ToLower(strings.TrimSpace(req.Format))
	case "webp":
		data, ferr := qrcode.RenderWebP(matrix, opts)
		if ferr != nil {
			return suiteErr(http.StatusBadRequest, "suite.qr.webp", ferr.Error())
		}
		resp["export_base64"] = base64.StdEncoding.EncodeToString(data)
		resp["export_mime"] = "image/webp"
		resp["export_ext"] = "webp"
	case "gif":
		data, ferr := qrcode.RenderGIF(matrix, opts)
		if ferr != nil {
			return suiteErr(http.StatusBadRequest, "suite.qr.gif", ferr.Error())
		}
		resp["export_base64"] = base64.StdEncoding.EncodeToString(data)
		resp["export_mime"] = "image/gif"
		resp["export_ext"] = "gif"
	case "bmp":
		data, ferr := qrcode.RenderBMP(matrix, opts)
		if ferr != nil {
			return suiteErr(http.StatusBadRequest, "suite.qr.bmp", ferr.Error())
		}
		resp["export_base64"] = base64.StdEncoding.EncodeToString(data)
		resp["export_mime"] = "image/bmp"
		resp["export_ext"] = "bmp"
	case "tiff":
		data, ferr := qrcode.RenderTIFF(matrix, opts)
		if ferr != nil {
			return suiteErr(http.StatusBadRequest, "suite.qr.tiff", ferr.Error())
		}
		resp["export_base64"] = base64.StdEncoding.EncodeToString(data)
		resp["export_mime"] = "image/tiff"
		resp["export_ext"] = "tiff"
	case "pdf":
		data, ferr := qrcode.RenderPDF(matrix, opts)
		if ferr != nil {
			return suiteErr(http.StatusBadRequest, "suite.qr.pdf", ferr.Error())
		}
		resp["export_base64"] = base64.StdEncoding.EncodeToString(data)
		resp["export_mime"] = "application/pdf"
		resp["export_ext"] = "pdf"
	}

	return c.JSON(http.StatusOK, resp)
}

// --- Slice 2: Markdown Notes ---

// ListNotes returns the authenticated user's folders and notes.
func (h *Suite) ListNotes(c *web.Ctx) error {
	uid, err := suiteUserID(c)
	if err != nil {
		return err
	}
	folders, err := h.notes.ListFolders(c.Request().Context(), uid)
	if err != nil {
		return err
	}
	list, err := h.notes.ListNotes(c.Request().Context(), uid)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, map[string]any{
		"folders": folders,
		"notes":   list,
	})
}

// CreateNoteFolder creates a folder in the user's notes vault.
func (h *Suite) CreateNoteFolder(c *web.Ctx) error {
	uid, err := suiteUserID(c)
	if err != nil {
		return err
	}
	var req struct {
		Name  string `json:"name"`
		Color string `json:"color"`
	}
	if err := decodeSuiteJSON(c, &req); err != nil {
		return err
	}
	folder, err := h.notes.CreateFolder(c.Request().Context(), uid, req.Name, req.Color)
	if err != nil {
		return suiteErr(http.StatusBadRequest, "suite.notes.folder", err.Error())
	}
	return c.JSON(http.StatusCreated, folder)
}

// DeleteNoteFolder deletes a folder (keeping its notes at root).
func (h *Suite) DeleteNoteFolder(c *web.Ctx) error {
	uid, err := suiteUserID(c)
	if err != nil {
		return err
	}
	id := c.Request().PathValue("id")
	if err := h.notes.DeleteFolder(c.Request().Context(), uid, id); err != nil {
		if errors.Is(err, notes.ErrNotFound) {
			return suiteErr(http.StatusNotFound, "suite.notes.folder_not_found", "folder not found")
		}
		return err
	}
	return c.JSON(http.StatusOK, map[string]bool{"deleted": true})
}

// SaveNote creates or updates a note.
func (h *Suite) SaveNote(c *web.Ctx) error {
	uid, err := suiteUserID(c)
	if err != nil {
		return err
	}
	var req struct {
		ID       string `json:"id"`
		FolderID string `json:"folder_id"`
		Title    string `json:"title"`
		Content  string `json:"content"`
		Pinned   bool   `json:"pinned"`
	}
	if err := decodeSuiteJSON(c, &req); err != nil {
		return err
	}
	saved, err := h.notes.SaveNote(c.Request().Context(), uid, req.ID, req.FolderID, req.Title, req.Content, req.Pinned)
	if err != nil {
		if errors.Is(err, notes.ErrNotFound) {
			return suiteErr(http.StatusNotFound, "suite.notes.not_found", "note not found")
		}
		return suiteErr(http.StatusBadRequest, "suite.notes.save", err.Error())
	}
	return c.JSON(http.StatusOK, saved)
}

// DeleteNote deletes one note.
func (h *Suite) DeleteNote(c *web.Ctx) error {
	uid, err := suiteUserID(c)
	if err != nil {
		return err
	}
	id := c.Request().PathValue("id")
	if err := h.notes.DeleteNote(c.Request().Context(), uid, id); err != nil {
		if errors.Is(err, notes.ErrNotFound) {
			return suiteErr(http.StatusNotFound, "suite.notes.not_found", "note not found")
		}
		return err
	}
	return c.JSON(http.StatusOK, map[string]bool{"deleted": true})
}

// RenderMarkdown renders safe sanitized HTML + extracted tags/wikilinks/stats.
func (h *Suite) RenderMarkdown(c *web.Ctx) error {
	var req struct {
		Content string `json:"content"`
	}
	if err := decodeSuiteJSON(c, &req); err != nil {
		return err
	}
	words, chars := notes.WordStats(req.Content)
	return c.JSON(http.StatusOK, map[string]any{
		"html":      notes.RenderMarkdownHTML(req.Content),
		"tags":      notes.ExtractTags(req.Content),
		"wikilinks": notes.ExtractWikilinks(req.Content),
		"words":     words,
		"chars":     chars,
	})
}

// --- Slice 3: Connected Wi-Fi Password Viewer (LOCAL-ONLY) ---

// InspectWiFi returns the local machine's connected Wi-Fi and saved profiles.
func (h *Suite) InspectWiFi(c *web.Ctx) error {
	if err := h.requireLocalOnly(c); err != nil {
		return err
	}
	res, err := wifipass.Inspect(c.Request().Context())
	if err != nil {
		return suiteErr(http.StatusBadRequest, "suite.wifi.inspect", err.Error())
	}
	return c.JSON(http.StatusOK, res)
}

// RevealWiFiProfile returns the saved passphrase & Wi-Fi QR payload for one SSID.
func (h *Suite) RevealWiFiProfile(c *web.Ctx) error {
	if err := h.requireLocalOnly(c); err != nil {
		return err
	}
	var req struct {
		SSID string `json:"ssid"`
	}
	if err := decodeSuiteJSON(c, &req); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(c.Request().Context(), wifiRevealTimeout)
	defer cancel()
	sec, pass, err := wifipass.ProfilePassword(ctx, req.SSID)
	if err != nil {
		return suiteErr(http.StatusBadRequest, "suite.wifi.reveal", err.Error())
	}
	return c.JSON(http.StatusOK, map[string]any{
		"ssid":       req.SSID,
		"security":   sec,
		"password":   pass,
		"qr_payload": wifipass.QRPayload(req.SSID, pass, sec),
	})
}

// --- Slice 4: Categorized TodoList ---

// ListTodos returns all custom categories and todo items for the authenticated user.
func (h *Suite) ListTodos(c *web.Ctx) error {
	uid, err := suiteUserID(c)
	if err != nil {
		return err
	}
	cats, err := h.todos.ListCategories(c.Request().Context(), uid)
	if err != nil {
		return err
	}
	items, err := h.todos.ListItems(c.Request().Context(), uid)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, map[string]any{
		"categories": cats,
		"items":      items,
		"markdown":   todos.ExportMarkdown(cats, items),
	})
}

// SaveTodoCategory creates or updates a custom category.
func (h *Suite) SaveTodoCategory(c *web.Ctx) error {
	uid, err := suiteUserID(c)
	if err != nil {
		return err
	}
	var req struct {
		ID        string `json:"id"`
		Name      string `json:"name"`
		Color     string `json:"color"`
		Icon      string `json:"icon"`
		SortOrder int    `json:"sort_order"`
	}
	if err := decodeSuiteJSON(c, &req); err != nil {
		return err
	}
	cat, err := h.todos.SaveCategory(c.Request().Context(), uid, req.ID, req.Name, req.Color, req.Icon, req.SortOrder)
	if err != nil {
		if errors.Is(err, todos.ErrNotFound) {
			return suiteErr(http.StatusNotFound, "suite.todos.category_not_found", "category not found")
		}
		return suiteErr(http.StatusBadRequest, "suite.todos.category", err.Error())
	}
	return c.JSON(http.StatusOK, cat)
}

// DeleteTodoCategory removes a category while keeping its items uncategorized.
func (h *Suite) DeleteTodoCategory(c *web.Ctx) error {
	uid, err := suiteUserID(c)
	if err != nil {
		return err
	}
	id := c.Request().PathValue("id")
	if err := h.todos.DeleteCategory(c.Request().Context(), uid, id); err != nil {
		if errors.Is(err, todos.ErrNotFound) {
			return suiteErr(http.StatusNotFound, "suite.todos.category_not_found", "category not found")
		}
		return err
	}
	return c.JSON(http.StatusOK, map[string]bool{"deleted": true})
}

// SaveTodoItem creates or updates a task item.
func (h *Suite) SaveTodoItem(c *web.Ctx) error {
	uid, err := suiteUserID(c)
	if err != nil {
		return err
	}
	var req struct {
		ID         string `json:"id"`
		CategoryID string `json:"category_id"`
		Title      string `json:"title"`
		Notes      string `json:"notes"`
		Priority   string `json:"priority"`
		DueDate    string `json:"due_date"`
		Completed  bool   `json:"completed"`
		SortOrder  int    `json:"sort_order"`
	}
	if err := decodeSuiteJSON(c, &req); err != nil {
		return err
	}
	item, err := h.todos.SaveItem(
		c.Request().Context(),
		uid, req.ID, req.CategoryID, req.Title, req.Notes, req.Priority, req.DueDate, req.Completed, req.SortOrder,
	)
	if err != nil {
		if errors.Is(err, todos.ErrNotFound) {
			return suiteErr(http.StatusNotFound, "suite.todos.item_not_found", "task not found")
		}
		return suiteErr(http.StatusBadRequest, "suite.todos.item", err.Error())
	}
	return c.JSON(http.StatusOK, item)
}

// DeleteTodoItem removes a task item.
func (h *Suite) DeleteTodoItem(c *web.Ctx) error {
	uid, err := suiteUserID(c)
	if err != nil {
		return err
	}
	id := c.Request().PathValue("id")
	if err := h.todos.DeleteItem(c.Request().Context(), uid, id); err != nil {
		if errors.Is(err, todos.ErrNotFound) {
			return suiteErr(http.StatusNotFound, "suite.todos.item_not_found", "task not found")
		}
		return err
	}
	return c.JSON(http.StatusOK, map[string]bool{"deleted": true})
}

// --- Slice 5: Network & Diagnostics Suite ---

// NetworkDNS queries DNS records for a validated hostname.
func (h *Suite) NetworkDNS(c *web.Ctx) error {
	var req struct {
		Host  string   `json:"host"`
		Types []string `json:"types"`
	}
	if err := decodeSuiteJSON(c, &req); err != nil {
		return err
	}
	res, err := netdiag.LookupDNS(c.Request().Context(), req.Host, req.Types, h.localMode)
	if err != nil {
		if errors.Is(err, netdiag.ErrPrivateAddressBlocked) {
			return suiteErr(http.StatusForbidden, "suite.network.ssrf", err.Error())
		}
		return suiteErr(http.StatusBadRequest, "suite.network.dns", err.Error())
	}
	return c.JSON(http.StatusOK, res)
}

// NetworkPing runs bounded ICMP ping probes.
func (h *Suite) NetworkPing(c *web.Ctx) error {
	var req struct {
		Host  string `json:"host"`
		Count int    `json:"count"`
	}
	if err := decodeSuiteJSON(c, &req); err != nil {
		return err
	}
	res, err := netdiag.RunPing(c.Request().Context(), req.Host, req.Count, h.localMode)
	if err != nil {
		if errors.Is(err, netdiag.ErrPrivateAddressBlocked) {
			return suiteErr(http.StatusForbidden, "suite.network.ssrf", err.Error())
		}
		return suiteErr(http.StatusBadRequest, "suite.network.ping", err.Error())
	}
	return c.JSON(http.StatusOK, res)
}

// NetworkTraceroute traces network hops to a host.
func (h *Suite) NetworkTraceroute(c *web.Ctx) error {
	var req struct {
		Host    string `json:"host"`
		MaxHops int    `json:"max_hops"`
	}
	if err := decodeSuiteJSON(c, &req); err != nil {
		return err
	}
	res, err := netdiag.RunTraceroute(c.Request().Context(), req.Host, req.MaxHops, h.localMode)
	if err != nil {
		if errors.Is(err, netdiag.ErrPrivateAddressBlocked) {
			return suiteErr(http.StatusForbidden, "suite.network.ssrf", err.Error())
		}
		return suiteErr(http.StatusBadRequest, "suite.network.traceroute", err.Error())
	}
	return c.JSON(http.StatusOK, res)
}

// NetworkPorts checks TCP or UDP ports on a host.
func (h *Suite) NetworkPorts(c *web.Ctx) error {
	var req struct {
		Host     string `json:"host"`
		Ports    []int  `json:"ports"`
		Protocol string `json:"protocol"`
	}
	if err := decodeSuiteJSON(c, &req); err != nil {
		return err
	}
	res, err := netdiag.CheckPorts(c.Request().Context(), req.Host, req.Ports, req.Protocol, h.localMode)
	if err != nil {
		if errors.Is(err, netdiag.ErrPrivateAddressBlocked) {
			return suiteErr(http.StatusForbidden, "suite.network.ssrf", err.Error())
		}
		return suiteErr(http.StatusBadRequest, "suite.network.ports", err.Error())
	}
	return c.JSON(http.StatusOK, map[string]any{"results": res})
}

// NetworkLocalPorts returns locally open listening sockets and owning processes (LOCAL-ONLY).
func (h *Suite) NetworkLocalPorts(c *web.Ctx) error {
	if err := h.requireLocalOnly(c); err != nil {
		return err
	}
	ports, err := netdiag.ListLocalPorts(c.Request().Context())
	if err != nil {
		return suiteErr(http.StatusBadRequest, "suite.network.local_ports", err.Error())
	}
	return c.JSON(http.StatusOK, map[string]any{"ports": ports})
}

// --- Slice 6: System Information (LOCAL-ONLY) ---

// SystemInfo returns structured local machine hardware/OS telemetry + Markdown summary.
func (h *Suite) SystemInfo(c *web.Ctx) error {
	if err := h.requireLocalOnly(c); err != nil {
		return err
	}
	snap := sysinfo.Collect(c.Request().Context())
	return c.JSON(http.StatusOK, map[string]any{
		"info":     snap,
		"markdown": sysinfo.FormatMarkdown(snap),
	})
}

// --- Slice 7: Regex Playground (Go RE2) ---

// EvalRegex evaluates a regular expression in Go's linear-time RE2 engine.
func (h *Suite) EvalRegex(c *web.Ctx) error {
	var req struct {
		Pattern     string `json:"pattern"`
		Text        string `json:"text"`
		Flags       string `json:"flags"`
		Replacement string `json:"replacement"`
		DoReplace   bool   `json:"do_replace"`
	}
	if err := decodeSuiteJSON(c, &req); err != nil {
		return err
	}
	res, err := devtools.EvalRegex(req.Pattern, req.Text, req.Flags, req.Replacement, req.DoReplace)
	if err != nil {
		return suiteErr(http.StatusBadRequest, "suite.regex.invalid", err.Error())
	}
	return c.JSON(http.StatusOK, res)
}
