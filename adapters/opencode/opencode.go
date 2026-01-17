// Package opencode provides the OpenCode adapter for ctxd.
//
// This adapter allows OpenCode to access ctxd memory through:
// 1. Environment variable injection (CTXD_CONTEXT)
// 2. MCP (Model Context Protocol) server mode
//
// Usage with ctx wrap:
//
//	ctx wrap opencode "your prompt here"
//
// Usage as MCP server (configure in opencode):
//
//	Add to opencode config:
//	{
//	  "mcp_servers": {
//	    "ctxd": {
//	      "command": "ctxd",
//	      "args": ["mcp"]
//	    }
//	  }
//	}
package opencode

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/opencode-ai/ctxd/internal/git"
	"github.com/opencode-ai/ctxd/internal/memory"
	"github.com/opencode-ai/ctxd/internal/session"
	"github.com/opencode-ai/ctxd/pkg/client"
)

// Adapter provides OpenCode integration with ctxd.
type Adapter struct {
	client    *client.Client
	sessionID string // Current session ID for incremental updates
}

// New creates a new OpenCode adapter.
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
		Tool: "opencode",
	}

	if repoInfo != nil && repoInfo.Remote != "" {
		req.Repo = repoInfo.Remote
	}

	return a.client.GetContext(req)
}

// GetSessionContext retrieves session context for the current directory.
func (a *Adapter) GetSessionContext() (*session.ContextResponse, error) {
	cwd, err := os.Getwd()
	if err != nil {
		return nil, err
	}

	repoInfo, _ := git.Detect(cwd)

	req := &session.ContextRequest{
		Tool:             "opencode",
		IncludeTask:      true,
		IncludeDecisions: true,
		IncludeLearnings: true,
		IncludeErrors:    true,
		MaxDecisions:     20,
		MaxLearnings:     50,
	}

	if repoInfo != nil && repoInfo.Remote != "" {
		req.Repo = repoInfo.Remote
	}

	return a.client.GetSessionContext(req)
}

// GetFullContext retrieves both memory context and session context.
// Returns a combined markdown string ready for injection.
func (a *Adapter) GetFullContext() (string, error) {
	var sb strings.Builder

	// Get memory context
	memCtx, err := a.GetContext()
	if err == nil && memCtx != nil && len(memCtx.Blocks) > 0 {
		sb.WriteString(a.FormatContextForPrompt(memCtx))
		sb.WriteString("\n\n")
	}

	// Get session context
	sessCtx, err := a.GetSessionContext()
	if err == nil && sessCtx != nil && sessCtx.ContextBlock != "" {
		sb.WriteString("<ctxd_session>\n")
		sb.WriteString(sessCtx.ContextBlock)
		sb.WriteString("</ctxd_session>")
	}

	return sb.String(), nil
}

// PushSession sends session updates to ctxd.
func (a *Adapter) PushSession(push *session.SessionPush) (*session.Session, error) {
	cwd, _ := os.Getwd()
	repoInfo, _ := git.Detect(cwd)

	// Set tool name
	push.Tool = "opencode"

	// Set repo if not already set
	if push.Repo == "" && repoInfo != nil && repoInfo.Remote != "" {
		push.Repo = repoInfo.Remote
	}

	// Set branch if not already set
	if push.Branch == "" && repoInfo != nil && repoInfo.Branch != "" {
		push.Branch = repoInfo.Branch
	}

	// Use existing session ID if we have one
	if push.SessionID == "" && a.sessionID != "" {
		push.SessionID = a.sessionID
	}

	sess, err := a.client.PushSession(push)
	if err != nil {
		return nil, err
	}

	// Store session ID for future updates
	a.sessionID = sess.ID

	return sess, nil
}

// RecordTask records the current task being worked on.
func (a *Adapter) RecordTask(description, status string, nextSteps []string) error {
	push := &session.SessionPush{
		Task: &session.Task{
			Description: description,
			Status:      status,
			NextSteps:   nextSteps,
		},
	}
	_, err := a.PushSession(push)
	return err
}

// RecordDecision records a decision made during the session.
func (a *Adapter) RecordDecision(what, why string, alternatives []string) error {
	push := &session.SessionPush{
		Decisions: []session.Decision{
			{
				What:         what,
				Why:          why,
				Alternatives: alternatives,
				Timestamp:    time.Now(),
			},
		},
	}
	_, err := a.PushSession(push)
	return err
}

// RecordLearning records something learned about the codebase.
func (a *Adapter) RecordLearning(category, content, file string) error {
	push := &session.SessionPush{
		Learnings: []session.Learning{
			{
				Category:  category,
				Content:   content,
				File:      file,
				Timestamp: time.Now(),
			},
		},
	}
	_, err := a.PushSession(push)
	return err
}

// RecordError records an error encountered during the session.
func (a *Adapter) RecordError(errMsg, context, resolution string) error {
	push := &session.SessionPush{
		Errors: []session.ErrorContext{
			{
				Error:      errMsg,
				Context:    context,
				Resolution: resolution,
				Timestamp:  time.Now(),
			},
		},
	}
	_, err := a.PushSession(push)
	return err
}

// EndSession marks the current session as completed.
func (a *Adapter) EndSession() error {
	if a.sessionID == "" {
		return nil // No active session
	}
	return a.client.EndSession(a.sessionID)
}

// FormatContextForPrompt formats the context response for injection into a prompt.
func (a *Adapter) FormatContextForPrompt(ctx *memory.ContextResponse) string {
	if ctx == nil || len(ctx.Blocks) == 0 {
		return ""
	}

	var sb strings.Builder
	sb.WriteString("<ctxd_context>\n")

	for _, block := range ctx.Blocks {
		sb.WriteString(fmt.Sprintf("## %s\n\n", block.Title))
		sb.WriteString(block.Content)
		sb.WriteString("\n\n")
	}

	sb.WriteString("</ctxd_context>")
	return sb.String()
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
		Source:  "opencode",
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
		Tool:      "opencode",
		Command:   command,
		Outcome:   outcome,
		RepoScope: repoScope,
	}

	return a.client.LogEvent(evt)
}

// MCPToolDefinition represents an MCP tool definition.
type MCPToolDefinition struct {
	Name        string                 `json:"name"`
	Description string                 `json:"description"`
	InputSchema map[string]interface{} `json:"inputSchema"`
}

// MCPTools returns the MCP tool definitions for ctxd.
func MCPTools() []MCPToolDefinition {
	return []MCPToolDefinition{
		{
			Name:        "ctxd_get_context",
			Description: "Retrieve stored context and memories for the current project. Returns user preferences, project conventions, known pitfalls, and other relevant context.",
			InputSchema: map[string]interface{}{
				"type":       "object",
				"properties": map[string]interface{}{},
				"required":   []string{},
			},
		},
		{
			Name:        "ctxd_get_session_context",
			Description: "Retrieve session context including current task, recent decisions, learnings, and errors from all AI tools working on this project.",
			InputSchema: map[string]interface{}{
				"type":       "object",
				"properties": map[string]interface{}{},
				"required":   []string{},
			},
		},
		{
			Name:        "ctxd_save_memory",
			Description: "Save a piece of information to memory for future reference. Use this to remember important facts, conventions, or decisions.",
			InputSchema: map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"content": map[string]interface{}{
						"type":        "string",
						"description": "The content to remember",
					},
					"type": map[string]interface{}{
						"type":        "string",
						"description": "Type of memory: preference, project, fact, rule, trap, snippet",
						"enum":        []string{"preference", "project", "fact", "rule", "trap", "snippet"},
					},
					"tags": map[string]interface{}{
						"type":        "array",
						"items":       map[string]interface{}{"type": "string"},
						"description": "Optional tags for categorization",
					},
				},
				"required": []string{"content", "type"},
			},
		},
		{
			Name:        "ctxd_record_task",
			Description: "Record the current task being worked on. This helps other AI tools understand what you're doing.",
			InputSchema: map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"description": map[string]interface{}{
						"type":        "string",
						"description": "Description of the task",
					},
					"status": map[string]interface{}{
						"type":        "string",
						"description": "Task status: in_progress, blocked, completed, abandoned",
						"enum":        []string{"in_progress", "blocked", "completed", "abandoned"},
					},
					"next_steps": map[string]interface{}{
						"type":        "array",
						"items":       map[string]interface{}{"type": "string"},
						"description": "Next steps to complete the task",
					},
				},
				"required": []string{"description", "status"},
			},
		},
		{
			Name:        "ctxd_record_decision",
			Description: "Record a decision made during the session. This helps maintain continuity across sessions and tools.",
			InputSchema: map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"what": map[string]interface{}{
						"type":        "string",
						"description": "What was decided",
					},
					"why": map[string]interface{}{
						"type":        "string",
						"description": "Why this decision was made",
					},
					"alternatives": map[string]interface{}{
						"type":        "array",
						"items":       map[string]interface{}{"type": "string"},
						"description": "Other options that were considered",
					},
				},
				"required": []string{"what"},
			},
		},
		{
			Name:        "ctxd_record_learning",
			Description: "Record something learned about the codebase. This knowledge persists across sessions.",
			InputSchema: map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"category": map[string]interface{}{
						"type":        "string",
						"description": "Category: architecture, pattern, gotcha, convention, dependency",
						"enum":        []string{"architecture", "pattern", "gotcha", "convention", "dependency"},
					},
					"content": map[string]interface{}{
						"type":        "string",
						"description": "What was learned",
					},
					"file": map[string]interface{}{
						"type":        "string",
						"description": "Related file path (optional)",
					},
				},
				"required": []string{"category", "content"},
			},
		},
		{
			Name:        "ctxd_search",
			Description: "Search through stored memories for specific information.",
			InputSchema: map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"query": map[string]interface{}{
						"type":        "string",
						"description": "Search query",
					},
				},
				"required": []string{"query"},
			},
		},
	}
}

// HandleMCPCall handles an MCP tool call.
func (a *Adapter) HandleMCPCall(toolName string, args map[string]interface{}) (interface{}, error) {
	switch toolName {
	case "ctxd_get_context":
		ctx, err := a.GetContext()
		if err != nil {
			return nil, err
		}
		return a.FormatContextForPrompt(ctx), nil

	case "ctxd_get_session_context":
		ctx, err := a.GetSessionContext()
		if err != nil {
			return nil, err
		}
		return ctx.ContextBlock, nil

	case "ctxd_save_memory":
		content, _ := args["content"].(string)
		memTypeStr, _ := args["type"].(string)
		tagsRaw, _ := args["tags"].([]interface{})

		var tags []string
		for _, t := range tagsRaw {
			if s, ok := t.(string); ok {
				tags = append(tags, s)
			}
		}

		if err := a.Suggest(content, memory.Type(memTypeStr), tags); err != nil {
			return nil, err
		}

		return map[string]string{
			"status":  "suggested",
			"message": "Memory suggestion submitted for approval. Run 'ctx pending' to review.",
		}, nil

	case "ctxd_record_task":
		description, _ := args["description"].(string)
		status, _ := args["status"].(string)
		nextStepsRaw, _ := args["next_steps"].([]interface{})

		var nextSteps []string
		for _, s := range nextStepsRaw {
			if str, ok := s.(string); ok {
				nextSteps = append(nextSteps, str)
			}
		}

		if err := a.RecordTask(description, status, nextSteps); err != nil {
			return nil, err
		}

		return map[string]string{
			"status":  "recorded",
			"message": "Task recorded successfully.",
		}, nil

	case "ctxd_record_decision":
		what, _ := args["what"].(string)
		why, _ := args["why"].(string)
		altsRaw, _ := args["alternatives"].([]interface{})

		var alternatives []string
		for _, a := range altsRaw {
			if str, ok := a.(string); ok {
				alternatives = append(alternatives, str)
			}
		}

		if err := a.RecordDecision(what, why, alternatives); err != nil {
			return nil, err
		}

		return map[string]string{
			"status":  "recorded",
			"message": "Decision recorded successfully.",
		}, nil

	case "ctxd_record_learning":
		category, _ := args["category"].(string)
		content, _ := args["content"].(string)
		file, _ := args["file"].(string)

		if err := a.RecordLearning(category, content, file); err != nil {
			return nil, err
		}

		return map[string]string{
			"status":  "recorded",
			"message": "Learning recorded successfully.",
		}, nil

	case "ctxd_search":
		query, _ := args["query"].(string)
		memories, err := a.client.SearchMemories(query, nil)
		if err != nil {
			return nil, err
		}

		var results []map[string]interface{}
		for _, m := range memories {
			results = append(results, map[string]interface{}{
				"id":      m.ID,
				"type":    m.Type,
				"content": m.Content,
				"tags":    m.Tags,
			})
		}

		return results, nil

	default:
		return nil, fmt.Errorf("unknown tool: %s", toolName)
	}
}

// MCPResponse represents an MCP response.
type MCPResponse struct {
	JSONRPC string      `json:"jsonrpc"`
	ID      interface{} `json:"id,omitempty"`
	Result  interface{} `json:"result,omitempty"`
	Error   *MCPError   `json:"error,omitempty"`
}

// MCPError represents an MCP error.
type MCPError struct {
	Code    int         `json:"code"`
	Message string      `json:"message"`
	Data    interface{} `json:"data,omitempty"`
}

// MCPRequest represents an MCP request.
type MCPRequest struct {
	JSONRPC string                 `json:"jsonrpc"`
	ID      interface{}            `json:"id"`
	Method  string                 `json:"method"`
	Params  map[string]interface{} `json:"params,omitempty"`
}

// HandleMCPRequest handles a raw MCP JSON-RPC request.
func (a *Adapter) HandleMCPRequest(reqJSON []byte) ([]byte, error) {
	var req MCPRequest
	if err := json.Unmarshal(reqJSON, &req); err != nil {
		return json.Marshal(MCPResponse{
			JSONRPC: "2.0",
			Error: &MCPError{
				Code:    -32700,
				Message: "Parse error",
			},
		})
	}

	var result interface{}
	var mcpErr *MCPError

	switch req.Method {
	case "initialize":
		result = map[string]interface{}{
			"protocolVersion": "2024-11-05",
			"capabilities": map[string]interface{}{
				"tools": map[string]interface{}{},
			},
			"serverInfo": map[string]interface{}{
				"name":    "ctxd",
				"version": "0.1.0",
			},
		}

	case "tools/list":
		result = map[string]interface{}{
			"tools": MCPTools(),
		}

	case "tools/call":
		name, _ := req.Params["name"].(string)
		args, _ := req.Params["arguments"].(map[string]interface{})

		callResult, err := a.HandleMCPCall(name, args)
		if err != nil {
			mcpErr = &MCPError{
				Code:    -32000,
				Message: err.Error(),
			}
		} else {
			// Format result as text content
			var content string
			switch v := callResult.(type) {
			case string:
				content = v
			default:
				jsonBytes, _ := json.MarshalIndent(v, "", "  ")
				content = string(jsonBytes)
			}

			result = map[string]interface{}{
				"content": []map[string]interface{}{
					{
						"type": "text",
						"text": content,
					},
				},
			}
		}

	case "notifications/initialized":
		// No response needed for notifications
		return nil, nil

	default:
		mcpErr = &MCPError{
			Code:    -32601,
			Message: "Method not found",
		}
	}

	resp := MCPResponse{
		JSONRPC: "2.0",
		ID:      req.ID,
	}

	if mcpErr != nil {
		resp.Error = mcpErr
	} else {
		resp.Result = result
	}

	return json.Marshal(resp)
}
