// Package client provides a Go client for the ctxd API.
package client

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"

	"github.com/opencode-ai/ctxd/internal/memory"
	"github.com/opencode-ai/ctxd/internal/session"
)

// Client is a client for the ctxd API.
type Client struct {
	baseURL    string
	httpClient *http.Client
}

// New creates a new Client.
func New(baseURL string) *Client {
	return &Client{
		baseURL: baseURL,
		httpClient: &http.Client{
			Timeout: 30 * time.Second,
		},
	}
}

// DefaultClient returns a client configured for localhost:9851.
func DefaultClient() *Client {
	return New("http://127.0.0.1:9851")
}

// Health checks if the daemon is running and healthy.
func (c *Client) Health() (map[string]interface{}, error) {
	var result map[string]interface{}
	err := c.get("/health", &result)
	return result, err
}

// GetContext retrieves merged context for the given request.
func (c *Client) GetContext(req memory.ContextRequest) (*memory.ContextResponse, error) {
	url := "/v1/context?"
	if req.Repo != "" {
		url += "repo=" + req.Repo + "&"
	}
	if req.Tool != "" {
		url += "tool=" + req.Tool + "&"
	}
	if req.Task != "" {
		url += "task=" + req.Task + "&"
	}
	if req.Org != "" {
		url += "org=" + req.Org + "&"
	}

	var resp memory.ContextResponse
	err := c.get(url, &resp)
	return &resp, err
}

// ListMemories lists memories with optional filters.
func (c *Client) ListMemories(scope, memType string, limit int) ([]memory.Memory, error) {
	url := "/v1/memory?"
	if scope != "" {
		url += "scope=" + scope + "&"
	}
	if memType != "" {
		url += "type=" + memType + "&"
	}
	if limit > 0 {
		url += fmt.Sprintf("limit=%d&", limit)
	}

	var result struct {
		Memories []memory.Memory `json:"memories"`
	}
	err := c.get(url, &result)
	return result.Memories, err
}

// GetMemory retrieves a single memory by ID.
func (c *Client) GetMemory(id string) (*memory.Memory, error) {
	var m memory.Memory
	err := c.get("/v1/memory/"+id, &m)
	return &m, err
}

// CreateMemory creates a new memory.
func (c *Client) CreateMemory(m *memory.Memory) error {
	return c.post("/v1/memory", m, m)
}

// UpdateMemory updates an existing memory.
func (c *Client) UpdateMemory(m *memory.Memory) error {
	return c.put("/v1/memory/"+m.ID, m, m)
}

// DeleteMemory deletes a memory by ID.
func (c *Client) DeleteMemory(id string) error {
	return c.delete("/v1/memory/" + id)
}

// SearchMemories searches memories by content.
func (c *Client) SearchMemories(query string, scopes []string) ([]memory.Memory, error) {
	url := "/v1/memory/search?q=" + query
	for _, s := range scopes {
		url += "&scope=" + s
	}

	var result struct {
		Memories []memory.Memory `json:"memories"`
	}
	err := c.get(url, &result)
	return result.Memories, err
}

// Suggest creates a suggestion for approval.
func (c *Client) Suggest(sug *memory.Suggestion) error {
	return c.post("/v1/memory/suggest", sug, sug)
}

// ListSuggestions lists suggestions with the given status.
func (c *Client) ListSuggestions(status string) ([]memory.Suggestion, error) {
	url := "/v1/suggestions"
	if status != "" {
		url += "?status=" + status
	}

	var result struct {
		Suggestions []memory.Suggestion `json:"suggestions"`
	}
	err := c.get(url, &result)
	return result.Suggestions, err
}

// ApproveSuggestion approves a suggestion.
func (c *Client) ApproveSuggestion(id string) (*memory.Memory, error) {
	var result struct {
		Memory memory.Memory `json:"memory"`
	}
	err := c.post("/v1/suggestions/"+id+"/approve", nil, &result)
	return &result.Memory, err
}

// RejectSuggestion rejects a suggestion.
func (c *Client) RejectSuggestion(id string) error {
	return c.post("/v1/suggestions/"+id+"/reject", nil, nil)
}

// LogEvent logs a tool event.
func (c *Client) LogEvent(evt *memory.Event) error {
	return c.post("/v1/events", evt, evt)
}

// Session API methods

// PushSession creates or updates a session.
func (c *Client) PushSession(push *session.SessionPush) (*session.Session, error) {
	var sess session.Session
	err := c.post("/v1/session/push", push, &sess)
	return &sess, err
}

// GetSessionContext retrieves merged session context for a tool/repo.
func (c *Client) GetSessionContext(req *session.ContextRequest) (*session.ContextResponse, error) {
	params := url.Values{}
	if req.Repo != "" {
		params.Set("repo", req.Repo)
	}
	if req.Tool != "" {
		params.Set("tool", req.Tool)
	}
	if req.IncludeTask {
		params.Set("include_task", "true")
	}
	if req.IncludeConversation {
		params.Set("include_conversation", "true")
	}
	if req.IncludeDecisions {
		params.Set("include_decisions", "true")
	}
	if req.IncludeLearnings {
		params.Set("include_learnings", "true")
	}
	if req.IncludeErrors {
		params.Set("include_errors", "true")
	}
	if req.MaxMessages > 0 {
		params.Set("max_messages", fmt.Sprintf("%d", req.MaxMessages))
	}
	if req.MaxDecisions > 0 {
		params.Set("max_decisions", fmt.Sprintf("%d", req.MaxDecisions))
	}
	if req.MaxLearnings > 0 {
		params.Set("max_learnings", fmt.Sprintf("%d", req.MaxLearnings))
	}

	path := "/v1/session/context"
	if len(params) > 0 {
		path += "?" + params.Encode()
	}

	var resp session.ContextResponse
	err := c.get(path, &resp)
	return &resp, err
}

// ListSessions returns sessions optionally filtered by repo/tool.
func (c *Client) ListSessions(repo, tool string, limit int) ([]*session.Session, error) {
	params := url.Values{}
	if repo != "" {
		params.Set("repo", repo)
	}
	if tool != "" {
		params.Set("tool", tool)
	}
	if limit > 0 {
		params.Set("limit", fmt.Sprintf("%d", limit))
	}

	path := "/v1/session"
	if len(params) > 0 {
		path += "?" + params.Encode()
	}

	var result struct {
		Sessions []*session.Session `json:"sessions"`
	}
	err := c.get(path, &result)
	return result.Sessions, err
}

// GetSession retrieves a specific session by ID.
func (c *Client) GetSession(id string) (*session.Session, error) {
	var sess session.Session
	err := c.get("/v1/session/"+id, &sess)
	return &sess, err
}

// EndSession marks a session as completed.
func (c *Client) EndSession(id string) error {
	return c.post("/v1/session/"+id+"/end", nil, nil)
}

// Helper methods

func (c *Client) get(path string, result interface{}) error {
	resp, err := c.httpClient.Get(c.baseURL + path)
	if err != nil {
		return fmt.Errorf("request failed: %w", err)
	}
	defer resp.Body.Close()

	return c.handleResponse(resp, result)
}

func (c *Client) post(path string, body, result interface{}) error {
	var bodyReader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return err
		}
		bodyReader = bytes.NewReader(data)
	}

	resp, err := c.httpClient.Post(c.baseURL+path, "application/json", bodyReader)
	if err != nil {
		return fmt.Errorf("request failed: %w", err)
	}
	defer resp.Body.Close()

	return c.handleResponse(resp, result)
}

func (c *Client) put(path string, body, result interface{}) error {
	data, err := json.Marshal(body)
	if err != nil {
		return err
	}

	req, err := http.NewRequest("PUT", c.baseURL+path, bytes.NewReader(data))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("request failed: %w", err)
	}
	defer resp.Body.Close()

	return c.handleResponse(resp, result)
}

func (c *Client) delete(path string) error {
	req, err := http.NewRequest("DELETE", c.baseURL+path, nil)
	if err != nil {
		return err
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		return c.parseError(resp)
	}

	return nil
}

func (c *Client) handleResponse(resp *http.Response, result interface{}) error {
	if resp.StatusCode >= 400 {
		return c.parseError(resp)
	}

	if result != nil {
		return json.NewDecoder(resp.Body).Decode(result)
	}

	return nil
}

func (c *Client) parseError(resp *http.Response) error {
	body, _ := io.ReadAll(resp.Body)

	var errResp struct {
		Error string `json:"error"`
	}
	if json.Unmarshal(body, &errResp) == nil && errResp.Error != "" {
		return fmt.Errorf("%s", errResp.Error)
	}

	return fmt.Errorf("request failed with status %d: %s", resp.StatusCode, string(body))
}
