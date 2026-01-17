package daemon

import (
	"bytes"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/opencode-ai/ctxd/internal/config"
	"github.com/opencode-ai/ctxd/internal/memory"
	"github.com/opencode-ai/ctxd/internal/session"
	"github.com/opencode-ai/ctxd/internal/store"
)

// testDaemon creates a daemon with a temporary database for testing.
func testDaemon(t *testing.T) (*Daemon, func()) {
	t.Helper()

	tmpDir, err := os.MkdirTemp("", "ctxd-daemon-test-*")
	if err != nil {
		t.Fatalf("Failed to create temp dir: %v", err)
	}

	cfg := &config.Config{
		Server: config.ServerConfig{
			Port: 0, // Not used in tests
			Host: "127.0.0.1",
		},
		Storage: config.StorageConfig{
			DatabasePath: filepath.Join(tmpDir, "test.db"),
		},
		Security: config.SecurityConfig{
			AutoApproveTypes: []string{},
		},
	}

	st, err := store.New(cfg.Storage.DatabasePath)
	if err != nil {
		os.RemoveAll(tmpDir)
		t.Fatalf("Failed to create store: %v", err)
	}

	sessStore, err := session.NewSQLiteStore(filepath.Join(tmpDir, "sessions.db"))
	if err != nil {
		st.Close()
		os.RemoveAll(tmpDir)
		t.Fatalf("Failed to create session store: %v", err)
	}

	d := &Daemon{
		cfg:          cfg,
		store:        st,
		sessionStore: sessStore,
	}

	cleanup := func() {
		st.Close()
		sessStore.Close()
		os.RemoveAll(tmpDir)
	}

	return d, cleanup
}

func TestHealthHandler(t *testing.T) {
	d, cleanup := testDaemon(t)
	defer cleanup()

	req := httptest.NewRequest("GET", "/health", nil)
	w := httptest.NewRecorder()

	d.handleHealth(w, req)

	resp := w.Result()
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Errorf("Expected status 200, got %d", resp.StatusCode)
	}

	var result map[string]interface{}
	json.NewDecoder(resp.Body).Decode(&result)

	if result["status"] != "ok" {
		t.Errorf("Expected status 'ok', got %v", result["status"])
	}

	if result["version"] != "0.1.0" {
		t.Errorf("Expected version '0.1.0', got %v", result["version"])
	}
}

func TestCreateMemoryHandler(t *testing.T) {
	d, cleanup := testDaemon(t)
	defer cleanup()

	m := memory.Memory{
		Scope:      "user:*",
		Type:       memory.TypePreference,
		Content:    "Test memory content",
		Confidence: 1.0,
	}

	body, _ := json.Marshal(m)
	req := httptest.NewRequest("POST", "/v1/memory", bytes.NewReader(body))
	w := httptest.NewRecorder()

	d.handleCreateMemory(w, req)

	resp := w.Result()
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusCreated {
		bodyBytes, _ := io.ReadAll(resp.Body)
		t.Errorf("Expected status 201, got %d: %s", resp.StatusCode, string(bodyBytes))
		return
	}

	var created memory.Memory
	json.NewDecoder(resp.Body).Decode(&created)

	if created.ID == "" {
		t.Error("Expected ID to be set")
	}

	if created.Content != m.Content {
		t.Errorf("Expected content %q, got %q", m.Content, created.Content)
	}
}

func TestCreateMemoryValidation(t *testing.T) {
	d, cleanup := testDaemon(t)
	defer cleanup()

	tests := []struct {
		name    string
		memory  memory.Memory
		wantErr string
	}{
		{
			name:    "missing scope",
			memory:  memory.Memory{Type: memory.TypePreference, Content: "test"},
			wantErr: "scope is required",
		},
		{
			name:    "missing type",
			memory:  memory.Memory{Scope: "user:*", Content: "test"},
			wantErr: "type is required",
		},
		{
			name:    "missing content",
			memory:  memory.Memory{Scope: "user:*", Type: memory.TypePreference},
			wantErr: "content is required",
		},
		{
			name:    "invalid type",
			memory:  memory.Memory{Scope: "user:*", Type: "invalid", Content: "test"},
			wantErr: "invalid type",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			body, _ := json.Marshal(tt.memory)
			req := httptest.NewRequest("POST", "/v1/memory", bytes.NewReader(body))
			w := httptest.NewRecorder()

			d.handleCreateMemory(w, req)

			resp := w.Result()
			defer resp.Body.Close()

			if resp.StatusCode != http.StatusBadRequest {
				t.Errorf("Expected status 400, got %d", resp.StatusCode)
			}

			var errResp struct {
				Error string `json:"error"`
			}
			json.NewDecoder(resp.Body).Decode(&errResp)

			if errResp.Error == "" {
				t.Error("Expected error message")
			}
		})
	}
}

func TestListMemoryHandler(t *testing.T) {
	d, cleanup := testDaemon(t)
	defer cleanup()

	// Create some memories
	for i := 0; i < 3; i++ {
		d.store.CreateMemory(&memory.Memory{
			Scope:   "user:*",
			Type:    memory.TypePreference,
			Content: "Test memory",
		})
	}

	req := httptest.NewRequest("GET", "/v1/memory", nil)
	w := httptest.NewRecorder()

	d.handleListMemory(w, req)

	resp := w.Result()
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Errorf("Expected status 200, got %d", resp.StatusCode)
	}

	var result struct {
		Memories []memory.Memory `json:"memories"`
		Count    int             `json:"count"`
	}
	json.NewDecoder(resp.Body).Decode(&result)

	if result.Count < 3 {
		t.Errorf("Expected at least 3 memories, got %d", result.Count)
	}
}

func TestListMemoryWithFilters(t *testing.T) {
	d, cleanup := testDaemon(t)
	defer cleanup()

	// Create memories with different scopes
	d.store.CreateMemory(&memory.Memory{
		Scope:   "user:*",
		Type:    memory.TypePreference,
		Content: "User preference",
	})
	d.store.CreateMemory(&memory.Memory{
		Scope:   "repo:github.com/test/repo",
		Type:    memory.TypeProject,
		Content: "Project memory",
	})

	// Filter by scope
	req := httptest.NewRequest("GET", "/v1/memory?scope=user:*", nil)
	w := httptest.NewRecorder()

	d.handleListMemory(w, req)

	resp := w.Result()
	defer resp.Body.Close()

	var result struct {
		Memories []memory.Memory `json:"memories"`
		Count    int             `json:"count"`
	}
	json.NewDecoder(resp.Body).Decode(&result)

	for _, m := range result.Memories {
		if m.Scope != "user:*" {
			t.Errorf("Expected scope user:*, got %s", m.Scope)
		}
	}
}

func TestGetMemoryHandler(t *testing.T) {
	d, cleanup := testDaemon(t)
	defer cleanup()

	// Create a memory
	m := &memory.Memory{
		Scope:   "user:*",
		Type:    memory.TypePreference,
		Content: "Test content",
	}
	d.store.CreateMemory(m)

	// Use httptest.Server to get proper routing with path values
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/memory/{id}", d.handleGetMemory)

	server := httptest.NewServer(mux)
	defer server.Close()

	resp, err := http.Get(server.URL + "/v1/memory/" + m.ID)
	if err != nil {
		t.Fatalf("Request failed: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Errorf("Expected status 200, got %d", resp.StatusCode)
	}

	var got memory.Memory
	json.NewDecoder(resp.Body).Decode(&got)

	if got.ID != m.ID {
		t.Errorf("Expected ID %s, got %s", m.ID, got.ID)
	}
}

func TestDeleteMemoryHandler(t *testing.T) {
	d, cleanup := testDaemon(t)
	defer cleanup()

	// Create a memory
	m := &memory.Memory{
		Scope:   "user:*",
		Type:    memory.TypePreference,
		Content: "To be deleted",
	}
	d.store.CreateMemory(m)

	// Set up server with routing
	mux := http.NewServeMux()
	mux.HandleFunc("DELETE /v1/memory/{id}", d.handleDeleteMemory)

	server := httptest.NewServer(mux)
	defer server.Close()

	req, _ := http.NewRequest("DELETE", server.URL+"/v1/memory/"+m.ID, nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("Request failed: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusNoContent {
		t.Errorf("Expected status 204, got %d", resp.StatusCode)
	}

	// Verify deletion
	_, err = d.store.GetMemory(m.ID)
	if err == nil {
		t.Error("Memory should be deleted")
	}
}

func TestSearchMemoryHandler(t *testing.T) {
	d, cleanup := testDaemon(t)
	defer cleanup()

	// Create memories
	d.store.CreateMemory(&memory.Memory{
		Scope:   "user:*",
		Type:    memory.TypeFact,
		Content: "The API uses REST endpoints",
	})
	d.store.CreateMemory(&memory.Memory{
		Scope:   "user:*",
		Type:    memory.TypeFact,
		Content: "GraphQL is also supported",
	})

	req := httptest.NewRequest("GET", "/v1/memory/search?q=REST", nil)
	w := httptest.NewRecorder()

	d.handleSearchMemory(w, req)

	resp := w.Result()
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Errorf("Expected status 200, got %d", resp.StatusCode)
	}

	var result struct {
		Memories []memory.Memory `json:"memories"`
		Count    int             `json:"count"`
		Query    string          `json:"query"`
	}
	json.NewDecoder(resp.Body).Decode(&result)

	if result.Query != "REST" {
		t.Errorf("Expected query 'REST', got %s", result.Query)
	}

	found := false
	for _, m := range result.Memories {
		if m.Content == "The API uses REST endpoints" {
			found = true
			break
		}
	}

	if !found {
		t.Error("Expected to find memory containing 'REST'")
	}
}

func TestSearchMemoryMissingQuery(t *testing.T) {
	d, cleanup := testDaemon(t)
	defer cleanup()

	req := httptest.NewRequest("GET", "/v1/memory/search", nil)
	w := httptest.NewRecorder()

	d.handleSearchMemory(w, req)

	resp := w.Result()
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("Expected status 400, got %d", resp.StatusCode)
	}
}

func TestSuggestionHandlers(t *testing.T) {
	d, cleanup := testDaemon(t)
	defer cleanup()

	// Create suggestion
	sug := memory.Suggestion{
		Scope:   "user:*",
		Type:    memory.TypePreference,
		Content: "Suggested preference",
		Source:  "test",
	}

	body, _ := json.Marshal(sug)
	req := httptest.NewRequest("POST", "/v1/memory/suggest", bytes.NewReader(body))
	w := httptest.NewRecorder()

	d.handleCreateSuggestion(w, req)

	resp := w.Result()
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusCreated {
		bodyBytes, _ := io.ReadAll(resp.Body)
		t.Errorf("Expected status 201, got %d: %s", resp.StatusCode, string(bodyBytes))
		return
	}

	var created memory.Suggestion
	json.NewDecoder(resp.Body).Decode(&created)

	if created.ID == "" {
		t.Error("Expected suggestion ID to be set")
	}

	// List pending suggestions
	req = httptest.NewRequest("GET", "/v1/suggestions?status=pending", nil)
	w = httptest.NewRecorder()

	d.handleListSuggestions(w, req)

	resp = w.Result()
	defer resp.Body.Close()

	var listResult struct {
		Suggestions []memory.Suggestion `json:"suggestions"`
		Count       int                 `json:"count"`
	}
	json.NewDecoder(resp.Body).Decode(&listResult)

	if listResult.Count < 1 {
		t.Error("Expected at least 1 pending suggestion")
	}

	// Approve suggestion
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1/suggestions/{id}/approve", d.handleApproveSuggestion)

	server := httptest.NewServer(mux)
	defer server.Close()

	req, _ = http.NewRequest("POST", server.URL+"/v1/suggestions/"+created.ID+"/approve", nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("Request failed: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		bodyBytes, _ := io.ReadAll(resp.Body)
		t.Errorf("Expected status 200, got %d: %s", resp.StatusCode, string(bodyBytes))
	}
}

func TestAutoApproveTypes(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "ctxd-daemon-test-*")
	if err != nil {
		t.Fatalf("Failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	cfg := &config.Config{
		Server: config.ServerConfig{
			Port: 0,
			Host: "127.0.0.1",
		},
		Storage: config.StorageConfig{
			DatabasePath: filepath.Join(tmpDir, "test.db"),
		},
		Security: config.SecurityConfig{
			AutoApproveTypes: []string{"session"}, // Auto-approve session type
		},
	}

	st, err := store.New(cfg.Storage.DatabasePath)
	if err != nil {
		t.Fatalf("Failed to create store: %v", err)
	}
	defer st.Close()

	d := &Daemon{
		cfg:   cfg,
		store: st,
	}

	// Create suggestion with auto-approve type
	sug := memory.Suggestion{
		Scope:   "user:*",
		Type:    memory.TypeSession,
		Content: "Session data",
		Source:  "test",
	}

	body, _ := json.Marshal(sug)
	req := httptest.NewRequest("POST", "/v1/memory/suggest", bytes.NewReader(body))
	w := httptest.NewRecorder()

	d.handleCreateSuggestion(w, req)

	resp := w.Result()
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusCreated {
		t.Errorf("Expected status 201, got %d", resp.StatusCode)
	}

	var result map[string]interface{}
	json.NewDecoder(resp.Body).Decode(&result)

	if result["auto_approved"] != true {
		t.Error("Expected auto_approved to be true")
	}
}

func TestGetContextHandler(t *testing.T) {
	d, cleanup := testDaemon(t)
	defer cleanup()

	// Create some memories in different scopes
	d.store.CreateMemory(&memory.Memory{
		Scope:   "user:*",
		Type:    memory.TypePreference,
		Content: "User preference",
	})
	d.store.CreateMemory(&memory.Memory{
		Scope:   "tool:opencode",
		Type:    memory.TypeProject,
		Content: "OpenCode specific",
	})

	req := httptest.NewRequest("GET", "/v1/context?tool=opencode", nil)
	w := httptest.NewRecorder()

	d.handleGetContext(w, req)

	resp := w.Result()
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Errorf("Expected status 200, got %d", resp.StatusCode)
	}

	var ctx memory.ContextResponse
	json.NewDecoder(resp.Body).Decode(&ctx)

	if len(ctx.Scopes) == 0 {
		t.Error("Expected scopes to be set")
	}

	if ctx.Timestamp.IsZero() {
		t.Error("Expected timestamp to be set")
	}
}

func TestEventHandler(t *testing.T) {
	d, cleanup := testDaemon(t)
	defer cleanup()

	evt := memory.Event{
		Tool:    "opencode",
		Command: "test command",
		Outcome: "success",
	}

	body, _ := json.Marshal(evt)
	req := httptest.NewRequest("POST", "/v1/events", bytes.NewReader(body))
	w := httptest.NewRecorder()

	d.handleCreateEvent(w, req)

	resp := w.Result()
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusCreated {
		bodyBytes, _ := io.ReadAll(resp.Body)
		t.Errorf("Expected status 201, got %d: %s", resp.StatusCode, string(bodyBytes))
	}
}

func TestEventHandlerMissingTool(t *testing.T) {
	d, cleanup := testDaemon(t)
	defer cleanup()

	evt := memory.Event{
		Command: "test command",
		Outcome: "success",
	}

	body, _ := json.Marshal(evt)
	req := httptest.NewRequest("POST", "/v1/events", bytes.NewReader(body))
	w := httptest.NewRecorder()

	d.handleCreateEvent(w, req)

	resp := w.Result()
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("Expected status 400, got %d", resp.StatusCode)
	}
}

func TestStatsHandler(t *testing.T) {
	d, cleanup := testDaemon(t)
	defer cleanup()

	// Create some data
	d.store.CreateMemory(&memory.Memory{
		Scope:   "user:*",
		Type:    memory.TypePreference,
		Content: "Test",
	})

	req := httptest.NewRequest("GET", "/v1/stats", nil)
	w := httptest.NewRecorder()

	d.handleStats(w, req)

	resp := w.Result()
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Errorf("Expected status 200, got %d", resp.StatusCode)
	}

	var stats map[string]interface{}
	json.NewDecoder(resp.Body).Decode(&stats)

	if _, ok := stats["memories"]; !ok {
		t.Error("Expected stats to include memories count")
	}
}

func TestUpdateMemoryHandler(t *testing.T) {
	d, cleanup := testDaemon(t)
	defer cleanup()

	// Create a memory
	m := &memory.Memory{
		Scope:   "user:*",
		Type:    memory.TypePreference,
		Content: "Original content",
	}
	d.store.CreateMemory(m)

	// Set up server with routing
	mux := http.NewServeMux()
	mux.HandleFunc("PUT /v1/memory/{id}", d.handleUpdateMemory)

	server := httptest.NewServer(mux)
	defer server.Close()

	// Update the memory
	update := memory.Memory{
		Content: "Updated content",
	}
	body, _ := json.Marshal(update)

	req, _ := http.NewRequest("PUT", server.URL+"/v1/memory/"+m.ID, bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("Request failed: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		bodyBytes, _ := io.ReadAll(resp.Body)
		t.Errorf("Expected status 200, got %d: %s", resp.StatusCode, string(bodyBytes))
		return
	}

	var updated memory.Memory
	json.NewDecoder(resp.Body).Decode(&updated)

	if updated.Content != "Updated content" {
		t.Errorf("Expected content 'Updated content', got %s", updated.Content)
	}
}

func TestLoggingMiddleware(t *testing.T) {
	d, cleanup := testDaemon(t)
	defer cleanup()

	// Create a logger for the daemon
	d.logger = log.New(io.Discard, "[test] ", log.LstdFlags)

	// Create a simple handler
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	// Wrap with logging middleware
	wrapped := d.loggingMiddleware(handler)

	req := httptest.NewRequest("GET", "/test", nil)
	w := httptest.NewRecorder()

	// This should not panic
	wrapped.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d", w.Code)
	}
}

func TestJSONHelpers(t *testing.T) {
	d, cleanup := testDaemon(t)
	defer cleanup()

	t.Run("jsonResponse", func(t *testing.T) {
		w := httptest.NewRecorder()
		d.jsonResponse(w, map[string]string{"key": "value"})

		if w.Header().Get("Content-Type") != "application/json" {
			t.Error("Expected Content-Type application/json")
		}

		var result map[string]string
		json.NewDecoder(w.Body).Decode(&result)
		if result["key"] != "value" {
			t.Error("Expected key=value")
		}
	})

	t.Run("jsonError", func(t *testing.T) {
		w := httptest.NewRecorder()
		d.jsonError(w, "test error", http.StatusBadRequest)

		if w.Code != http.StatusBadRequest {
			t.Errorf("Expected status 400, got %d", w.Code)
		}

		var result map[string]string
		json.NewDecoder(w.Body).Decode(&result)
		if result["error"] != "test error" {
			t.Error("Expected error message")
		}
	})
}

// Unused variable to ensure time is imported
var _ = time.Now
