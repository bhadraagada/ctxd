package store

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/opencode-ai/ctxd/internal/memory"
)

func TestStore(t *testing.T) {
	// Create temp directory for test database
	tmpDir, err := os.MkdirTemp("", "ctxd-test-*")
	if err != nil {
		t.Fatalf("Failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	dbPath := filepath.Join(tmpDir, "test.db")

	// Create store
	store, err := New(dbPath)
	if err != nil {
		t.Fatalf("Failed to create store: %v", err)
	}
	defer store.Close()

	t.Run("CreateAndGetMemory", func(t *testing.T) {
		m := &memory.Memory{
			Scope:      "user:*",
			Type:       memory.TypePreference,
			Content:    "Always use TypeScript",
			Tags:       []string{"language", "preference"},
			Confidence: 1.0,
			Source:     "test",
		}

		if err := store.CreateMemory(m); err != nil {
			t.Fatalf("CreateMemory failed: %v", err)
		}

		if m.ID == "" {
			t.Error("Memory ID should be set after creation")
		}

		// Get the memory
		got, err := store.GetMemory(m.ID)
		if err != nil {
			t.Fatalf("GetMemory failed: %v", err)
		}

		if got.Content != m.Content {
			t.Errorf("Content = %q, want %q", got.Content, m.Content)
		}

		if got.Scope != m.Scope {
			t.Errorf("Scope = %q, want %q", got.Scope, m.Scope)
		}
	})

	t.Run("UpdateMemory", func(t *testing.T) {
		m := &memory.Memory{
			Scope:   "user:*",
			Type:    memory.TypePreference,
			Content: "Original content",
		}

		store.CreateMemory(m)

		m.Content = "Updated content"
		if err := store.UpdateMemory(m); err != nil {
			t.Fatalf("UpdateMemory failed: %v", err)
		}

		got, _ := store.GetMemory(m.ID)
		if got.Content != "Updated content" {
			t.Errorf("Content = %q, want 'Updated content'", got.Content)
		}
	})

	t.Run("DeleteMemory", func(t *testing.T) {
		m := &memory.Memory{
			Scope:   "user:*",
			Type:    memory.TypePreference,
			Content: "To be deleted",
		}

		store.CreateMemory(m)

		if err := store.DeleteMemory(m.ID); err != nil {
			t.Fatalf("DeleteMemory failed: %v", err)
		}

		_, err := store.GetMemory(m.ID)
		if err == nil {
			t.Error("GetMemory should fail after deletion")
		}
	})

	t.Run("ListMemories", func(t *testing.T) {
		// Create some memories with different scopes
		store.CreateMemory(&memory.Memory{
			Scope:   "repo:test123",
			Type:    memory.TypeProject,
			Content: "Project memory 1",
		})
		store.CreateMemory(&memory.Memory{
			Scope:   "repo:test123",
			Type:    memory.TypeProject,
			Content: "Project memory 2",
		})

		memories, err := store.ListMemories(ListMemoriesFilter{
			Scopes: []string{"repo:test123"},
		})
		if err != nil {
			t.Fatalf("ListMemories failed: %v", err)
		}

		if len(memories) < 2 {
			t.Errorf("Expected at least 2 memories, got %d", len(memories))
		}
	})

	t.Run("SearchMemories", func(t *testing.T) {
		store.CreateMemory(&memory.Memory{
			Scope:   "user:*",
			Type:    memory.TypeFact,
			Content: "The API uses REST endpoints",
		})

		memories, err := store.SearchMemories("REST", nil)
		if err != nil {
			t.Fatalf("SearchMemories failed: %v", err)
		}

		found := false
		for _, m := range memories {
			if m.Content == "The API uses REST endpoints" {
				found = true
				break
			}
		}

		if !found {
			t.Error("Search should find memory containing 'REST'")
		}
	})

	t.Run("Suggestions", func(t *testing.T) {
		sug := &memory.Suggestion{
			Scope:   "user:*",
			Type:    memory.TypePreference,
			Content: "Suggested memory",
			Source:  "test",
		}

		if err := store.CreateSuggestion(sug); err != nil {
			t.Fatalf("CreateSuggestion failed: %v", err)
		}

		// List pending
		suggestions, err := store.ListSuggestions("pending")
		if err != nil {
			t.Fatalf("ListSuggestions failed: %v", err)
		}

		found := false
		for _, s := range suggestions {
			if s.Content == "Suggested memory" {
				found = true
				break
			}
		}
		if !found {
			t.Error("Should find pending suggestion")
		}

		// Approve
		m, err := store.ApproveSuggestion(sug.ID)
		if err != nil {
			t.Fatalf("ApproveSuggestion failed: %v", err)
		}

		if m.Content != sug.Content {
			t.Errorf("Approved memory content = %q, want %q", m.Content, sug.Content)
		}
	})

	t.Run("ExpiredMemories", func(t *testing.T) {
		past := time.Now().Add(-time.Hour)
		m := &memory.Memory{
			Scope:     "user:*",
			Type:      memory.TypeSession,
			Content:   "Expired memory",
			ExpiresAt: &past,
		}

		store.CreateMemory(m)

		// List without expired
		memories, _ := store.ListMemories(ListMemoriesFilter{
			IncludeExpired: false,
		})

		for _, mem := range memories {
			if mem.Content == "Expired memory" {
				t.Error("Expired memory should not be included by default")
			}
		}

		// Clean expired
		count, err := store.CleanExpiredMemories()
		if err != nil {
			t.Fatalf("CleanExpiredMemories failed: %v", err)
		}

		if count < 1 {
			t.Error("Should have cleaned at least 1 expired memory")
		}
	})

	t.Run("Stats", func(t *testing.T) {
		stats, err := store.Stats()
		if err != nil {
			t.Fatalf("Stats failed: %v", err)
		}

		if _, ok := stats["memories"]; !ok {
			t.Error("Stats should include memories count")
		}
	})
}
