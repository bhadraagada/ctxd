// Package codex provides the OpenAI Codex CLI adapter for ctxd.
//
// Codex CLI is OpenAI's terminal-based coding assistant.
// Integration is primarily via:
// 1. Environment variable injection (CODEX_CONTEXT)
// 2. System prompt file injection
// 3. Wrapper mode via ctx wrap
//
// Usage:
//
//	ctx wrap codex "your prompt here"
//
// Or set up environment:
//
//	export CODEX_SYSTEM_PROMPT_FILE=/tmp/ctxd-context.md
//	codex "your prompt"
package codex

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/opencode-ai/ctxd/internal/git"
	"github.com/opencode-ai/ctxd/internal/memory"
	"github.com/opencode-ai/ctxd/pkg/client"
)

// Adapter provides Codex CLI integration with ctxd.
type Adapter struct {
	client *client.Client
}

// New creates a new Codex adapter.
func New() *Adapter {
	return &Adapter{
		client: client.DefaultClient(),
	}
}

// NewWithClient creates an adapter with a custom client.
func NewWithClient(c *client.Client) *Adapter {
	return &Adapter{client: c}
}

// GetContext retrieves context for the current directory.
func (a *Adapter) GetContext() (*memory.ContextResponse, error) {
	cwd, err := os.Getwd()
	if err != nil {
		return nil, err
	}

	repoInfo, _ := git.Detect(cwd)

	req := memory.ContextRequest{
		Tool: "codex",
	}

	if repoInfo != nil && repoInfo.Remote != "" {
		req.Repo = repoInfo.Remote
	}

	return a.client.GetContext(req)
}

// FormatContextForPrompt formats the context response for Codex system prompt.
func (a *Adapter) FormatContextForPrompt(ctx *memory.ContextResponse) string {
	if ctx == nil || len(ctx.Blocks) == 0 {
		return ""
	}

	var sb strings.Builder
	sb.WriteString("# Context from ctxd\n\n")
	sb.WriteString("The following context has been loaded from the user's memory system.\n")
	sb.WriteString("Use this information to provide more relevant assistance.\n\n")

	for _, block := range ctx.Blocks {
		sb.WriteString(fmt.Sprintf("## %s\n\n", block.Title))
		sb.WriteString(block.Content)
		sb.WriteString("\n\n")
	}

	return sb.String()
}

// WriteSystemPromptFile writes context to a temporary file for Codex.
func (a *Adapter) WriteSystemPromptFile() (string, error) {
	ctx, err := a.GetContext()
	if err != nil {
		return "", err
	}

	content := a.FormatContextForPrompt(ctx)
	if content == "" {
		return "", nil
	}

	// Create temp file
	tmpDir := os.TempDir()
	promptFile := filepath.Join(tmpDir, "ctxd-codex-context.md")

	if err := os.WriteFile(promptFile, []byte(content), 0644); err != nil {
		return "", err
	}

	return promptFile, nil
}

// WrapCommand wraps a codex command with context injection.
func (a *Adapter) WrapCommand(args []string) (*exec.Cmd, func(), error) {
	promptFile, err := a.WriteSystemPromptFile()
	if err != nil {
		return nil, nil, err
	}

	cleanup := func() {
		if promptFile != "" {
			os.Remove(promptFile)
		}
	}

	// Build command
	cmd := exec.Command("codex", args...)
	cmd.Env = os.Environ()

	// Inject context via environment
	if promptFile != "" {
		cmd.Env = append(cmd.Env, "CODEX_SYSTEM_PROMPT_FILE="+promptFile)
	}

	// Also set generic context env var
	ctx, _ := a.GetContext()
	if ctx != nil && len(ctx.Blocks) > 0 {
		cmd.Env = append(cmd.Env, "CTXD_CONTEXT="+a.FormatContextForPrompt(ctx))
	}

	return cmd, cleanup, nil
}

// Run executes codex with context.
func (a *Adapter) Run(args []string) error {
	cmd, cleanup, err := a.WrapCommand(args)
	if err != nil {
		return err
	}
	defer cleanup()

	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	return cmd.Run()
}

// Suggest submits a memory suggestion to ctxd.
func (a *Adapter) Suggest(content string, memType memory.Type, tags []string) error {
	cwd, _ := os.Getwd()
	repoInfo, _ := git.Detect(cwd)

	scope := memory.ScopeUser()
	if repoInfo != nil && repoInfo.Remote != "" {
		scope = memory.ScopeRepo(repoInfo.Remote)
	}

	sug := &memory.Suggestion{
		Scope:   scope,
		Type:    memType,
		Content: content,
		Tags:    tags,
		Source:  "codex",
	}

	return a.client.Suggest(sug)
}

// LogEvent logs a tool execution event.
func (a *Adapter) LogEvent(command, outcome string) error {
	cwd, _ := os.Getwd()
	repoInfo, _ := git.Detect(cwd)

	repoScope := ""
	if repoInfo != nil && repoInfo.Remote != "" {
		repoScope = memory.ScopeRepo(repoInfo.Remote)
	}

	evt := &memory.Event{
		Tool:      "codex",
		Command:   command,
		Outcome:   outcome,
		RepoScope: repoScope,
	}

	return a.client.LogEvent(evt)
}

// SetupInstructions returns setup instructions for Codex integration.
func SetupInstructions() string {
	return `# Codex CLI Integration with ctxd

## Option 1: Use ctx wrap (Recommended)

Run codex through the ctx wrapper:

    ctx wrap codex "your prompt here"

This automatically injects context from ctxd.

## Option 2: Shell Alias

Add to your shell profile (~/.bashrc, ~/.zshrc, etc.):

    # ctxd-enhanced codex
    codex() {
        local ctx_file=$(mktemp)
        ctx context > "$ctx_file" 2>/dev/null
        CODEX_SYSTEM_PROMPT_FILE="$ctx_file" command codex "$@"
        rm -f "$ctx_file"
    }

## Option 3: Environment Variable

Set up persistent environment:

    # In your shell profile
    export CTXD_ENABLED=1
    
    # Codex will check for CTXD_CONTEXT env var
    alias codex='ctx wrap codex'

## Writing Back to ctxd

After a Codex session, save important learnings:

    ctx set --type fact "Discovered that the API rate limits at 100 req/min"
    ctx set --type trap "Don't use deprecated v1 endpoints"
`
}
