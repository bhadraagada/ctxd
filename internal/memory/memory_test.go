package memory

import (
	"testing"
)

func TestParseScope(t *testing.T) {
	tests := []struct {
		input    string
		wantType string
		wantVal  string
	}{
		{"user:*", "user", "*"},
		{"repo:abc123", "repo", "abc123"},
		{"tool:opencode", "tool", "opencode"},
		{"task:123", "task", "123"},
		{"org:mycompany", "org", "mycompany"},
		{"user", "user", "*"},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			scope := ParseScope(tt.input)
			if scope.Type != tt.wantType {
				t.Errorf("ParseScope(%q).Type = %q, want %q", tt.input, scope.Type, tt.wantType)
			}
			if scope.Value != tt.wantVal {
				t.Errorf("ParseScope(%q).Value = %q, want %q", tt.input, scope.Value, tt.wantVal)
			}
		})
	}
}

func TestScopeRepo(t *testing.T) {
	tests := []struct {
		remote string
	}{
		{"https://github.com/user/repo.git"},
		{"git@github.com:user/repo.git"},
		{"https://github.com/user/repo"},
		{"git@github.com:user/repo"},
	}

	// All these should produce the same scope
	var firstScope string
	for i, tt := range tests {
		scope := ScopeRepo(tt.remote)
		if i == 0 {
			firstScope = scope
		} else if scope != firstScope {
			t.Errorf("ScopeRepo(%q) = %q, want %q (same as first)", tt.remote, scope, firstScope)
		}
	}
}

func TestIsValidType(t *testing.T) {
	validTypes := []string{"preference", "project", "session", "snippet", "rule", "fact", "trap"}
	invalidTypes := []string{"invalid", "", "PREFERENCE", "other"}

	for _, typ := range validTypes {
		if !IsValidType(typ) {
			t.Errorf("IsValidType(%q) = false, want true", typ)
		}
	}

	for _, typ := range invalidTypes {
		if IsValidType(typ) {
			t.Errorf("IsValidType(%q) = true, want false", typ)
		}
	}
}

func TestMergeOrder(t *testing.T) {
	req := ContextRequest{
		Repo: "https://github.com/user/repo",
		Tool: "opencode",
		Task: "task-123",
		Org:  "myorg",
	}

	order := MergeOrder(req)

	// Should include all scopes in correct order
	if len(order) != 5 {
		t.Errorf("MergeOrder returned %d scopes, want 5", len(order))
	}

	// First should be user
	if order[0] != "user:*" {
		t.Errorf("First scope = %q, want user:*", order[0])
	}

	// Check that org comes before repo
	var orgIdx, repoIdx int
	for i, s := range order {
		scope := ParseScope(s)
		if scope.Type == "org" {
			orgIdx = i
		}
		if scope.Type == "repo" {
			repoIdx = i
		}
	}
	if orgIdx >= repoIdx {
		t.Errorf("org scope should come before repo scope")
	}
}

func TestGenerateID(t *testing.T) {
	id1 := GenerateID()
	id2 := GenerateID()

	if id1 == id2 {
		t.Error("GenerateID should produce unique IDs")
	}

	if len(id1) != 16 {
		t.Errorf("GenerateID length = %d, want 16", len(id1))
	}
}

func TestBlocksFromMemories(t *testing.T) {
	memories := []Memory{
		{Type: TypePreference, Content: "Use TypeScript"},
		{Type: TypeProject, Content: "This is a Go project"},
		{Type: TypeTrap, Content: "Don't use global state"},
	}

	blocks := BlocksFromMemories(memories)

	if len(blocks) != 3 {
		t.Errorf("BlocksFromMemories returned %d blocks, want 3", len(blocks))
	}

	// Check that preferences come first (lower priority number = earlier)
	if blocks[0].Title != "User Preferences" {
		t.Errorf("First block title = %q, want 'User Preferences'", blocks[0].Title)
	}
}
