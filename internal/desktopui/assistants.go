package desktopui

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/AlexGalhardo/toolsusy/app/abilities"
)

// MCPClient selects which AI assistant's configuration snippet to render.
type MCPClient int

// Supported MCP clients for configuration snippet generation.
const (
	MCPClaudeDesktop MCPClient = iota
	MCPClaudeCode
	MCPCursor
	MCPGeminiCLI
)

// MCPAbilityFamily groups related API abilities under one user-facing checkbox
// on the Agents screen.
type MCPAbilityFamily struct {
	ID        string
	LabelKey  string
	DefaultOn bool
	Abilities []string
}

// MCPAbilityFamilies lists the selectable tool-permission groups for desktop
// assistant keys. abilities.TokensManage is deliberately absent: desktop MCP
// keys may never list or revoke other API keys.
var MCPAbilityFamilies = []MCPAbilityFamily{
	{
		ID:        "pdf",
		LabelKey:  "assistants.scope_pdf",
		DefaultOn: true,
		Abilities: []string{
			abilities.PDFStructure,
			abilities.PDFConvert,
			abilities.PDFEdit,
			abilities.PDFCompress,
		},
	},
	{
		ID:        "images",
		LabelKey:  "assistants.scope_images",
		DefaultOn: true,
		Abilities: []string{
			abilities.ImageConvert,
			abilities.ImageCompress,
			abilities.ImageEdit,
			abilities.PixelsSVG,
			abilities.SpriteSheet,
		},
	},
	{
		ID:        "media",
		LabelKey:  "assistants.scope_media",
		DefaultOn: true,
		Abilities: []string{
			abilities.VideoConvert,
			abilities.VideoEdit,
			abilities.AudioConvert,
		},
	},
	{
		ID:        "archives",
		LabelKey:  "assistants.scope_archives",
		DefaultOn: true,
		Abilities: []string{abilities.Archive},
	},
	{
		ID:        "transcribe",
		LabelKey:  "assistants.scope_transcribe",
		DefaultOn: true,
		Abilities: []string{abilities.VideoTranscribe},
	},
	{
		ID:        "pdf_security",
		LabelKey:  "assistants.scope_pdf_security",
		DefaultOn: false,
		Abilities: []string{abilities.PDFSecurity},
	},
	{
		ID:        "download",
		LabelKey:  "assistants.scope_download",
		DefaultOn: false,
		Abilities: []string{abilities.VideoDownload},
	},
}

// DefaultMCPAbilities returns the abilities granted by default when creating a
// desktop MCP key (core conversion families; excludes tokens:manage,
// pdf:security, and video:download).
func DefaultMCPAbilities() []string {
	var out []string

	for _, fam := range MCPAbilityFamilies {
		if fam.DefaultOn {
			out = append(out, fam.Abilities...)
		}
	}

	return out
}

// ErrNoMCPAbilities is returned when CreateMCPKey is called with no abilities.
var ErrNoMCPAbilities = errors.New("desktopui: select at least one ability group for the MCP key")

// DetectMCPBinary reports whether the `toolsusy` CLI binary is in PATH and
// returns its resolved path.
func DetectMCPBinary() (string, bool) {
	path, err := exec.LookPath("toolsusy")
	if err != nil {
		return "", false
	}

	return path, true
}

// CreateMCPKey mints a new API key for the signed-in local user with the
// validated subset of tool abilities in granted, valid for 90 days. Unknown
// abilities, empty slices, and abilities.TokensManage are refused. The
// plaintext token is shown once and never stored in preferences.
func (b *Backend) CreateMCPKey(ctx context.Context, granted []string) (string, error) {
	clean := normalizeMCPAbilities(granted)
	if len(clean) == 0 {
		return "", ErrNoMCPAbilities
	}

	if bad := abilities.Unknown(clean); len(bad) > 0 {
		return "", fmt.Errorf("desktopui: unknown MCP abilities: %s", strings.Join(bad, ", "))
	}

	if slices.Contains(clean, abilities.TokensManage) {
		return "", errors.New("desktopui: MCP keys cannot grant tokens:manage")
	}

	user, err := b.currentUser(ctx)
	if err != nil {
		return "", err
	}

	plain, _, err := b.accounts.Tokens.Create(
		ctx,
		user.AuthID(),
		"desktop-mcp",
		clean,
		90*24*time.Hour,
	)
	if err != nil {
		return "", fmt.Errorf("desktopui: issue MCP key: %w", err)
	}

	return plain, nil
}

func normalizeMCPAbilities(granted []string) []string {
	seen := make(map[string]struct{}, len(granted))
	clean := make([]string, 0, len(granted))

	for _, raw := range granted {
		a := strings.TrimSpace(raw)
		if a == "" {
			continue
		}

		if _, ok := seen[a]; ok {
			continue
		}

		seen[a] = struct{}{}
		clean = append(clean, a)
	}

	return clean
}

func newAssistantsScopes() map[string]*ui.Signal[bool] {
	scopes := make(map[string]*ui.Signal[bool], len(MCPAbilityFamilies))
	for _, fam := range MCPAbilityFamilies {
		scopes[fam.ID] = ui.NewSignal(fam.DefaultOn)
	}

	return scopes
}

// SelectedMCPAbilities returns the deduplicated list of abilities checked on
// the Agents screen, reading signals without reactive tracking.
func (a *App) SelectedMCPAbilities() []string {
	var out []string

	for _, fam := range MCPAbilityFamilies {
		sig := a.AssistantsScopes[fam.ID]
		if sig != nil && sig.Peek() {
			out = append(out, fam.Abilities...)
		}
	}

	return out
}

// GenerateMCPKey issues a fresh scoped MCP key off the UI thread and fills it
// into the Assistants screen's config snippet.
func (a *App) GenerateMCPKey() {
	if a.AssistantsBusy.Peek() {
		return
	}

	selected := a.SelectedMCPAbilities()
	if len(selected) == 0 {
		a.AssistantsCopied.Set("")
		a.AssistantsError.Set(a.t("assistants.scopes_empty"))

		return
	}

	a.AssistantsBusy.Set(true)
	a.AssistantsCopied.Set("")
	a.AssistantsError.Set("")
	post := a.sessionPost()

	a.run(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()

		key, err := a.backend.CreateMCPKey(ctx, selected)

		post(func() {
			a.AssistantsBusy.Set(false)
			if err != nil {
				a.AssistantsError.Set(err.Error())
				return
			}

			a.AssistantsKey.Set(key)
			a.AssistantsCopied.Set(a.t("assistants.key_created"))
		})
	})
}

func mcpSnippetFor(client MCPClient, apiKey string) (filename, snippet string) {
	key := apiKey
	if key == "" {
		key = "paste-your-key-here"
	}

	if client == MCPClaudeCode {
		return "terminal", fmt.Sprintf("claude mcp add toolsusy -e TOOLSUSY_API_KEY=%s -- toolsusy mcp", key)
	}

	type mcpServerEntry struct {
		Command string            `json:"command"`
		Args    []string          `json:"args"`
		Env     map[string]string `json:"env"`
	}
	type mcpConfigDoc struct {
		MCPServers map[string]mcpServerEntry `json:"mcpServers"`
	}

	cfg := mcpConfigDoc{
		MCPServers: map[string]mcpServerEntry{
			"toolsusy": {
				Command: "toolsusy",
				Args:    []string{"mcp"},
				Env: map[string]string{
					"TOOLSUSY_API_KEY": key,
				},
			},
		},
	}

	raw, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		raw = []byte("{}")
	}

	switch client {
	case MCPCursor:
		return ".cursor/mcp.json", string(raw)
	case MCPGeminiCLI:
		return "~/.gemini/settings.json", string(raw)
	default:
		return "claude_desktop_config.json", string(raw)
	}
}
