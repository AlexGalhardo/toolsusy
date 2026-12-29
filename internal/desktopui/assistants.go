package desktopui

import (
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"time"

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

// DetectMCPBinary reports whether the `toolsusy` CLI binary is in PATH and
// returns its resolved path.
func DetectMCPBinary() (string, bool) {
	path, err := exec.LookPath("toolsusy")
	if err != nil {
		return "", false
	}

	return path, true
}

// CreateMCPKey mints a new API key for the signed-in local user with all tool
// abilities, valid for 90 days. The plaintext token is shown once and never
// stored in preferences.
func (b *Backend) CreateMCPKey(ctx context.Context) (string, error) {
	user, err := b.currentUser(ctx)
	if err != nil {
		return "", err
	}

	plain, _, err := b.accounts.Tokens.Create(
		ctx,
		user.AuthID(),
		"desktop-mcp",
		abilities.All(),
		90*24*time.Hour,
	)
	if err != nil {
		return "", fmt.Errorf("desktopui: issue MCP key: %w", err)
	}

	return plain, nil
}

// GenerateMCPKey issues a fresh MCP key off the UI thread and fills it into
// the Assistants screen's config snippet.
func (a *App) GenerateMCPKey() {
	if a.AssistantsBusy.Peek() {
		return
	}

	a.AssistantsBusy.Set(true)
	a.AssistantsCopied.Set("")
	a.AssistantsError.Set("")
	post := a.sessionPost()

	a.run(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()

		key, err := a.backend.CreateMCPKey(ctx)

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
