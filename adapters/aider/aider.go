// Package aider provides the Aider adapter for ctxd.
//
// Aider is a terminal-based AI pair programming tool.
// It supports several integration points:
// 1. --read flag to include context files
// 2. .aider.conf.yml configuration
// 3. AIDER_* environment variables
// 4. Convention files (.aider.model.md, etc.)
//
// Usage:
//
//	ctx wrap aider                    # Run with context injection
//	ctx aider setup                   # Set up .aider.conf.yml
//	ctx aider inject                  # Create .aider.model.md
package aider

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

// Adapter provides Aider integration with ctxd.
type Adapter struct {
	client *client.Client
}

// New creates a new Aider adapter.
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
		Tool: "aider",
	}

	if repoInfo != nil && repoInfo.Remote != "" {
		req.Repo = repoInfo.Remote
	}

	return a.client.GetContext(req)
}

// FormatContextForAider formats context for Aider consumption.
func (a *Adapter) FormatContextForAider(ctx *memory.ContextResponse) string {
	if ctx == nil || len(ctx.Blocks) == 0 {
		return ""
	}

	var sb strings.Builder
	sb.WriteString("# Project Context from ctxd\n\n")
	sb.WriteString("This context has been loaded from the developer's memory system.\n")
	sb.WriteString("Please consider this information when making suggestions.\n\n")

	for _, block := range ctx.Blocks {
		sb.WriteString(fmt.Sprintf("## %s\n\n", block.Title))
		sb.WriteString(block.Content)
		sb.WriteString("\n\n")
	}

	return sb.String()
}

// WriteContextFile writes context to .aider.context.md for --read flag.
func (a *Adapter) WriteContextFile(repoRoot string) (string, error) {
	ctx, err := a.GetContext()
	if err != nil {
		return "", err
	}

	content := a.FormatContextForAider(ctx)
	if content == "" {
		return "", nil
	}

	contextFile := filepath.Join(repoRoot, ".aider.context.md")
	if err := os.WriteFile(contextFile, []byte(content), 0644); err != nil {
		return "", err
	}

	return contextFile, nil
}

// InjectIntoConventions creates/updates .aider.model.md with ctxd context.
// This file is automatically read by Aider for model instructions.
func (a *Adapter) InjectIntoConventions(repoRoot string) error {
	ctx, err := a.GetContext()
	if err != nil {
		return err
	}

	if len(ctx.Blocks) == 0 {
		return nil
	}

	conventionsPath := filepath.Join(repoRoot, ".aider.model.md")

	existingContent := ""
	if data, err := os.ReadFile(conventionsPath); err == nil {
		existingContent = string(data)
	}

	ctxdMarker := "<!-- ctxd:start -->"
	ctxdEndMarker := "<!-- ctxd:end -->"

	var newContent strings.Builder

	if strings.Contains(existingContent, ctxdMarker) {
		startIdx := strings.Index(existingContent, ctxdMarker)
		endIdx := strings.Index(existingContent, ctxdEndMarker)

		if endIdx > startIdx {
			newContent.WriteString(existingContent[:startIdx])
			newContent.WriteString(ctxdMarker)
			newContent.WriteString("\n")
			newContent.WriteString(a.FormatContextForAider(ctx))
			newContent.WriteString(ctxdEndMarker)
			newContent.WriteString(existingContent[endIdx+len(ctxdEndMarker):])
		}
	} else {
		if existingContent != "" {
			newContent.WriteString(existingContent)
			newContent.WriteString("\n\n")
		}
		newContent.WriteString(ctxdMarker)
		newContent.WriteString("\n")
		newContent.WriteString(a.FormatContextForAider(ctx))
		newContent.WriteString(ctxdEndMarker)
		newContent.WriteString("\n")
	}

	return os.WriteFile(conventionsPath, []byte(newContent.String()), 0644)
}

// GenerateAiderConfig generates .aider.conf.yml with ctxd integration.
func (a *Adapter) GenerateAiderConfig(repoRoot string) error {
	configPath := filepath.Join(repoRoot, ".aider.conf.yml")

	config := `# Aider configuration with ctxd integration
# See: https://aider.chat/docs/config.html

# Read ctxd context file automatically
read:
  - .aider.context.md

# Auto-commit settings
auto-commits: true
dirty-commits: true

# Git settings  
git: true
gitignore: true

# Model settings (customize as needed)
# model: gpt-4
# edit-format: diff

# Environment
# CTXD integration is active
`

	// Check if file exists
	if _, err := os.Stat(configPath); err == nil {
		// File exists, append ctxd read if not present
		data, err := os.ReadFile(configPath)
		if err != nil {
			return err
		}

		content := string(data)
		if !strings.Contains(content, ".aider.context.md") {
			// Add to read section or create one
			if strings.Contains(content, "read:") {
				content = strings.Replace(content, "read:", "read:\n  - .aider.context.md", 1)
			} else {
				content += "\n\nread:\n  - .aider.context.md\n"
			}
			return os.WriteFile(configPath, []byte(content), 0644)
		}
		return nil
	}

	return os.WriteFile(configPath, []byte(config), 0644)
}

// WrapCommand wraps an aider command with context injection.
func (a *Adapter) WrapCommand(repoRoot string, args []string) (*exec.Cmd, func(), error) {
	// Write context file
	contextFile, err := a.WriteContextFile(repoRoot)
	if err != nil {
		return nil, nil, err
	}

	cleanup := func() {
		// Optionally clean up context file
		// os.Remove(contextFile)
	}

	// Build aider command with --read flag
	cmdArgs := args
	if contextFile != "" {
		// Prepend --read flag
		cmdArgs = append([]string{"--read", contextFile}, args...)
	}

	cmd := exec.Command("aider", cmdArgs...)
	cmd.Dir = repoRoot
	cmd.Env = os.Environ()

	// Set generic context env var
	ctx, _ := a.GetContext()
	if ctx != nil && len(ctx.Blocks) > 0 {
		cmd.Env = append(cmd.Env, "CTXD_CONTEXT="+a.FormatContextForAider(ctx))
	}

	return cmd, cleanup, nil
}

// Run executes aider with context.
func (a *Adapter) Run(args []string) error {
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}

	cmd, cleanup, err := a.WrapCommand(cwd, args)
	if err != nil {
		return err
	}
	defer cleanup()

	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	return cmd.Run()
}

// ParseAiderHistory parses .aider.chat.history.md for potential memories.
// This can extract decisions, conventions discovered, etc.
func (a *Adapter) ParseAiderHistory(repoRoot string) ([]memory.Suggestion, error) {
	historyPath := filepath.Join(repoRoot, ".aider.chat.history.md")

	data, err := os.ReadFile(historyPath)
	if err != nil {
		return nil, err
	}

	content := string(data)
	var suggestions []memory.Suggestion

	cwd, _ := os.Getwd()
	repoInfo, _ := git.Detect(cwd)
	scope := memory.ScopeUser()
	if repoInfo != nil && repoInfo.Remote != "" {
		scope = memory.ScopeRepo(repoInfo.Remote)
	}

	// Look for patterns that might indicate learnings
	patterns := []struct {
		keywords []string
		memType  memory.Type
	}{
		{[]string{"always ", "never ", "must ", "should "}, memory.TypeRule},
		{[]string{"note:", "important:", "remember:"}, memory.TypeFact},
		{[]string{"bug:", "issue:", "problem:", "gotcha:"}, memory.TypeTrap},
		{[]string{"convention:", "pattern:", "style:"}, memory.TypePreference},
	}

	lines := strings.Split(content, "\n")
	for _, line := range lines {
		lineLower := strings.ToLower(line)

		for _, p := range patterns {
			for _, kw := range p.keywords {
				if strings.Contains(lineLower, kw) {
					sug := memory.Suggestion{
						Scope:   scope,
						Type:    p.memType,
						Content: strings.TrimSpace(line),
						Tags:    []string{"aider", "extracted"},
						Source:  "aider-history",
					}
					suggestions = append(suggestions, sug)
					break
				}
			}
		}
	}

	return suggestions, nil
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
		Source:  "aider",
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
		Tool:      "aider",
		Command:   command,
		Outcome:   outcome,
		RepoScope: repoScope,
	}

	return a.client.LogEvent(evt)
}

// SetupInstructions returns setup instructions for Aider integration.
func SetupInstructions() string {
	return `# Aider Integration with ctxd

## Option 1: Use ctx wrap (Recommended)

Run aider through the ctx wrapper:

    ctx wrap aider

This automatically:
- Creates .aider.context.md with ctxd context
- Passes it to aider via --read flag

## Option 2: Inject into .aider.model.md

Create/update .aider.model.md with ctxd context:

    ctx aider inject

This file is automatically read by Aider.

## Option 3: Set up .aider.conf.yml

Generate Aider config that includes ctxd context:

    ctx aider setup

This creates .aider.conf.yml with:

    read:
      - .aider.context.md

## Option 4: Shell Alias

Add to your shell profile:

    aider() {
        ctx aider context > .aider.context.md
        command aider --read .aider.context.md "$@"
    }

## Extracting Learnings

After an Aider session, extract potential memories:

    ctx aider extract

This parses .aider.chat.history.md and suggests memories.

## Files Created

- .aider.context.md - Context for --read flag (add to .gitignore)
- .aider.model.md - Model instructions (can be committed)
- .aider.conf.yml - Aider configuration
`
}
