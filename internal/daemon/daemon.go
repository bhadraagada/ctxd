// Package daemon provides the HTTP server for ctxd.
package daemon

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/opencode-ai/ctxd/internal/config"
	"github.com/opencode-ai/ctxd/internal/embedding"
	"github.com/opencode-ai/ctxd/internal/git"
	"github.com/opencode-ai/ctxd/internal/memory"
	"github.com/opencode-ai/ctxd/internal/session"
	"github.com/opencode-ai/ctxd/internal/store"
)

// Daemon is the main HTTP server for ctxd.
type Daemon struct {
	cfg          *config.Config
	store        *store.Store
	sessionStore *session.SQLiteStore
	server       *http.Server
	logger       *log.Logger
}

// New creates a new Daemon.
func New(cfg *config.Config) (*Daemon, error) {
	// Ensure data directory exists
	if err := config.EnsureDirs(); err != nil {
		return nil, err
	}

	// Open the memory store
	st, err := store.New(cfg.Storage.DatabasePath)
	if err != nil {
		return nil, fmt.Errorf("failed to open store: %w", err)
	}

	// Open the session store
	sessionDBPath := filepath.Join(filepath.Dir(cfg.Storage.DatabasePath), "sessions.db")
	sessStore, err := session.NewSQLiteStore(sessionDBPath)
	if err != nil {
		st.Close()
		return nil, fmt.Errorf("failed to open session store: %w", err)
	}

	// Set up logging
	logFile, err := os.OpenFile(config.LogPath(), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0644)
	if err != nil {
		st.Close()
		sessStore.Close()
		return nil, fmt.Errorf("failed to open log file: %w", err)
	}

	logger := log.New(io.MultiWriter(os.Stdout, logFile), "[ctxd] ", log.LstdFlags|log.Lshortfile)

	d := &Daemon{
		cfg:          cfg,
		store:        st,
		sessionStore: sessStore,
		logger:       logger,
	}

	// Set up HTTP server
	mux := http.NewServeMux()
	d.registerRoutes(mux)

	d.server = &http.Server{
		Addr:         cfg.Address(),
		Handler:      d.loggingMiddleware(mux),
		ReadTimeout:  30 * time.Second,
		WriteTimeout: 30 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	return d, nil
}

// Run starts the daemon and blocks until shutdown.
func (d *Daemon) Run() error {
	// Write PID file
	if err := d.writePidFile(); err != nil {
		return err
	}
	defer d.removePidFile()

	// Handle shutdown signals
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)

	// Start server in goroutine
	errChan := make(chan error, 1)
	go func() {
		d.logger.Printf("Starting ctxd on %s", d.cfg.Address())
		if err := d.server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			errChan <- err
		}
	}()

	// Wait for shutdown signal or error
	select {
	case err := <-errChan:
		return err
	case <-stop:
		d.logger.Println("Shutting down...")
	}

	// Graceful shutdown
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := d.server.Shutdown(ctx); err != nil {
		return fmt.Errorf("failed to shutdown: %w", err)
	}

	d.store.Close()
	d.sessionStore.Close()
	d.logger.Println("Daemon stopped")
	return nil
}

// registerRoutes sets up all HTTP routes.
func (d *Daemon) registerRoutes(mux *http.ServeMux) {
	// Health check
	mux.HandleFunc("GET /health", d.handleHealth)
	mux.HandleFunc("GET /v1/health", d.handleHealth)

	// Context retrieval
	mux.HandleFunc("GET /v1/context", d.handleGetContext)

	// Memory CRUD
	mux.HandleFunc("GET /v1/memory", d.handleListMemory)
	mux.HandleFunc("POST /v1/memory", d.handleCreateMemory)
	mux.HandleFunc("GET /v1/memory/{id}", d.handleGetMemory)
	mux.HandleFunc("PUT /v1/memory/{id}", d.handleUpdateMemory)
	mux.HandleFunc("DELETE /v1/memory/{id}", d.handleDeleteMemory)

	// Search
	mux.HandleFunc("GET /v1/memory/search", d.handleSearchMemory)
	mux.HandleFunc("GET /v1/memory/semantic", d.handleSemanticSearch)

	// Suggestions
	mux.HandleFunc("POST /v1/memory/suggest", d.handleCreateSuggestion)
	mux.HandleFunc("GET /v1/suggestions", d.handleListSuggestions)
	mux.HandleFunc("GET /v1/suggestions/{id}", d.handleGetSuggestion)
	mux.HandleFunc("POST /v1/suggestions/{id}/approve", d.handleApproveSuggestion)
	mux.HandleFunc("POST /v1/suggestions/{id}/reject", d.handleRejectSuggestion)

	// Events
	mux.HandleFunc("POST /v1/events", d.handleCreateEvent)

	// Stats
	mux.HandleFunc("GET /v1/stats", d.handleStats)

	// Session API - the core of ctxd
	mux.HandleFunc("POST /v1/session/push", d.handleSessionPush)
	mux.HandleFunc("GET /v1/session/context", d.handleSessionContext)
	mux.HandleFunc("GET /v1/session/stream", d.handleSessionStream)
	mux.HandleFunc("GET /v1/session", d.handleListSessions)
	mux.HandleFunc("GET /v1/session/{id}", d.handleGetSession)
	mux.HandleFunc("POST /v1/session/{id}/end", d.handleEndSession)

	// Hook API - for AI CLI tool integration
	mux.HandleFunc("GET /v1/hook/context", d.handleHookContext)
	mux.HandleFunc("POST /v1/hook/capture", d.handleHookCapture)
}

// Middleware

func (d *Daemon) loggingMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		next.ServeHTTP(w, r)
		d.logger.Printf("%s %s %s", r.Method, r.URL.Path, time.Since(start))
	})
}

// Handlers

func (d *Daemon) handleHealth(w http.ResponseWriter, r *http.Request) {
	stats, err := d.store.Stats()
	if err != nil {
		d.jsonError(w, "failed to get stats", http.StatusInternalServerError)
		return
	}

	d.jsonResponse(w, map[string]interface{}{
		"status":  "ok",
		"version": "0.1.0",
		"stats":   stats,
	})
}

func (d *Daemon) handleGetContext(w http.ResponseWriter, r *http.Request) {
	req := memory.ContextRequest{
		Repo:   r.URL.Query().Get("repo"),
		Tool:   r.URL.Query().Get("tool"),
		Task:   r.URL.Query().Get("task"),
		Branch: r.URL.Query().Get("branch"),
		Org:    r.URL.Query().Get("org"),
	}

	// Build scope list in merge order
	scopes := memory.MergeOrder(req)

	// Get memories for all scopes
	memories, err := d.store.GetContextMemories(scopes)
	if err != nil {
		d.jsonError(w, err.Error(), http.StatusInternalServerError)
		return
	}

	// Convert to context blocks
	blocks := memory.BlocksFromMemories(memories)

	resp := memory.ContextResponse{
		Blocks:    blocks,
		Scopes:    scopes,
		Timestamp: time.Now(),
	}

	d.jsonResponse(w, resp)
}

func (d *Daemon) handleListMemory(w http.ResponseWriter, r *http.Request) {
	filter := store.ListMemoriesFilter{
		Limit: 100,
	}

	if scope := r.URL.Query().Get("scope"); scope != "" {
		filter.Scopes = strings.Split(scope, ",")
	}

	if typeStr := r.URL.Query().Get("type"); typeStr != "" {
		for _, t := range strings.Split(typeStr, ",") {
			if memory.IsValidType(t) {
				filter.Types = append(filter.Types, memory.Type(t))
			}
		}
	}

	if limitStr := r.URL.Query().Get("limit"); limitStr != "" {
		if limit, err := strconv.Atoi(limitStr); err == nil && limit > 0 {
			filter.Limit = limit
		}
	}

	memories, err := d.store.ListMemories(filter)
	if err != nil {
		d.jsonError(w, err.Error(), http.StatusInternalServerError)
		return
	}

	d.jsonResponse(w, map[string]interface{}{
		"memories": memories,
		"count":    len(memories),
	})
}

func (d *Daemon) handleCreateMemory(w http.ResponseWriter, r *http.Request) {
	var m memory.Memory
	if err := json.NewDecoder(r.Body).Decode(&m); err != nil {
		d.jsonError(w, "invalid JSON: "+err.Error(), http.StatusBadRequest)
		return
	}

	if m.Scope == "" {
		d.jsonError(w, "scope is required", http.StatusBadRequest)
		return
	}

	if m.Type == "" {
		d.jsonError(w, "type is required", http.StatusBadRequest)
		return
	}

	if !memory.IsValidType(string(m.Type)) {
		d.jsonError(w, "invalid type: "+string(m.Type), http.StatusBadRequest)
		return
	}

	if m.Content == "" {
		d.jsonError(w, "content is required", http.StatusBadRequest)
		return
	}

	if m.Confidence == 0 {
		m.Confidence = 1.0
	}

	if err := d.store.CreateMemory(&m); err != nil {
		d.jsonError(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusCreated)
	d.jsonResponse(w, m)
}

func (d *Daemon) handleGetMemory(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if id == "" {
		d.jsonError(w, "id is required", http.StatusBadRequest)
		return
	}

	m, err := d.store.GetMemory(id)
	if err != nil {
		d.jsonError(w, err.Error(), http.StatusNotFound)
		return
	}

	d.jsonResponse(w, m)
}

func (d *Daemon) handleUpdateMemory(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if id == "" {
		d.jsonError(w, "id is required", http.StatusBadRequest)
		return
	}

	// Get existing memory
	existing, err := d.store.GetMemory(id)
	if err != nil {
		d.jsonError(w, err.Error(), http.StatusNotFound)
		return
	}

	// Decode updates
	var updates memory.Memory
	if err := json.NewDecoder(r.Body).Decode(&updates); err != nil {
		d.jsonError(w, "invalid JSON: "+err.Error(), http.StatusBadRequest)
		return
	}

	// Apply updates
	if updates.Content != "" {
		existing.Content = updates.Content
	}
	if updates.Type != "" {
		existing.Type = updates.Type
	}
	if updates.Scope != "" {
		existing.Scope = updates.Scope
	}
	if len(updates.Tags) > 0 {
		existing.Tags = updates.Tags
	}
	if updates.Confidence > 0 {
		existing.Confidence = updates.Confidence
	}

	if err := d.store.UpdateMemory(existing); err != nil {
		d.jsonError(w, err.Error(), http.StatusInternalServerError)
		return
	}

	d.jsonResponse(w, existing)
}

func (d *Daemon) handleDeleteMemory(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if id == "" {
		d.jsonError(w, "id is required", http.StatusBadRequest)
		return
	}

	if err := d.store.DeleteMemory(id); err != nil {
		d.jsonError(w, err.Error(), http.StatusNotFound)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (d *Daemon) handleSearchMemory(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query().Get("q")
	if query == "" {
		d.jsonError(w, "query parameter 'q' is required", http.StatusBadRequest)
		return
	}

	var scopes []string
	if scopeStr := r.URL.Query().Get("scope"); scopeStr != "" {
		scopes = strings.Split(scopeStr, ",")
	}

	memories, err := d.store.SearchMemories(query, scopes)
	if err != nil {
		d.jsonError(w, err.Error(), http.StatusInternalServerError)
		return
	}

	d.jsonResponse(w, map[string]interface{}{
		"memories": memories,
		"count":    len(memories),
		"query":    query,
	})
}

func (d *Daemon) handleSemanticSearch(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query().Get("q")
	if query == "" {
		d.jsonError(w, "query parameter 'q' is required", http.StatusBadRequest)
		return
	}

	limit := 10
	if limitStr := r.URL.Query().Get("limit"); limitStr != "" {
		if l, err := strconv.Atoi(limitStr); err == nil && l > 0 {
			limit = l
		}
	}

	var scopes []string
	if scopeStr := r.URL.Query().Get("scope"); scopeStr != "" {
		scopes = strings.Split(scopeStr, ",")
	}

	// Get all memories (optionally filtered by scope)
	filter := store.ListMemoriesFilter{
		Scopes: scopes,
		Limit:  1000, // Reasonable limit for semantic search
	}

	memories, err := d.store.ListMemories(filter)
	if err != nil {
		d.jsonError(w, err.Error(), http.StatusInternalServerError)
		return
	}

	if len(memories) == 0 {
		d.jsonResponse(w, map[string]interface{}{
			"memories": []memory.Memory{},
			"count":    0,
			"query":    query,
			"semantic": true,
		})
		return
	}

	// Build embedding index
	docs := make([]embedding.Document, len(memories))
	memoryMap := make(map[string]*memory.Memory)
	for i, m := range memories {
		docs[i] = embedding.Document{
			ID:      m.ID,
			Content: m.Content,
		}
		memCopy := m // Create copy to avoid pointer issues
		memoryMap[m.ID] = &memCopy
	}

	idx := embedding.BuildIndex(docs)

	// Perform semantic search
	results := idx.Search(query, limit)

	// Convert results back to memories with similarity scores
	type SemanticResult struct {
		memory.Memory
		Similarity float64 `json:"similarity"`
	}

	semanticResults := make([]SemanticResult, 0, len(results))
	for _, r := range results {
		if m, ok := memoryMap[r.ID]; ok {
			semanticResults = append(semanticResults, SemanticResult{
				Memory:     *m,
				Similarity: r.Similarity,
			})
		}
	}

	d.jsonResponse(w, map[string]interface{}{
		"memories": semanticResults,
		"count":    len(semanticResults),
		"query":    query,
		"semantic": true,
	})
}

func (d *Daemon) handleCreateSuggestion(w http.ResponseWriter, r *http.Request) {
	var sug memory.Suggestion
	if err := json.NewDecoder(r.Body).Decode(&sug); err != nil {
		d.jsonError(w, "invalid JSON: "+err.Error(), http.StatusBadRequest)
		return
	}

	if sug.Scope == "" {
		d.jsonError(w, "scope is required", http.StatusBadRequest)
		return
	}

	if sug.Type == "" {
		d.jsonError(w, "type is required", http.StatusBadRequest)
		return
	}

	if sug.Content == "" {
		d.jsonError(w, "content is required", http.StatusBadRequest)
		return
	}

	// Check if this type is auto-approved
	for _, t := range d.cfg.Security.AutoApproveTypes {
		if t == string(sug.Type) {
			// Auto-approve: create memory directly
			m := &memory.Memory{
				Scope:      sug.Scope,
				Type:       sug.Type,
				Content:    sug.Content,
				Tags:       sug.Tags,
				Source:     sug.Source,
				Confidence: 1.0,
			}
			if err := d.store.CreateMemory(m); err != nil {
				d.jsonError(w, err.Error(), http.StatusInternalServerError)
				return
			}
			w.WriteHeader(http.StatusCreated)
			d.jsonResponse(w, map[string]interface{}{
				"auto_approved": true,
				"memory":        m,
			})
			return
		}
	}

	// Create suggestion for approval
	if err := d.store.CreateSuggestion(&sug); err != nil {
		d.jsonError(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusCreated)
	d.jsonResponse(w, sug)
}

func (d *Daemon) handleListSuggestions(w http.ResponseWriter, r *http.Request) {
	status := r.URL.Query().Get("status")
	if status == "" {
		status = "pending"
	}

	suggestions, err := d.store.ListSuggestions(status)
	if err != nil {
		d.jsonError(w, err.Error(), http.StatusInternalServerError)
		return
	}

	d.jsonResponse(w, map[string]interface{}{
		"suggestions": suggestions,
		"count":       len(suggestions),
	})
}

func (d *Daemon) handleGetSuggestion(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	sug, err := d.store.GetSuggestion(id)
	if err != nil {
		d.jsonError(w, err.Error(), http.StatusNotFound)
		return
	}

	d.jsonResponse(w, sug)
}

func (d *Daemon) handleApproveSuggestion(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")

	m, err := d.store.ApproveSuggestion(id)
	if err != nil {
		d.jsonError(w, err.Error(), http.StatusBadRequest)
		return
	}

	d.jsonResponse(w, map[string]interface{}{
		"approved": true,
		"memory":   m,
	})
}

func (d *Daemon) handleRejectSuggestion(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")

	if err := d.store.UpdateSuggestionStatus(id, "rejected"); err != nil {
		d.jsonError(w, err.Error(), http.StatusBadRequest)
		return
	}

	d.jsonResponse(w, map[string]interface{}{
		"rejected": true,
	})
}

func (d *Daemon) handleCreateEvent(w http.ResponseWriter, r *http.Request) {
	var evt memory.Event
	if err := json.NewDecoder(r.Body).Decode(&evt); err != nil {
		d.jsonError(w, "invalid JSON: "+err.Error(), http.StatusBadRequest)
		return
	}

	if evt.Tool == "" {
		d.jsonError(w, "tool is required", http.StatusBadRequest)
		return
	}

	if err := d.store.CreateEvent(&evt); err != nil {
		d.jsonError(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusCreated)
	d.jsonResponse(w, evt)
}

func (d *Daemon) handleStats(w http.ResponseWriter, r *http.Request) {
	stats, err := d.store.Stats()
	if err != nil {
		d.jsonError(w, err.Error(), http.StatusInternalServerError)
		return
	}

	// Convert to interface map for combined output
	result := make(map[string]interface{})
	for k, v := range stats {
		result[k] = v
	}

	// Add session stats
	sessionStats, _ := d.sessionStore.Stats()
	for k, v := range sessionStats {
		result[k] = v
	}

	d.jsonResponse(w, result)
}

// Session handlers - the core of ctxd

// handleSessionPush receives session updates from AI tools.
// POST /v1/session/push
func (d *Daemon) handleSessionPush(w http.ResponseWriter, r *http.Request) {
	var push session.SessionPush
	if err := json.NewDecoder(r.Body).Decode(&push); err != nil {
		d.jsonError(w, "invalid JSON: "+err.Error(), http.StatusBadRequest)
		return
	}

	if push.Tool == "" {
		d.jsonError(w, "tool is required", http.StatusBadRequest)
		return
	}

	sess, err := d.sessionStore.Push(&push)
	if err != nil {
		d.jsonError(w, err.Error(), http.StatusInternalServerError)
		return
	}

	d.logger.Printf("Session push from %s: %s", push.Tool, sess.ID)

	w.WriteHeader(http.StatusOK)
	d.jsonResponse(w, map[string]interface{}{
		"session_id": sess.ID,
		"status":     sess.Status,
		"updated_at": sess.UpdatedAt,
	})
}

// handleSessionContext returns merged context for injection into AI tools.
// GET /v1/session/context?repo=...&tool=...
func (d *Daemon) handleSessionContext(w http.ResponseWriter, r *http.Request) {
	req := &session.ContextRequest{
		Tool:                r.URL.Query().Get("tool"),
		Repo:                r.URL.Query().Get("repo"),
		Branch:              r.URL.Query().Get("branch"),
		IncludeTask:         r.URL.Query().Get("include_task") != "false",
		IncludeDecisions:    r.URL.Query().Get("include_decisions") != "false",
		IncludeLearnings:    r.URL.Query().Get("include_learnings") != "false",
		IncludeErrors:       r.URL.Query().Get("include_errors") != "false",
		IncludeConversation: r.URL.Query().Get("include_conversation") == "true",
	}

	if maxMsgs := r.URL.Query().Get("max_messages"); maxMsgs != "" {
		if n, err := strconv.Atoi(maxMsgs); err == nil {
			req.MaxMessages = n
		}
	}

	if maxDec := r.URL.Query().Get("max_decisions"); maxDec != "" {
		if n, err := strconv.Atoi(maxDec); err == nil {
			req.MaxDecisions = n
		}
	}

	if maxLearn := r.URL.Query().Get("max_learnings"); maxLearn != "" {
		if n, err := strconv.Atoi(maxLearn); err == nil {
			req.MaxLearnings = n
		}
	}

	resp, err := d.sessionStore.GetContext(req)
	if err != nil {
		d.jsonError(w, err.Error(), http.StatusInternalServerError)
		return
	}

	d.jsonResponse(w, resp)
}

// handleSessionStream provides SSE for real-time session sync.
// GET /v1/session/stream?repo=...
func (d *Daemon) handleSessionStream(w http.ResponseWriter, r *http.Request) {
	repo := r.URL.Query().Get("repo")
	if repo == "" {
		d.jsonError(w, "repo is required", http.StatusBadRequest)
		return
	}

	// Set up SSE
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("Access-Control-Allow-Origin", "*")

	flusher, ok := w.(http.Flusher)
	if !ok {
		d.jsonError(w, "SSE not supported", http.StatusInternalServerError)
		return
	}

	// Subscribe to session updates
	ch := d.sessionStore.Subscribe(repo)
	defer d.sessionStore.Unsubscribe(repo, ch)

	d.logger.Printf("SSE client connected for repo: %s", repo)

	// Send initial keepalive
	fmt.Fprintf(w, ": connected\n\n")
	flusher.Flush()

	// Stream updates
	for {
		select {
		case <-r.Context().Done():
			d.logger.Printf("SSE client disconnected for repo: %s", repo)
			return
		case sess, ok := <-ch:
			if !ok {
				return
			}
			data, _ := json.Marshal(sess)
			fmt.Fprintf(w, "event: session\n")
			fmt.Fprintf(w, "data: %s\n\n", data)
			flusher.Flush()
		}
	}
}

// handleListSessions returns recent sessions.
// GET /v1/session?repo=...&tool=...&limit=...
func (d *Daemon) handleListSessions(w http.ResponseWriter, r *http.Request) {
	repo := r.URL.Query().Get("repo")
	tool := r.URL.Query().Get("tool")
	limit := 20

	if limitStr := r.URL.Query().Get("limit"); limitStr != "" {
		if n, err := strconv.Atoi(limitStr); err == nil && n > 0 {
			limit = n
		}
	}

	sessions := d.sessionStore.ListSessions(repo, tool, limit)

	d.jsonResponse(w, map[string]interface{}{
		"sessions": sessions,
		"count":    len(sessions),
	})
}

// handleGetSession returns a specific session.
// GET /v1/session/{id}
func (d *Daemon) handleGetSession(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if id == "" {
		d.jsonError(w, "session id is required", http.StatusBadRequest)
		return
	}

	sess := d.sessionStore.GetSession(id)
	if sess == nil {
		d.jsonError(w, "session not found", http.StatusNotFound)
		return
	}

	d.jsonResponse(w, sess)
}

// handleEndSession marks a session as completed.
// POST /v1/session/{id}/end
func (d *Daemon) handleEndSession(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if id == "" {
		d.jsonError(w, "session id is required", http.StatusBadRequest)
		return
	}

	if err := d.sessionStore.EndSession(id); err != nil {
		d.jsonError(w, err.Error(), http.StatusInternalServerError)
		return
	}

	d.logger.Printf("Session ended: %s", id)

	d.jsonResponse(w, map[string]interface{}{
		"ended":      true,
		"session_id": id,
	})
}

// Helper methods

func (d *Daemon) jsonResponse(w http.ResponseWriter, data interface{}) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(data)
}

func (d *Daemon) jsonError(w http.ResponseWriter, message string, status int) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(map[string]string{"error": message})
}

func (d *Daemon) writePidFile() error {
	pid := os.Getpid()
	return os.WriteFile(config.PidPath(), []byte(fmt.Sprintf("%d", pid)), 0644)
}

func (d *Daemon) removePidFile() {
	os.Remove(config.PidPath())
}

// ReadPid reads the PID from the PID file.
func ReadPid() (int, error) {
	data, err := os.ReadFile(config.PidPath())
	if err != nil {
		return 0, err
	}
	return strconv.Atoi(strings.TrimSpace(string(data)))
}

// IsRunning checks if the daemon is running.
func IsRunning() bool {
	// First, try to connect to the health endpoint
	cfg, err := config.Load()
	if err != nil {
		return false
	}

	client := &http.Client{Timeout: 2 * time.Second}
	resp, err := client.Get(cfg.BaseURL() + "/health")
	if err == nil {
		resp.Body.Close()
		return resp.StatusCode == http.StatusOK
	}

	// Fallback to PID file check
	pid, err := ReadPid()
	if err != nil {
		return false
	}

	// Check if process exists
	process, err := os.FindProcess(pid)
	if err != nil {
		return false
	}

	// On Unix, FindProcess always succeeds, so we need to send signal 0
	err = process.Signal(syscall.Signal(0))
	return err == nil
}

// Unused but available for git integration
var _ = git.Detect

// Hook handlers - for AI CLI tool integration

// handleHookContext returns formatted context for hook consumption.
// GET /v1/hook/context?repo=...&tool=...&format=...
func (d *Daemon) handleHookContext(w http.ResponseWriter, r *http.Request) {
	repo := r.URL.Query().Get("repo")
	tool := r.URL.Query().Get("tool")
	format := r.URL.Query().Get("format")
	if format == "" {
		format = "markdown"
	}

	// Get memory context
	req := memory.ContextRequest{
		Repo: repo,
		Tool: tool,
	}
	scopes := memory.MergeOrder(req)
	memories, err := d.store.GetContextMemories(scopes)
	if err != nil {
		d.jsonError(w, err.Error(), http.StatusInternalServerError)
		return
	}
	memBlocks := memory.BlocksFromMemories(memories)
	memCtx := &memory.ContextResponse{
		Blocks:    memBlocks,
		Scopes:    scopes,
		Timestamp: time.Now(),
	}

	// Get session context
	sessReq := &session.ContextRequest{
		Repo:             repo,
		Tool:             tool,
		IncludeTask:      true,
		IncludeDecisions: true,
		IncludeLearnings: true,
		IncludeErrors:    true,
	}
	sessCtx, _ := d.sessionStore.GetContext(sessReq)

	// Format the combined context
	var output string
	switch format {
	case "xml":
		output = formatHookContextXML(memCtx, sessCtx)
	case "json":
		// For JSON, return structured data
		w.Header().Set("Content-Type", "application/json")
		d.jsonResponse(w, map[string]interface{}{
			"memory_context":  memCtx,
			"session_context": sessCtx,
		})
		return
	default:
		output = formatHookContextMarkdown(memCtx, sessCtx)
	}

	// Return plain text for hook consumption
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Write([]byte(output))
}

// handleHookCapture captures context from AI tool hooks.
// POST /v1/hook/capture
func (d *Daemon) handleHookCapture(w http.ResponseWriter, r *http.Request) {
	var capture struct {
		Tool       string                 `json:"tool"`
		Repo       string                 `json:"repo"`
		Event      string                 `json:"event"` // pre_prompt, post_response, etc.
		Content    string                 `json:"content,omitempty"`
		Task       *session.Task          `json:"task,omitempty"`
		Decision   *session.Decision      `json:"decision,omitempty"`
		Learning   *session.Learning      `json:"learning,omitempty"`
		Error      *session.ErrorContext  `json:"error,omitempty"`
		Metadata   map[string]interface{} `json:"metadata,omitempty"`
	}

	if err := json.NewDecoder(r.Body).Decode(&capture); err != nil {
		d.jsonError(w, "invalid JSON: "+err.Error(), http.StatusBadRequest)
		return
	}

	if capture.Tool == "" {
		d.jsonError(w, "tool is required", http.StatusBadRequest)
		return
	}

	// Build session push from capture
	push := &session.SessionPush{
		Tool: capture.Tool,
		Repo: capture.Repo,
	}

	if capture.Task != nil {
		push.Task = capture.Task
	}

	if capture.Decision != nil {
		push.Decisions = []session.Decision{*capture.Decision}
	}

	if capture.Learning != nil {
		push.Learnings = []session.Learning{*capture.Learning}
	}

	if capture.Error != nil {
		push.Errors = []session.ErrorContext{*capture.Error}
	}

	// Push to session store
	sess, err := d.sessionStore.Push(push)
	if err != nil {
		d.jsonError(w, err.Error(), http.StatusInternalServerError)
		return
	}

	d.logger.Printf("Hook capture from %s: event=%s session=%s", capture.Tool, capture.Event, sess.ID)

	d.jsonResponse(w, map[string]interface{}{
		"captured":   true,
		"session_id": sess.ID,
		"event":      capture.Event,
	})
}

// formatHookContextMarkdown formats context as markdown for hooks.
func formatHookContextMarkdown(memCtx *memory.ContextResponse, sessCtx *session.ContextResponse) string {
	var sb strings.Builder

	// Add memory context
	if memCtx != nil && len(memCtx.Blocks) > 0 {
		sb.WriteString("# Project Context\n\n")
		for _, block := range memCtx.Blocks {
			sb.WriteString(fmt.Sprintf("## %s\n\n", block.Title))
			sb.WriteString(block.Content)
			sb.WriteString("\n\n")
		}
	}

	// Add session context
	if sessCtx != nil && sessCtx.ContextBlock != "" {
		if sb.Len() > 0 {
			sb.WriteString("---\n\n")
		}
		sb.WriteString(sessCtx.ContextBlock)
	}

	return strings.TrimSpace(sb.String())
}

// formatHookContextXML formats context as XML for hooks.
func formatHookContextXML(memCtx *memory.ContextResponse, sessCtx *session.ContextResponse) string {
	var sb strings.Builder
	sb.WriteString("<ctxd-context>\n")

	// Add memory context
	if memCtx != nil && len(memCtx.Blocks) > 0 {
		sb.WriteString("  <project-context>\n")
		for _, block := range memCtx.Blocks {
			sb.WriteString(fmt.Sprintf("    <section title=\"%s\">\n", escapeXMLAttr(block.Title)))
			sb.WriteString("      ")
			sb.WriteString(escapeXMLContent(block.Content))
			sb.WriteString("\n    </section>\n")
		}
		sb.WriteString("  </project-context>\n")
	}

	// Add session context summary
	if sessCtx != nil {
		sb.WriteString("  <session-context>\n")
		if sessCtx.CurrentTask != nil {
			sb.WriteString(fmt.Sprintf("    <task status=\"%s\">%s</task>\n",
				sessCtx.CurrentTask.Status,
				escapeXMLContent(sessCtx.CurrentTask.Description)))
		}
		if len(sessCtx.KeyDecisions) > 0 {
			sb.WriteString("    <decisions>\n")
			for _, d := range sessCtx.KeyDecisions {
				sb.WriteString(fmt.Sprintf("      <decision>%s</decision>\n", escapeXMLContent(d.What)))
			}
			sb.WriteString("    </decisions>\n")
		}
		if len(sessCtx.OpenErrors) > 0 {
			sb.WriteString("    <errors>\n")
			for _, e := range sessCtx.OpenErrors {
				sb.WriteString(fmt.Sprintf("      <error>%s</error>\n", escapeXMLContent(e.Error)))
			}
			sb.WriteString("    </errors>\n")
		}
		sb.WriteString("  </session-context>\n")
	}

	sb.WriteString("</ctxd-context>")
	return sb.String()
}

func escapeXMLAttr(s string) string {
	s = strings.ReplaceAll(s, "&", "&amp;")
	s = strings.ReplaceAll(s, "<", "&lt;")
	s = strings.ReplaceAll(s, ">", "&gt;")
	s = strings.ReplaceAll(s, "\"", "&quot;")
	return s
}

func escapeXMLContent(s string) string {
	s = strings.ReplaceAll(s, "&", "&amp;")
	s = strings.ReplaceAll(s, "<", "&lt;")
	s = strings.ReplaceAll(s, ">", "&gt;")
	return s
}
