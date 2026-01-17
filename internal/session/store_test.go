package session

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestNewSQLiteStore(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "session-test-*")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tmpDir)

	dbPath := filepath.Join(tmpDir, "sessions.db")
	store, err := NewSQLiteStore(dbPath)
	if err != nil {
		t.Fatalf("Failed to create SQLite store: %v", err)
	}
	defer store.Close()

	if store.db == nil {
		t.Error("Database connection is nil")
	}
	if store.memory == nil {
		t.Error("Memory store is nil")
	}
}

func TestSQLiteStore_PushAndGet(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "session-test-*")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tmpDir)

	dbPath := filepath.Join(tmpDir, "sessions.db")
	store, err := NewSQLiteStore(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	// Push a session
	push := &SessionPush{
		Tool: "opencode",
		Repo: "github.com/test/repo",
		Task: &Task{
			Description: "Test task",
			Status:      "in_progress",
		},
		Learnings: []Learning{
			{Category: "architecture", Content: "Test learning"},
		},
	}

	session, err := store.Push(push)
	if err != nil {
		t.Fatalf("Push failed: %v", err)
	}

	// Wait for async persist
	time.Sleep(100 * time.Millisecond)

	// Get from memory
	retrieved := store.GetSession(session.ID)
	if retrieved == nil {
		t.Fatal("GetSession returned nil")
	}
	if retrieved.Tool != "opencode" {
		t.Errorf("Expected tool 'opencode', got '%s'", retrieved.Tool)
	}
	if retrieved.Task == nil || retrieved.Task.Description != "Test task" {
		t.Error("Task not retrieved correctly")
	}
}

func TestSQLiteStore_ListSessions(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "session-test-*")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tmpDir)

	dbPath := filepath.Join(tmpDir, "sessions.db")
	store, err := NewSQLiteStore(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	// Create sessions
	store.Push(&SessionPush{Tool: "opencode", Repo: "repo1"})
	store.Push(&SessionPush{Tool: "claude", Repo: "repo1"})
	store.Push(&SessionPush{Tool: "opencode", Repo: "repo2"})

	// List all
	all := store.ListSessions("", "", 10)
	if len(all) != 3 {
		t.Errorf("Expected 3 sessions, got %d", len(all))
	}

	// Filter by repo
	repo1 := store.ListSessions("repo1", "", 10)
	if len(repo1) != 2 {
		t.Errorf("Expected 2 sessions for repo1, got %d", len(repo1))
	}

	// Filter by tool
	opencode := store.ListSessions("", "opencode", 10)
	if len(opencode) != 2 {
		t.Errorf("Expected 2 opencode sessions, got %d", len(opencode))
	}
}

func TestSQLiteStore_GetContext(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "session-test-*")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tmpDir)

	dbPath := filepath.Join(tmpDir, "sessions.db")
	store, err := NewSQLiteStore(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	// Create session with data
	store.Push(&SessionPush{
		Tool: "opencode",
		Repo: "repo1",
		Task: &Task{Description: "Build feature", Status: "in_progress"},
		Learnings: []Learning{
			{Category: "pattern", Content: "Use interfaces"},
		},
		Decisions: []Decision{
			{What: "Use Go", Why: "Fast"},
		},
	})

	// Get context
	req := &ContextRequest{Repo: "repo1"}
	resp, err := store.GetContext(req)
	if err != nil {
		t.Fatalf("GetContext failed: %v", err)
	}

	if resp.CurrentTask == nil {
		t.Error("CurrentTask is nil")
	}
	if len(resp.Learnings) != 1 {
		t.Errorf("Expected 1 learning, got %d", len(resp.Learnings))
	}
	if len(resp.KeyDecisions) != 1 {
		t.Errorf("Expected 1 decision, got %d", len(resp.KeyDecisions))
	}
	if resp.ContextBlock == "" {
		t.Error("ContextBlock is empty")
	}
}

func TestSQLiteStore_EndSession(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "session-test-*")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tmpDir)

	dbPath := filepath.Join(tmpDir, "sessions.db")
	store, err := NewSQLiteStore(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	// Create session
	session, _ := store.Push(&SessionPush{
		Tool: "opencode",
		Repo: "repo1",
	})

	if session.Status != "active" {
		t.Errorf("Expected initial status 'active', got '%s'", session.Status)
	}

	// End session
	err = store.EndSession(session.ID)
	if err != nil {
		t.Fatalf("EndSession failed: %v", err)
	}

	// Wait for update
	time.Sleep(50 * time.Millisecond)

	// Check status changed
	retrieved := store.GetSession(session.ID)
	if retrieved.Status != "completed" {
		t.Errorf("Expected status 'completed', got '%s'", retrieved.Status)
	}
}

func TestSQLiteStore_Subscribe(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "session-test-*")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tmpDir)

	dbPath := filepath.Join(tmpDir, "sessions.db")
	store, err := NewSQLiteStore(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	// Subscribe
	ch := store.Subscribe("repo1")
	defer store.Unsubscribe("repo1", ch)

	// Push should notify
	go func() {
		time.Sleep(10 * time.Millisecond)
		store.Push(&SessionPush{Tool: "opencode", Repo: "repo1"})
	}()

	select {
	case session := <-ch:
		if session.Repo != "repo1" {
			t.Error("Received wrong session")
		}
	case <-time.After(100 * time.Millisecond):
		t.Error("Did not receive session update")
	}
}

func TestSQLiteStore_Stats(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "session-test-*")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tmpDir)

	dbPath := filepath.Join(tmpDir, "sessions.db")
	store, err := NewSQLiteStore(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	// Create sessions
	store.Push(&SessionPush{Tool: "opencode", Repo: "repo1"})
	store.Push(&SessionPush{Tool: "claude", Repo: "repo1"})

	// Wait for persist
	time.Sleep(100 * time.Millisecond)

	stats, err := store.Stats()
	if err != nil {
		t.Fatalf("Stats failed: %v", err)
	}

	if stats["total_sessions"] == nil {
		t.Error("total_sessions not in stats")
	}
	if stats["active_sessions"] == nil {
		t.Error("active_sessions not in stats")
	}
}

func TestSQLiteStore_Persistence(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "session-test-*")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tmpDir)

	dbPath := filepath.Join(tmpDir, "sessions.db")

	// Create store and add session
	store1, err := NewSQLiteStore(dbPath)
	if err != nil {
		t.Fatal(err)
	}

	session, _ := store1.Push(&SessionPush{
		Tool: "opencode",
		Repo: "repo1",
		Task: &Task{Description: "Persistent task", Status: "in_progress"},
	})

	// Wait for persist
	time.Sleep(100 * time.Millisecond)
	store1.Close()

	// Reopen store
	store2, err := NewSQLiteStore(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer store2.Close()

	// Session should be loaded
	retrieved := store2.GetSession(session.ID)
	if retrieved == nil {
		t.Fatal("Session not persisted")
	}
	if retrieved.Task == nil || retrieved.Task.Description != "Persistent task" {
		t.Error("Task not persisted correctly")
	}
}
