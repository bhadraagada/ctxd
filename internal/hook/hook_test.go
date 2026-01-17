package hook

import (
	"strings"
	"testing"
	"time"

	"github.com/opencode-ai/ctxd/internal/memory"
	"github.com/opencode-ai/ctxd/internal/session"
)

func TestContextFormatterMarkdown(t *testing.T) {
	f := NewContextFormatter("markdown", 4000)

	ctx := &memory.ContextResponse{
		Blocks: []memory.ContextBlock{
			{Title: "Test Section", Content: "Test content here"},
			{Title: "Another Section", Content: "More content"},
		},
		Scopes:    []string{"user:*"},
		Timestamp: time.Now(),
	}

	output := f.FormatContext(ctx)

	if !strings.Contains(output, "# Context from ctxd") {
		t.Error("Expected markdown header")
	}
	if !strings.Contains(output, "## Test Section") {
		t.Error("Expected section header")
	}
	if !strings.Contains(output, "Test content here") {
		t.Error("Expected content")
	}
}

func TestContextFormatterXML(t *testing.T) {
	f := NewContextFormatter("xml", 4000)

	ctx := &memory.ContextResponse{
		Blocks: []memory.ContextBlock{
			{Title: "Test Section", Content: "Test <content> here"},
		},
		Scopes:    []string{"user:*"},
		Timestamp: time.Now(),
	}

	output := f.FormatContext(ctx)

	if !strings.Contains(output, "<ctxd-context>") {
		t.Error("Expected XML root element")
	}
	if !strings.Contains(output, `title="Test Section"`) {
		t.Error("Expected section title attribute")
	}
	// Check XML escaping
	if !strings.Contains(output, "&lt;content&gt;") {
		t.Error("Expected escaped XML content")
	}
}

func TestContextFormatterJSON(t *testing.T) {
	f := NewContextFormatter("json", 4000)

	ctx := &memory.ContextResponse{
		Blocks: []memory.ContextBlock{
			{Title: "Test Section", Content: "Test content"},
		},
		Scopes:    []string{"user:*"},
		Timestamp: time.Now(),
	}

	output := f.FormatContext(ctx)

	if !strings.Contains(output, `"context"`) {
		t.Error("Expected JSON context key")
	}
	if !strings.Contains(output, `"title"`) {
		t.Error("Expected JSON title key")
	}
}

func TestContextFormatterSessionMarkdown(t *testing.T) {
	f := NewContextFormatter("markdown", 4000)

	ctx := &session.ContextResponse{
		CurrentTask: &session.Task{
			Description: "Fix the bug",
			Status:      "in_progress",
		},
		KeyDecisions: []session.Decision{
			{What: "Use interface pattern", Why: "Better testing"},
		},
		Learnings: []session.Learning{
			{Category: "architecture", Content: "Services should be stateless"},
		},
		ContextBlock: "",
	}

	output := f.FormatSessionContext(ctx)

	if !strings.Contains(output, "# Current Session") {
		t.Error("Expected session header")
	}
	if !strings.Contains(output, "Fix the bug") {
		t.Error("Expected task description")
	}
	if !strings.Contains(output, "Use interface pattern") {
		t.Error("Expected decision")
	}
}

func TestContextFormatterCombined(t *testing.T) {
	f := NewContextFormatter("markdown", 4000)

	memCtx := &memory.ContextResponse{
		Blocks: []memory.ContextBlock{
			{Title: "Project Info", Content: "This is a Go project"},
		},
		Timestamp: time.Now(),
	}

	sessCtx := &session.ContextResponse{
		ContextBlock: "## Current Session\n\nWorking on feature X",
	}

	output := f.FormatCombined(memCtx, sessCtx)

	if !strings.Contains(output, "Project Info") {
		t.Error("Expected memory context")
	}
	if !strings.Contains(output, "Current Session") {
		t.Error("Expected session context")
	}
}

func TestContextFormatterTruncation(t *testing.T) {
	// Create formatter with very low token limit
	// 1 token ≈ 4 characters, so 50 tokens = ~200 chars
	f := NewContextFormatter("markdown", 50)

	ctx := &memory.ContextResponse{
		Blocks: []memory.ContextBlock{
			{Title: "Long Section", Content: strings.Repeat("a", 1000)},
		},
		Timestamp: time.Now(),
	}

	output := f.FormatContext(ctx)

	if !strings.Contains(output, "[Context truncated") {
		t.Error("Expected truncation message")
	}
	// Should be truncated to ~200 chars (50 tokens * 4)
	if len(output) > 300 {
		t.Errorf("Expected truncation to around 200 chars, got length %d", len(output))
	}
}

func TestGenerateClaudeCodeConfig(t *testing.T) {
	config := GenerateClaudeCodeConfig("/usr/local/bin/ctx")

	if len(config.Hooks) == 0 {
		t.Error("Expected at least one hook")
	}

	// Check the first hook has the expected command
	found := false
	for _, hook := range config.Hooks {
		for _, cmd := range hook.Hooks.PrePromptSubmit {
			if strings.Contains(cmd.Command, "ctx hook context") {
				found = true
				break
			}
		}
	}

	if !found {
		t.Error("Expected hook with ctx hook context command")
	}
}

func TestUserPromptSubmitHookConfig(t *testing.T) {
	config := UserPromptSubmitHookConfig("/usr/local/bin/ctx")

	hooks, ok := config["hooks"].(map[string]interface{})
	if !ok {
		t.Fatal("Expected hooks map")
	}

	userPromptSubmit, ok := hooks["user_prompt_submit"]
	if !ok {
		t.Error("Expected user_prompt_submit key")
	}

	hookList, ok := userPromptSubmit.([]map[string]interface{})
	if !ok || len(hookList) == 0 {
		t.Error("Expected hook list")
	}
}
