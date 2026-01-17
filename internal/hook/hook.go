// Package hook provides hook integration for AI CLI tools.
//
// Hooks are commands that run in response to events in AI CLI tools like
// Claude Code. This package provides functionality to:
// - Generate context output formatted for hook consumption
// - Configure hook settings in various AI tools
// - Handle hook lifecycle events (pre-prompt, post-response, etc.)
package hook

import (
	"fmt"
	"strings"
	"time"

	"github.com/opencode-ai/ctxd/internal/memory"
	"github.com/opencode-ai/ctxd/internal/session"
)

// HookType represents the type of hook event.
type HookType string

const (
	// HookPrePrompt runs before the prompt is sent to the LLM.
	HookPrePrompt HookType = "pre_prompt"
	// HookPostResponse runs after receiving a response from the LLM.
	HookPostResponse HookType = "post_response"
	// HookOnError runs when an error occurs.
	HookOnError HookType = "on_error"
	// HookOnToolUse runs when a tool is invoked.
	HookOnToolUse HookType = "on_tool_use"
	// HookOnSessionStart runs when a new session starts.
	HookOnSessionStart HookType = "on_session_start"
	// HookOnSessionEnd runs when a session ends.
	HookOnSessionEnd HookType = "on_session_end"
)

// HookConfig represents configuration for a specific tool's hooks.
type HookConfig struct {
	Tool          string   `json:"tool"`
	HookTypes     []string `json:"hook_types"`
	ContextScopes []string `json:"context_scopes,omitempty"`
	Format        string   `json:"format,omitempty"` // "markdown", "xml", "json"
	MaxTokens     int      `json:"max_tokens,omitempty"`
}

// HookOutput represents the output generated for a hook.
type HookOutput struct {
	Type      HookType  `json:"type"`
	Tool      string    `json:"tool"`
	Timestamp time.Time `json:"timestamp"`
	Content   string    `json:"content"`
	Metadata  map[string]interface{} `json:"metadata,omitempty"`
}

// ContextFormatter formats context for hook output.
type ContextFormatter struct {
	format    string
	maxTokens int
}

// NewContextFormatter creates a new context formatter.
func NewContextFormatter(format string, maxTokens int) *ContextFormatter {
	if format == "" {
		format = "markdown"
	}
	if maxTokens <= 0 {
		maxTokens = 4000 // Default to ~4k tokens
	}
	return &ContextFormatter{
		format:    format,
		maxTokens: maxTokens,
	}
}

// FormatContext formats memory context for hook output.
func (f *ContextFormatter) FormatContext(ctx *memory.ContextResponse) string {
	if ctx == nil || len(ctx.Blocks) == 0 {
		return ""
	}

	var output string
	switch f.format {
	case "xml":
		output = f.formatXML(ctx)
	case "json":
		output = f.formatJSON(ctx)
	default:
		output = f.formatMarkdown(ctx)
	}

	return f.truncateToTokenLimit(output)
}

// FormatSessionContext formats session context for hook output.
func (f *ContextFormatter) FormatSessionContext(ctx *session.ContextResponse) string {
	if ctx == nil {
		return ""
	}

	switch f.format {
	case "xml":
		return f.formatSessionXML(ctx)
	case "json":
		return f.formatSessionJSON(ctx)
	default:
		return f.formatSessionMarkdown(ctx)
	}
}

// FormatCombined formats both memory and session context.
func (f *ContextFormatter) FormatCombined(memCtx *memory.ContextResponse, sessCtx *session.ContextResponse) string {
	var sb strings.Builder

	// Add memory context
	if memCtx != nil && len(memCtx.Blocks) > 0 {
		sb.WriteString(f.FormatContext(memCtx))
	}

	// Add session context
	if sessCtx != nil && sessCtx.ContextBlock != "" {
		if sb.Len() > 0 {
			sb.WriteString("\n\n")
		}
		sb.WriteString(f.FormatSessionContext(sessCtx))
	}

	return f.truncateToTokenLimit(sb.String())
}

func (f *ContextFormatter) formatMarkdown(ctx *memory.ContextResponse) string {
	var sb strings.Builder
	sb.WriteString("# Context from ctxd\n\n")

	for _, block := range ctx.Blocks {
		sb.WriteString(fmt.Sprintf("## %s\n\n", block.Title))
		sb.WriteString(block.Content)
		sb.WriteString("\n\n")
	}

	return sb.String()
}

func (f *ContextFormatter) formatXML(ctx *memory.ContextResponse) string {
	var sb strings.Builder
	sb.WriteString("<ctxd-context>\n")

	for _, block := range ctx.Blocks {
		sb.WriteString(fmt.Sprintf("  <section title=\"%s\">\n", escapeXML(block.Title)))
		sb.WriteString("    ")
		sb.WriteString(escapeXML(block.Content))
		sb.WriteString("\n  </section>\n")
	}

	sb.WriteString("</ctxd-context>")
	return sb.String()
}

func (f *ContextFormatter) formatJSON(ctx *memory.ContextResponse) string {
	var sb strings.Builder
	sb.WriteString("{\n  \"context\": [\n")

	for i, block := range ctx.Blocks {
		sb.WriteString(fmt.Sprintf("    {\n      \"title\": %q,\n      \"content\": %q\n    }",
			block.Title, block.Content))
		if i < len(ctx.Blocks)-1 {
			sb.WriteString(",")
		}
		sb.WriteString("\n")
	}

	sb.WriteString("  ]\n}")
	return sb.String()
}

func (f *ContextFormatter) formatSessionMarkdown(ctx *session.ContextResponse) string {
	if ctx.ContextBlock != "" {
		return ctx.ContextBlock
	}

	var sb strings.Builder
	sb.WriteString("# Current Session\n\n")

	if ctx.CurrentTask != nil {
		sb.WriteString("## Current Task\n\n")
		sb.WriteString(ctx.CurrentTask.Description)
		sb.WriteString("\n\n")
		if ctx.CurrentTask.Status != "" {
			sb.WriteString(fmt.Sprintf("**Status:** %s\n\n", ctx.CurrentTask.Status))
		}
	}

	if len(ctx.KeyDecisions) > 0 {
		sb.WriteString("## Key Decisions\n\n")
		for _, d := range ctx.KeyDecisions {
			sb.WriteString(fmt.Sprintf("- %s", d.What))
			if d.Why != "" {
				sb.WriteString(fmt.Sprintf(" (%s)", d.Why))
			}
			sb.WriteString("\n")
		}
		sb.WriteString("\n")
	}

	if len(ctx.Learnings) > 0 {
		sb.WriteString("## Learnings\n\n")
		for _, l := range ctx.Learnings {
			sb.WriteString(fmt.Sprintf("- [%s] %s\n", l.Category, l.Content))
		}
		sb.WriteString("\n")
	}

	if len(ctx.OpenErrors) > 0 {
		sb.WriteString("## Open Errors\n\n")
		for _, e := range ctx.OpenErrors {
			sb.WriteString(fmt.Sprintf("- %s", e.Error))
			if e.Context != "" {
				sb.WriteString(fmt.Sprintf(" (context: %s)", e.Context))
			}
			sb.WriteString("\n")
		}
		sb.WriteString("\n")
	}

	return sb.String()
}

func (f *ContextFormatter) formatSessionXML(ctx *session.ContextResponse) string {
	var sb strings.Builder
	sb.WriteString("<session-context>\n")

	if ctx.CurrentTask != nil {
		sb.WriteString(fmt.Sprintf("  <task status=\"%s\">%s</task>\n",
			ctx.CurrentTask.Status, escapeXML(ctx.CurrentTask.Description)))
	}

	if len(ctx.KeyDecisions) > 0 {
		sb.WriteString("  <decisions>\n")
		for _, d := range ctx.KeyDecisions {
			sb.WriteString(fmt.Sprintf("    <decision>%s</decision>\n", escapeXML(d.What)))
		}
		sb.WriteString("  </decisions>\n")
	}

	if len(ctx.Learnings) > 0 {
		sb.WriteString("  <learnings>\n")
		for _, l := range ctx.Learnings {
			sb.WriteString(fmt.Sprintf("    <learning category=\"%s\">%s</learning>\n",
				l.Category, escapeXML(l.Content)))
		}
		sb.WriteString("  </learnings>\n")
	}

	sb.WriteString("</session-context>")
	return sb.String()
}

func (f *ContextFormatter) formatSessionJSON(ctx *session.ContextResponse) string {
	// For now, return the context block as-is wrapped in JSON
	return fmt.Sprintf("{\"session_context\": %q}", ctx.ContextBlock)
}

func (f *ContextFormatter) truncateToTokenLimit(content string) string {
	// Rough estimate: 1 token ≈ 4 characters
	maxChars := f.maxTokens * 4
	if len(content) <= maxChars {
		return content
	}

	// Truncate and add indicator
	return content[:maxChars-50] + "\n\n[Context truncated due to token limit]"
}

func escapeXML(s string) string {
	s = strings.ReplaceAll(s, "&", "&amp;")
	s = strings.ReplaceAll(s, "<", "&lt;")
	s = strings.ReplaceAll(s, ">", "&gt;")
	s = strings.ReplaceAll(s, "\"", "&quot;")
	return s
}

// ClaudeCodeHookConfig generates the hook configuration for Claude Code.
type ClaudeCodeHookConfig struct {
	Hooks []ClaudeCodeHook `json:"hooks"`
}

// ClaudeCodeHook represents a single Claude Code hook configuration.
type ClaudeCodeHook struct {
	// Matcher specifies which events trigger this hook
	Matcher ClaudeCodeHookMatcher `json:"matcher"`
	// Hooks defines the commands to run for each hook type
	Hooks ClaudeCodeHookCommands `json:"hooks"`
}

// ClaudeCodeHookMatcher specifies when a hook should be triggered.
type ClaudeCodeHookMatcher struct {
	// Type can be "tool_call", "prompt_submit", etc.
	Type string `json:"type,omitempty"`
	// Tools specifies which tools trigger the hook (for tool_call type)
	Tools []string `json:"tools,omitempty"`
}

// ClaudeCodeHookCommands defines the commands to run.
type ClaudeCodeHookCommands struct {
	// PreToolExecution runs before a tool executes
	PreToolExecution []ClaudeCodeHookCommand `json:"pre_tool_execution,omitempty"`
	// PostToolExecution runs after a tool executes
	PostToolExecution []ClaudeCodeHookCommand `json:"post_tool_execution,omitempty"`
	// PrePromptSubmit runs before user prompt is sent
	PrePromptSubmit []ClaudeCodeHookCommand `json:"pre_prompt_submit,omitempty"`
	// PostResponse runs after receiving a response
	PostResponse []ClaudeCodeHookCommand `json:"post_response,omitempty"`
}

// ClaudeCodeHookCommand represents a single command to execute.
type ClaudeCodeHookCommand struct {
	// Type is "command" for shell commands
	Type string `json:"type"`
	// Command is the shell command to execute
	Command string `json:"command"`
	// Timeout in milliseconds
	Timeout int `json:"timeout,omitempty"`
}

// GenerateClaudeCodeConfig generates the Claude Code hooks configuration.
func GenerateClaudeCodeConfig(ctxPath string) *ClaudeCodeHookConfig {
	return &ClaudeCodeHookConfig{
		Hooks: []ClaudeCodeHook{
			{
				// Hook for injecting context on prompt submit
				Matcher: ClaudeCodeHookMatcher{
					Type: "prompt_submit",
				},
				Hooks: ClaudeCodeHookCommands{
					PrePromptSubmit: []ClaudeCodeHookCommand{
						{
							Type:    "command",
							Command: fmt.Sprintf("%s hook context --format markdown", ctxPath),
							Timeout: 5000,
						},
					},
				},
			},
			{
				// Hook for capturing session on response
				Matcher: ClaudeCodeHookMatcher{
					Type: "response",
				},
				Hooks: ClaudeCodeHookCommands{
					PostResponse: []ClaudeCodeHookCommand{
						{
							Type:    "command",
							Command: fmt.Sprintf("%s hook capture --tool claude", ctxPath),
							Timeout: 5000,
						},
					},
				},
			},
		},
	}
}

// UserPromptSubmitHookConfig generates a simpler hook for user_prompt_submit events.
// This hook type is supported by Claude Code and injects context into user messages.
func UserPromptSubmitHookConfig(ctxPath string) map[string]interface{} {
	return map[string]interface{}{
		"hooks": map[string]interface{}{
			"user_prompt_submit": []map[string]interface{}{
				{
					"matcher": "",  // Match all prompts
					"hooks": []map[string]interface{}{
						{
							"type":    "command",
							"command": fmt.Sprintf("%s hook context", ctxPath),
							"timeout": 5000,
						},
					},
				},
			},
		},
	}
}
