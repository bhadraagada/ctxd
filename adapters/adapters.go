// Package adapters provides a unified interface for all ctxd adapters.
package adapters

import (
	"github.com/opencode-ai/ctxd/adapters/aider"
	"github.com/opencode-ai/ctxd/adapters/claude"
	"github.com/opencode-ai/ctxd/adapters/cline"
	"github.com/opencode-ai/ctxd/adapters/codex"
	"github.com/opencode-ai/ctxd/adapters/cursor"
	"github.com/opencode-ai/ctxd/adapters/opencode"
	"github.com/opencode-ai/ctxd/internal/memory"
	"github.com/opencode-ai/ctxd/pkg/client"
)

// ToolAdapter defines the interface that all tool adapters must implement.
type ToolAdapter interface {
	// GetContext retrieves context for the current directory.
	GetContext() (*memory.ContextResponse, error)

	// Suggest submits a memory suggestion to ctxd.
	Suggest(content string, memType memory.Type, tags []string) error

	// LogEvent logs a tool execution event.
	LogEvent(command, outcome string) error
}

// AdapterInfo contains metadata about an adapter.
type AdapterInfo struct {
	Name         string   // Short name (e.g., "claude", "cursor")
	DisplayName  string   // Display name (e.g., "Claude Code", "Cursor IDE")
	Description  string   // Brief description
	SupportsMCP  bool     // Whether the tool supports MCP
	SupportsWrap bool     // Whether ctx wrap works for this tool
	ConfigFiles  []string // Config files the adapter can manage
}

// Registry holds all available adapters.
var Registry = map[string]AdapterInfo{
	"opencode": {
		Name:         "opencode",
		DisplayName:  "OpenCode",
		Description:  "OpenCode AI coding CLI",
		SupportsMCP:  true,
		SupportsWrap: true,
		ConfigFiles:  []string{},
	},
	"claude": {
		Name:         "claude",
		DisplayName:  "Claude Code",
		Description:  "Anthropic's Claude Code CLI",
		SupportsMCP:  true,
		SupportsWrap: true,
		ConfigFiles:  []string{"CLAUDE.md"},
	},
	"codex": {
		Name:         "codex",
		DisplayName:  "Codex CLI",
		Description:  "OpenAI's Codex CLI",
		SupportsMCP:  false,
		SupportsWrap: true,
		ConfigFiles:  []string{},
	},
	"cursor": {
		Name:         "cursor",
		DisplayName:  "Cursor IDE",
		Description:  "AI-powered code editor",
		SupportsMCP:  false,
		SupportsWrap: false,
		ConfigFiles:  []string{".cursorrules", ".cursor/rules/"},
	},
	"aider": {
		Name:         "aider",
		DisplayName:  "Aider",
		Description:  "AI pair programming in terminal",
		SupportsMCP:  false,
		SupportsWrap: true,
		ConfigFiles:  []string{".aider.conf.yml", ".aider.model.md", ".aider.context.md"},
	},
	"cline": {
		Name:         "cline",
		DisplayName:  "Cline",
		Description:  "VSCode AI coding extension",
		SupportsMCP:  true,
		SupportsWrap: false,
		ConfigFiles:  []string{".clinerules", ".clineignore"},
	},
}

// GetAdapter returns the appropriate adapter for a tool.
func GetAdapter(toolName string, c *client.Client) ToolAdapter {
	if c == nil {
		c = client.DefaultClient()
	}

	switch toolName {
	case "opencode":
		return opencode.NewWithClient(c)
	case "claude":
		return claude.NewWithClient(c)
	case "codex":
		return codex.NewWithClient(c)
	case "cursor":
		return cursor.NewWithClient(c)
	case "aider":
		return aider.NewWithClient(c)
	case "cline":
		return cline.NewWithClient(c)
	default:
		// Return generic opencode adapter as fallback
		return opencode.NewWithClient(c)
	}
}

// ListAdapters returns all available adapter names.
func ListAdapters() []string {
	names := make([]string, 0, len(Registry))
	for name := range Registry {
		names = append(names, name)
	}
	return names
}

// GetAdapterInfo returns info about a specific adapter.
func GetAdapterInfo(name string) (AdapterInfo, bool) {
	info, ok := Registry[name]
	return info, ok
}

// MCPAdapters returns names of adapters that support MCP.
func MCPAdapters() []string {
	var names []string
	for name, info := range Registry {
		if info.SupportsMCP {
			names = append(names, name)
		}
	}
	return names
}

// WrapAdapters returns names of adapters that support ctx wrap.
func WrapAdapters() []string {
	var names []string
	for name, info := range Registry {
		if info.SupportsWrap {
			names = append(names, name)
		}
	}
	return names
}
