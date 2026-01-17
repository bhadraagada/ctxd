package client

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/opencode-ai/ctxd/internal/memory"
	"github.com/opencode-ai/ctxd/internal/session"
)

func TestNew(t *testing.T) {
	c := New("http://localhost:9851")

	if c.baseURL != "http://localhost:9851" {
		t.Errorf("Expected baseURL http://localhost:9851, got %s", c.baseURL)
	}

	if c.httpClient == nil {
		t.Error("Expected httpClient to be set")
	}
}

func TestDefaultClient(t *testing.T) {
	c := DefaultClient()

	if c.baseURL != "http://127.0.0.1:9851" {
		t.Errorf("Expected baseURL http://127.0.0.1:9851, got %s", c.baseURL)
	}
}

func TestHealth(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/health" {
			t.Errorf("Expected path /health, got %s", r.URL.Path)
		}
		if r.Method != "GET" {
			t.Errorf("Expected GET, got %s", r.Method)
		}

		json.NewEncoder(w).Encode(map[string]interface{}{
			"status":  "ok",
			"version": "0.1.0",
		})
	}))
	defer server.Close()

	c := New(server.URL)
	result, err := c.Health()

	if err != nil {
		t.Fatalf("Health failed: %v", err)
	}

	if result["status"] != "ok" {
		t.Errorf("Expected status 'ok', got %v", result["status"])
	}
}

func TestGetContext(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/context" {
			t.Errorf("Expected path /v1/context, got %s", r.URL.Path)
		}

		// Check query params
		if r.URL.Query().Get("repo") != "github.com/test/repo" {
			t.Errorf("Expected repo param, got %s", r.URL.Query().Get("repo"))
		}
		if r.URL.Query().Get("tool") != "opencode" {
			t.Errorf("Expected tool param, got %s", r.URL.Query().Get("tool"))
		}

		resp := memory.ContextResponse{
			Blocks: []memory.ContextBlock{
				{Title: "Test", Content: "Content"},
			},
			Scopes: []string{"user:*"},
		}
		json.NewEncoder(w).Encode(resp)
	}))
	defer server.Close()

	c := New(server.URL)
	ctx, err := c.GetContext(memory.ContextRequest{
		Repo: "github.com/test/repo",
		Tool: "opencode",
	})

	if err != nil {
		t.Fatalf("GetContext failed: %v", err)
	}

	if len(ctx.Blocks) != 1 {
		t.Errorf("Expected 1 block, got %d", len(ctx.Blocks))
	}

	if ctx.Blocks[0].Title != "Test" {
		t.Errorf("Expected title 'Test', got %s", ctx.Blocks[0].Title)
	}
}

func TestListMemories(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/memory" {
			t.Errorf("Expected path /v1/memory, got %s", r.URL.Path)
		}

		// Check filters
		if r.URL.Query().Get("scope") != "user:*" {
			t.Errorf("Expected scope param, got %s", r.URL.Query().Get("scope"))
		}

		json.NewEncoder(w).Encode(map[string]interface{}{
			"memories": []memory.Memory{
				{ID: "test-1", Scope: "user:*", Type: memory.TypePreference, Content: "Test"},
			},
		})
	}))
	defer server.Close()

	c := New(server.URL)
	memories, err := c.ListMemories("user:*", "", 0)

	if err != nil {
		t.Fatalf("ListMemories failed: %v", err)
	}

	if len(memories) != 1 {
		t.Errorf("Expected 1 memory, got %d", len(memories))
	}

	if memories[0].ID != "test-1" {
		t.Errorf("Expected ID 'test-1', got %s", memories[0].ID)
	}
}

func TestGetMemory(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/memory/test-id" {
			t.Errorf("Expected path /v1/memory/test-id, got %s", r.URL.Path)
		}

		json.NewEncoder(w).Encode(memory.Memory{
			ID:      "test-id",
			Scope:   "user:*",
			Type:    memory.TypePreference,
			Content: "Test content",
		})
	}))
	defer server.Close()

	c := New(server.URL)
	m, err := c.GetMemory("test-id")

	if err != nil {
		t.Fatalf("GetMemory failed: %v", err)
	}

	if m.ID != "test-id" {
		t.Errorf("Expected ID 'test-id', got %s", m.ID)
	}
}

func TestCreateMemory(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" {
			t.Errorf("Expected POST, got %s", r.Method)
		}
		if r.URL.Path != "/v1/memory" {
			t.Errorf("Expected path /v1/memory, got %s", r.URL.Path)
		}

		var m memory.Memory
		json.NewDecoder(r.Body).Decode(&m)

		m.ID = "new-id"
		w.WriteHeader(http.StatusCreated)
		json.NewEncoder(w).Encode(m)
	}))
	defer server.Close()

	c := New(server.URL)
	m := &memory.Memory{
		Scope:   "user:*",
		Type:    memory.TypePreference,
		Content: "New memory",
	}

	err := c.CreateMemory(m)

	if err != nil {
		t.Fatalf("CreateMemory failed: %v", err)
	}

	if m.ID != "new-id" {
		t.Errorf("Expected ID to be set, got %s", m.ID)
	}
}

func TestUpdateMemory(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "PUT" {
			t.Errorf("Expected PUT, got %s", r.Method)
		}
		if r.URL.Path != "/v1/memory/test-id" {
			t.Errorf("Expected path /v1/memory/test-id, got %s", r.URL.Path)
		}

		var m memory.Memory
		json.NewDecoder(r.Body).Decode(&m)
		json.NewEncoder(w).Encode(m)
	}))
	defer server.Close()

	c := New(server.URL)
	m := &memory.Memory{
		ID:      "test-id",
		Scope:   "user:*",
		Type:    memory.TypePreference,
		Content: "Updated content",
	}

	err := c.UpdateMemory(m)

	if err != nil {
		t.Fatalf("UpdateMemory failed: %v", err)
	}
}

func TestDeleteMemory(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "DELETE" {
			t.Errorf("Expected DELETE, got %s", r.Method)
		}
		if r.URL.Path != "/v1/memory/test-id" {
			t.Errorf("Expected path /v1/memory/test-id, got %s", r.URL.Path)
		}

		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()

	c := New(server.URL)
	err := c.DeleteMemory("test-id")

	if err != nil {
		t.Fatalf("DeleteMemory failed: %v", err)
	}
}

func TestSearchMemories(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/memory/search" {
			t.Errorf("Expected path /v1/memory/search, got %s", r.URL.Path)
		}

		// Query params are URL decoded by Go's server
		if r.URL.Query().Get("q") != "testquery" {
			t.Errorf("Expected query 'testquery', got %s", r.URL.Query().Get("q"))
		}

		json.NewEncoder(w).Encode(map[string]interface{}{
			"memories": []memory.Memory{
				{ID: "found-1", Content: "Found memory"},
			},
		})
	}))
	defer server.Close()

	c := New(server.URL)
	memories, err := c.SearchMemories("testquery", nil)

	if err != nil {
		t.Fatalf("SearchMemories failed: %v", err)
	}

	if len(memories) != 1 {
		t.Errorf("Expected 1 memory, got %d", len(memories))
	}
}

func TestSuggest(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" {
			t.Errorf("Expected POST, got %s", r.Method)
		}
		if r.URL.Path != "/v1/memory/suggest" {
			t.Errorf("Expected path /v1/memory/suggest, got %s", r.URL.Path)
		}

		var sug memory.Suggestion
		json.NewDecoder(r.Body).Decode(&sug)

		sug.ID = "sug-id"
		w.WriteHeader(http.StatusCreated)
		json.NewEncoder(w).Encode(sug)
	}))
	defer server.Close()

	c := New(server.URL)
	sug := &memory.Suggestion{
		Scope:   "user:*",
		Type:    memory.TypePreference,
		Content: "Suggested content",
		Source:  "test",
	}

	err := c.Suggest(sug)

	if err != nil {
		t.Fatalf("Suggest failed: %v", err)
	}

	if sug.ID != "sug-id" {
		t.Errorf("Expected ID to be set, got %s", sug.ID)
	}
}

func TestListSuggestions(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/suggestions" {
			t.Errorf("Expected path /v1/suggestions, got %s", r.URL.Path)
		}

		if r.URL.Query().Get("status") != "pending" {
			t.Errorf("Expected status 'pending', got %s", r.URL.Query().Get("status"))
		}

		json.NewEncoder(w).Encode(map[string]interface{}{
			"suggestions": []memory.Suggestion{
				{ID: "sug-1", Content: "Pending suggestion"},
			},
		})
	}))
	defer server.Close()

	c := New(server.URL)
	suggestions, err := c.ListSuggestions("pending")

	if err != nil {
		t.Fatalf("ListSuggestions failed: %v", err)
	}

	if len(suggestions) != 1 {
		t.Errorf("Expected 1 suggestion, got %d", len(suggestions))
	}
}

func TestApproveSuggestion(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" {
			t.Errorf("Expected POST, got %s", r.Method)
		}
		if r.URL.Path != "/v1/suggestions/sug-id/approve" {
			t.Errorf("Expected path /v1/suggestions/sug-id/approve, got %s", r.URL.Path)
		}

		json.NewEncoder(w).Encode(map[string]interface{}{
			"memory": memory.Memory{ID: "mem-id", Content: "Approved"},
		})
	}))
	defer server.Close()

	c := New(server.URL)
	m, err := c.ApproveSuggestion("sug-id")

	if err != nil {
		t.Fatalf("ApproveSuggestion failed: %v", err)
	}

	if m.ID != "mem-id" {
		t.Errorf("Expected memory ID 'mem-id', got %s", m.ID)
	}
}

func TestRejectSuggestion(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" {
			t.Errorf("Expected POST, got %s", r.Method)
		}
		if r.URL.Path != "/v1/suggestions/sug-id/reject" {
			t.Errorf("Expected path /v1/suggestions/sug-id/reject, got %s", r.URL.Path)
		}

		json.NewEncoder(w).Encode(map[string]interface{}{
			"rejected": true,
		})
	}))
	defer server.Close()

	c := New(server.URL)
	err := c.RejectSuggestion("sug-id")

	if err != nil {
		t.Fatalf("RejectSuggestion failed: %v", err)
	}
}

func TestLogEvent(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" {
			t.Errorf("Expected POST, got %s", r.Method)
		}
		if r.URL.Path != "/v1/events" {
			t.Errorf("Expected path /v1/events, got %s", r.URL.Path)
		}

		var evt memory.Event
		json.NewDecoder(r.Body).Decode(&evt)

		w.WriteHeader(http.StatusCreated)
		json.NewEncoder(w).Encode(evt)
	}))
	defer server.Close()

	c := New(server.URL)
	evt := &memory.Event{
		Tool:    "opencode",
		Command: "test",
		Outcome: "success",
	}

	err := c.LogEvent(evt)

	if err != nil {
		t.Fatalf("LogEvent failed: %v", err)
	}
}

func TestErrorHandling(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		json.NewEncoder(w).Encode(map[string]string{
			"error": "memory not found",
		})
	}))
	defer server.Close()

	c := New(server.URL)
	_, err := c.GetMemory("nonexistent")

	if err == nil {
		t.Error("Expected error for 404 response")
	}

	if err.Error() != "memory not found" {
		t.Errorf("Expected error 'memory not found', got %s", err.Error())
	}
}

func TestErrorHandlingWithoutJSON(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		w.Write([]byte("Internal Server Error"))
	}))
	defer server.Close()

	c := New(server.URL)
	_, err := c.GetMemory("test")

	if err == nil {
		t.Error("Expected error for 500 response")
	}
}

func TestConnectionError(t *testing.T) {
	c := New("http://localhost:99999") // Invalid port

	_, err := c.Health()

	if err == nil {
		t.Error("Expected connection error")
	}
}

// Session API tests

func TestPushSession(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" {
			t.Errorf("Expected POST, got %s", r.Method)
		}
		if r.URL.Path != "/v1/session/push" {
			t.Errorf("Expected path /v1/session/push, got %s", r.URL.Path)
		}

		var push session.SessionPush
		json.NewDecoder(r.Body).Decode(&push)

		sess := session.Session{
			ID:        "test-session-id",
			Tool:      push.Tool,
			Repo:      push.Repo,
			StartedAt: time.Now(),
			UpdatedAt: time.Now(),
			Status:    "active",
			Task:      push.Task,
		}

		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(sess)
	}))
	defer server.Close()

	c := New(server.URL)
	push := &session.SessionPush{
		Tool: "opencode",
		Repo: "github.com/test/repo",
		Task: &session.Task{
			Description: "Test task",
			Status:      "in_progress",
		},
	}

	sess, err := c.PushSession(push)

	if err != nil {
		t.Fatalf("PushSession failed: %v", err)
	}

	if sess.ID != "test-session-id" {
		t.Errorf("Expected session ID 'test-session-id', got %s", sess.ID)
	}

	if sess.Tool != "opencode" {
		t.Errorf("Expected tool 'opencode', got %s", sess.Tool)
	}
}

func TestGetSessionContext(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/session/context" {
			t.Errorf("Expected path /v1/session/context, got %s", r.URL.Path)
		}

		// Check query params
		if r.URL.Query().Get("repo") != "github.com/test/repo" {
			t.Errorf("Expected repo param, got %s", r.URL.Query().Get("repo"))
		}
		if r.URL.Query().Get("include_learnings") != "true" {
			t.Errorf("Expected include_learnings param, got %s", r.URL.Query().Get("include_learnings"))
		}

		resp := session.ContextResponse{
			CurrentTask: &session.Task{
				Description: "Current task",
				Status:      "in_progress",
			},
			Learnings: []session.Learning{
				{Category: "pattern", Content: "Test learning"},
			},
			ContextBlock: "# Session Context\n\n## Current Task\nCurrent task",
		}
		json.NewEncoder(w).Encode(resp)
	}))
	defer server.Close()

	c := New(server.URL)
	ctx, err := c.GetSessionContext(&session.ContextRequest{
		Repo:             "github.com/test/repo",
		IncludeLearnings: true,
	})

	if err != nil {
		t.Fatalf("GetSessionContext failed: %v", err)
	}

	if ctx.CurrentTask == nil {
		t.Error("Expected current task to be set")
	}

	if len(ctx.Learnings) != 1 {
		t.Errorf("Expected 1 learning, got %d", len(ctx.Learnings))
	}

	if ctx.ContextBlock == "" {
		t.Error("Expected context block to be set")
	}
}

func TestListSessions(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/session" {
			t.Errorf("Expected path /v1/session, got %s", r.URL.Path)
		}

		// Check filters
		if r.URL.Query().Get("tool") != "opencode" {
			t.Errorf("Expected tool param 'opencode', got %s", r.URL.Query().Get("tool"))
		}
		if r.URL.Query().Get("limit") != "10" {
			t.Errorf("Expected limit param '10', got %s", r.URL.Query().Get("limit"))
		}

		sessions := []*session.Session{
			{ID: "sess-1", Tool: "opencode", Status: "active"},
			{ID: "sess-2", Tool: "opencode", Status: "completed"},
		}
		json.NewEncoder(w).Encode(map[string]interface{}{
			"sessions": sessions,
		})
	}))
	defer server.Close()

	c := New(server.URL)
	sessions, err := c.ListSessions("", "opencode", 10)

	if err != nil {
		t.Fatalf("ListSessions failed: %v", err)
	}

	if len(sessions) != 2 {
		t.Errorf("Expected 2 sessions, got %d", len(sessions))
	}

	if sessions[0].ID != "sess-1" {
		t.Errorf("Expected session ID 'sess-1', got %s", sessions[0].ID)
	}
}

func TestGetSession(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/session/test-id" {
			t.Errorf("Expected path /v1/session/test-id, got %s", r.URL.Path)
		}

		sess := session.Session{
			ID:     "test-id",
			Tool:   "opencode",
			Repo:   "github.com/test/repo",
			Status: "active",
			Task: &session.Task{
				Description: "Test task",
				Status:      "in_progress",
			},
		}
		json.NewEncoder(w).Encode(sess)
	}))
	defer server.Close()

	c := New(server.URL)
	sess, err := c.GetSession("test-id")

	if err != nil {
		t.Fatalf("GetSession failed: %v", err)
	}

	if sess.ID != "test-id" {
		t.Errorf("Expected session ID 'test-id', got %s", sess.ID)
	}

	if sess.Task == nil {
		t.Error("Expected task to be set")
	}
}

func TestEndSession(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" {
			t.Errorf("Expected POST, got %s", r.Method)
		}
		if r.URL.Path != "/v1/session/test-id/end" {
			t.Errorf("Expected path /v1/session/test-id/end, got %s", r.URL.Path)
		}

		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(map[string]string{
			"status": "completed",
		})
	}))
	defer server.Close()

	c := New(server.URL)
	err := c.EndSession("test-id")

	if err != nil {
		t.Fatalf("EndSession failed: %v", err)
	}
}
