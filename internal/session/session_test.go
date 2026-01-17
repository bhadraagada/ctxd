package session

import (
	"testing"
	"time"
)

func TestNewStore(t *testing.T) {
	store := NewStore()
	if store == nil {
		t.Fatal("NewStore returned nil")
	}
	if store.sessions == nil {
		t.Error("sessions map not initialized")
	}
	if store.byRepo == nil {
		t.Error("byRepo map not initialized")
	}
	if store.byTool == nil {
		t.Error("byTool map not initialized")
	}
}

func TestStorePush_NewSession(t *testing.T) {
	store := NewStore()

	push := &SessionPush{
		Tool: "opencode",
		Repo: "github.com/test/repo",
		Task: &Task{
			Description: "Test task",
			Status:      "in_progress",
		},
	}

	session, err := store.Push(push)
	if err != nil {
		t.Fatalf("Push failed: %v", err)
	}

	if session.ID == "" {
		t.Error("Session ID not generated")
	}
	if session.Tool != "opencode" {
		t.Errorf("Expected tool 'opencode', got '%s'", session.Tool)
	}
	if session.Repo != "github.com/test/repo" {
		t.Errorf("Expected repo 'github.com/test/repo', got '%s'", session.Repo)
	}
	if session.Task == nil || session.Task.Description != "Test task" {
		t.Error("Task not set correctly")
	}
	if session.Status != "active" {
		t.Errorf("Expected status 'active', got '%s'", session.Status)
	}
}

func TestStorePush_UpdateSession(t *testing.T) {
	store := NewStore()

	// Create initial session
	push1 := &SessionPush{
		Tool: "opencode",
		Repo: "github.com/test/repo",
		Task: &Task{
			Description: "Initial task",
			Status:      "in_progress",
		},
	}
	session1, _ := store.Push(push1)

	// Update the session
	push2 := &SessionPush{
		SessionID: session1.ID,
		Tool:      "opencode",
		Learnings: []Learning{
			{Category: "architecture", Content: "Test learning"},
		},
	}
	session2, err := store.Push(push2)
	if err != nil {
		t.Fatalf("Push update failed: %v", err)
	}

	if session2.ID != session1.ID {
		t.Error("Session ID changed on update")
	}
	if len(session2.Learnings) != 1 {
		t.Errorf("Expected 1 learning, got %d", len(session2.Learnings))
	}
	if session2.Task == nil || session2.Task.Description != "Initial task" {
		t.Error("Task was lost on update")
	}
}

func TestStorePush_AppendMessages(t *testing.T) {
	store := NewStore()

	// Create session with initial message
	push1 := &SessionPush{
		Tool: "opencode",
		Messages: []Message{
			{Role: "user", Content: "Hello"},
		},
	}
	session1, _ := store.Push(push1)

	// Append more messages
	push2 := &SessionPush{
		SessionID: session1.ID,
		Tool:      "opencode",
		Messages: []Message{
			{Role: "assistant", Content: "Hi there"},
		},
	}
	session2, _ := store.Push(push2)

	if len(session2.Conversation) != 2 {
		t.Errorf("Expected 2 messages, got %d", len(session2.Conversation))
	}
}

func TestStorePush_FullConversationReplaces(t *testing.T) {
	store := NewStore()

	// Create session with messages
	push1 := &SessionPush{
		Tool: "opencode",
		Messages: []Message{
			{Role: "user", Content: "Hello"},
			{Role: "assistant", Content: "Hi"},
		},
	}
	session1, _ := store.Push(push1)

	// Replace with full conversation
	push2 := &SessionPush{
		SessionID: session1.ID,
		Tool:      "opencode",
		FullConversation: []Message{
			{Role: "user", Content: "New conversation"},
		},
	}
	session2, _ := store.Push(push2)

	if len(session2.Conversation) != 1 {
		t.Errorf("Expected 1 message after full replacement, got %d", len(session2.Conversation))
	}
	if session2.Conversation[0].Content != "New conversation" {
		t.Error("Full conversation replacement failed")
	}
}

func TestStoreGetSession(t *testing.T) {
	store := NewStore()

	push := &SessionPush{
		Tool: "opencode",
		Repo: "github.com/test/repo",
	}
	created, _ := store.Push(push)

	// Get existing session
	session := store.GetSession(created.ID)
	if session == nil {
		t.Fatal("GetSession returned nil for existing session")
	}
	if session.ID != created.ID {
		t.Error("GetSession returned wrong session")
	}

	// Get non-existing session
	session = store.GetSession("nonexistent")
	if session != nil {
		t.Error("GetSession should return nil for non-existing session")
	}
}

func TestStoreListSessions(t *testing.T) {
	store := NewStore()

	// Create sessions for different tools
	store.Push(&SessionPush{Tool: "opencode", Repo: "repo1"})
	store.Push(&SessionPush{Tool: "claude", Repo: "repo1"})
	store.Push(&SessionPush{Tool: "opencode", Repo: "repo2"})

	// List all
	all := store.ListSessions("", "", 10)
	if len(all) != 3 {
		t.Errorf("Expected 3 sessions, got %d", len(all))
	}

	// Filter by repo
	repo1Sessions := store.ListSessions("repo1", "", 10)
	if len(repo1Sessions) != 2 {
		t.Errorf("Expected 2 sessions for repo1, got %d", len(repo1Sessions))
	}

	// Filter by tool
	opencodeSessions := store.ListSessions("", "opencode", 10)
	if len(opencodeSessions) != 2 {
		t.Errorf("Expected 2 opencode sessions, got %d", len(opencodeSessions))
	}

	// Filter by repo AND tool
	repo1Opencode := store.ListSessions("repo1", "opencode", 10)
	if len(repo1Opencode) != 1 {
		t.Errorf("Expected 1 session for repo1+opencode, got %d", len(repo1Opencode))
	}

	// Test limit
	limited := store.ListSessions("", "", 2)
	if len(limited) != 2 {
		t.Errorf("Expected 2 sessions with limit, got %d", len(limited))
	}
}

func TestStoreGetContext(t *testing.T) {
	store := NewStore()

	// Create sessions with various data
	store.Push(&SessionPush{
		Tool: "opencode",
		Repo: "repo1",
		Task: &Task{
			Description: "Build feature X",
			Status:      "in_progress",
		},
		Learnings: []Learning{
			{Category: "architecture", Content: "Use dependency injection"},
		},
		Decisions: []Decision{
			{What: "Use SQLite", Why: "Simple and portable"},
		},
	})

	store.Push(&SessionPush{
		Tool: "claude",
		Repo: "repo1",
		Learnings: []Learning{
			{Category: "pattern", Content: "Repository pattern for data access"},
		},
		Errors: []ErrorContext{
			{Error: "Connection timeout", Resolution: ""},
		},
	})

	// Get context
	req := &ContextRequest{
		Repo: "repo1",
		Tool: "opencode",
	}
	resp, err := store.GetContext(req)
	if err != nil {
		t.Fatalf("GetContext failed: %v", err)
	}

	// Should merge learnings from all sessions
	if len(resp.Learnings) != 2 {
		t.Errorf("Expected 2 learnings, got %d", len(resp.Learnings))
	}

	// Should have decisions
	if len(resp.KeyDecisions) != 1 {
		t.Errorf("Expected 1 decision, got %d", len(resp.KeyDecisions))
	}

	// Should have open errors (unresolved)
	if len(resp.OpenErrors) != 1 {
		t.Errorf("Expected 1 open error, got %d", len(resp.OpenErrors))
	}

	// Should have context block
	if resp.ContextBlock == "" {
		t.Error("ContextBlock is empty")
	}
}

func TestStoreGetContext_NoSessions(t *testing.T) {
	store := NewStore()

	req := &ContextRequest{
		Repo: "nonexistent",
	}
	resp, err := store.GetContext(req)
	if err != nil {
		t.Fatalf("GetContext failed: %v", err)
	}

	if resp.ContextBlock == "" {
		t.Error("ContextBlock should have a message even with no sessions")
	}
}

func TestStoreGetContext_Limits(t *testing.T) {
	store := NewStore()

	// Create session with many learnings
	learnings := make([]Learning, 10)
	for i := 0; i < 10; i++ {
		learnings[i] = Learning{Category: "test", Content: "Learning " + string(rune('A'+i))}
	}

	store.Push(&SessionPush{
		Tool:      "opencode",
		Repo:      "repo1",
		Learnings: learnings,
	})

	// Request with limit
	req := &ContextRequest{
		Repo:         "repo1",
		MaxLearnings: 3,
	}
	resp, _ := store.GetContext(req)

	if len(resp.Learnings) != 3 {
		t.Errorf("Expected 3 learnings with limit, got %d", len(resp.Learnings))
	}
}

func TestStoreSubscribe(t *testing.T) {
	store := NewStore()

	// Subscribe to repo
	ch := store.Subscribe("repo1")
	if ch == nil {
		t.Fatal("Subscribe returned nil channel")
	}

	// Push should notify subscriber
	go func() {
		time.Sleep(10 * time.Millisecond)
		store.Push(&SessionPush{
			Tool: "opencode",
			Repo: "repo1",
		})
	}()

	select {
	case session := <-ch:
		if session.Repo != "repo1" {
			t.Error("Received wrong session")
		}
	case <-time.After(100 * time.Millisecond):
		t.Error("Did not receive session update")
	}

	// Unsubscribe
	store.Unsubscribe("repo1", ch)
}

func TestStoreSubscribe_DifferentRepo(t *testing.T) {
	store := NewStore()

	ch := store.Subscribe("repo1")

	// Push to different repo should not notify
	go func() {
		time.Sleep(10 * time.Millisecond)
		store.Push(&SessionPush{
			Tool: "opencode",
			Repo: "repo2",
		})
	}()

	select {
	case <-ch:
		t.Error("Should not receive update for different repo")
	case <-time.After(50 * time.Millisecond):
		// Expected - no update
	}

	store.Unsubscribe("repo1", ch)
}

func TestGenerateSessionID(t *testing.T) {
	id1 := generateSessionID("opencode", "repo1")
	time.Sleep(1 * time.Millisecond) // Ensure different timestamp
	id2 := generateSessionID("opencode", "repo1")

	// IDs should be different (include timestamp)
	if id1 == id2 {
		t.Error("Generated IDs should be unique")
	}

	// IDs should be 16 hex chars
	if len(id1) != 16 {
		t.Errorf("Expected ID length 16, got %d", len(id1))
	}
}

func TestBuildContextBlock(t *testing.T) {
	store := NewStore()

	resp := &ContextResponse{
		CurrentTask: &Task{
			Description: "Build feature",
			Status:      "in_progress",
			NextSteps:   []string{"Step 1", "Step 2"},
		},
		KeyDecisions: []Decision{
			{What: "Use Go", Why: "Fast and simple"},
		},
		Learnings: []Learning{
			{Category: "pattern", Content: "Use interfaces"},
		},
		OpenErrors: []ErrorContext{
			{Error: "Test error", Context: "During testing"},
		},
	}

	req := &ContextRequest{}
	block := store.buildContextBlock(resp, req)

	// Check block contains expected sections
	if block == "" {
		t.Fatal("Context block is empty")
	}

	expectedSections := []string{
		"# Session Context from ctxd",
		"## Current Task",
		"Build feature",
		"## Recent Decisions",
		"Use Go",
		"## What We've Learned",
		"[pattern] Use interfaces",
		"## Unresolved Issues",
		"Test error",
	}

	for _, expected := range expectedSections {
		if !contains(block, expected) {
			t.Errorf("Context block missing: %s", expected)
		}
	}
}

func contains(s, substr string) bool {
	return len(s) >= len(substr) && (s == substr || len(s) > 0 && containsAt(s, substr, 0))
}

func containsAt(s, substr string, start int) bool {
	for i := start; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}
