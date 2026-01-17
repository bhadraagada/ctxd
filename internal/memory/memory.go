// Package memory defines the memory types and scoping logic for ctxd.
package memory

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
	"time"
)

// Type represents the type of memory entry.
type Type string

const (
	TypePreference Type = "preference" // User preferences (tone, style, etc.)
	TypeProject    Type = "project"    // Project-level memory (architecture, conventions)
	TypeSession    Type = "session"    // Short-lived session memory
	TypeSnippet    Type = "snippet"    // Reusable code/command snippets
	TypeRule       Type = "rule"       // Explicit rules/constraints
	TypeFact       Type = "fact"       // Known facts about the codebase
	TypeTrap       Type = "trap"       // Known pitfalls/issues
)

// AllTypes returns all valid memory types.
func AllTypes() []Type {
	return []Type{
		TypePreference,
		TypeProject,
		TypeSession,
		TypeSnippet,
		TypeRule,
		TypeFact,
		TypeTrap,
	}
}

// Memory represents a single memory entry.
type Memory struct {
	ID         string     `json:"id"`
	Scope      string     `json:"scope"`      // e.g., "user:*", "repo:abc123"
	Type       Type       `json:"type"`       // preference, project, session, etc.
	Content    string     `json:"content"`    // The actual memory content
	Tags       []string   `json:"tags"`       // Optional tags for categorization
	Confidence float64    `json:"confidence"` // 0.0 to 1.0, how confident we are
	Source     string     `json:"source"`     // Which tool/action created this
	ExpiresAt  *time.Time `json:"expires_at"` // Optional TTL
	CreatedAt  time.Time  `json:"created_at"`
	UpdatedAt  time.Time  `json:"updated_at"`
}

// Suggestion represents a pending memory write that needs approval.
type Suggestion struct {
	ID        string    `json:"id"`
	Scope     string    `json:"scope"`
	Type      Type      `json:"type"`
	Content   string    `json:"content"`
	Tags      []string  `json:"tags"`
	Source    string    `json:"source"`
	Status    string    `json:"status"` // pending, approved, rejected
	CreatedAt time.Time `json:"created_at"`
}

// Event represents a tool execution event for logging.
type Event struct {
	ID        string    `json:"id"`
	Tool      string    `json:"tool"`    // Which CLI tool
	Command   string    `json:"command"` // What command was run
	Outcome   string    `json:"outcome"` // success, error, etc.
	RepoScope string    `json:"repo_scope"`
	CreatedAt time.Time `json:"created_at"`
}

// ContextBlock represents a block of memory to inject into prompts.
type ContextBlock struct {
	Title    string `json:"title"`
	Content  string `json:"content"`
	Priority int    `json:"priority"` // Higher = more important
	Source   string `json:"source"`   // Where this came from
}

// ContextRequest represents a request for context retrieval.
type ContextRequest struct {
	Repo   string `json:"repo"`   // Git remote or repo hash
	Tool   string `json:"tool"`   // Tool requesting context
	Task   string `json:"task"`   // Optional task ID
	Branch string `json:"branch"` // Optional branch name
	Org    string `json:"org"`    // Optional org name
}

// ContextResponse represents the response with merged context.
type ContextResponse struct {
	Blocks    []ContextBlock `json:"blocks"`
	Scopes    []string       `json:"scopes"` // Scopes that were merged
	Timestamp time.Time      `json:"timestamp"`
}

// Scope represents a parsed scope string.
type Scope struct {
	Type  string // user, repo, org, tool, task
	Value string // The scope value (e.g., repo hash, tool name)
}

// ParseScope parses a scope string like "repo:abc123" into its components.
func ParseScope(s string) Scope {
	parts := strings.SplitN(s, ":", 2)
	if len(parts) == 1 {
		return Scope{Type: parts[0], Value: "*"}
	}
	return Scope{Type: parts[0], Value: parts[1]}
}

// String returns the scope as a string.
func (s Scope) String() string {
	if s.Value == "*" || s.Value == "" {
		return s.Type + ":*"
	}
	return s.Type + ":" + s.Value
}

// ScopeUser creates a user scope.
func ScopeUser() string {
	return "user:*"
}

// ScopeRepo creates a repo scope from a git remote URL.
func ScopeRepo(remote string) string {
	// Normalize and hash the remote URL for consistent scope keys
	normalized := normalizeRemote(remote)
	hash := hashString(normalized)
	return "repo:" + hash[:12] // Use first 12 chars of hash
}

// ScopeOrg creates an org scope.
func ScopeOrg(org string) string {
	return "org:" + org
}

// ScopeTool creates a tool scope.
func ScopeTool(tool string) string {
	return "tool:" + tool
}

// ScopeTask creates a task scope.
func ScopeTask(taskID string) string {
	return "task:" + taskID
}

// normalizeRemote normalizes a git remote URL for consistent hashing.
func normalizeRemote(remote string) string {
	// Remove protocol
	remote = strings.TrimPrefix(remote, "https://")
	remote = strings.TrimPrefix(remote, "http://")
	remote = strings.TrimPrefix(remote, "git@")
	remote = strings.TrimPrefix(remote, "ssh://")

	// Replace : with / for SSH URLs
	remote = strings.Replace(remote, ":", "/", 1)

	// Remove .git suffix
	remote = strings.TrimSuffix(remote, ".git")

	// Lowercase
	remote = strings.ToLower(remote)

	return remote
}

// hashString returns a SHA256 hash of the input string.
func hashString(s string) string {
	hash := sha256.Sum256([]byte(s))
	return hex.EncodeToString(hash[:])
}

// MergeOrder returns the order in which scopes should be merged.
// Earlier scopes have lower priority (can be overridden by later ones).
func MergeOrder(req ContextRequest) []string {
	scopes := []string{
		ScopeUser(),
	}

	if req.Org != "" {
		scopes = append(scopes, ScopeOrg(req.Org))
	}

	if req.Repo != "" {
		scopes = append(scopes, ScopeRepo(req.Repo))
	}

	if req.Tool != "" {
		scopes = append(scopes, ScopeTool(req.Tool))
	}

	if req.Task != "" {
		scopes = append(scopes, ScopeTask(req.Task))
	}

	return scopes
}

// BlocksFromMemories converts memories to context blocks, grouped by type.
func BlocksFromMemories(memories []Memory) []ContextBlock {
	// Group by type
	byType := make(map[Type][]Memory)
	for _, m := range memories {
		byType[m.Type] = append(byType[m.Type], m)
	}

	// Create blocks in order of priority
	var blocks []ContextBlock

	typeOrder := []struct {
		t        Type
		title    string
		priority int
	}{
		{TypePreference, "User Preferences", 10},
		{TypeRule, "Rules & Constraints", 20},
		{TypeProject, "Project Context", 30},
		{TypeFact, "Known Facts", 40},
		{TypeTrap, "Known Pitfalls", 50},
		{TypeSnippet, "Useful Snippets", 60},
		{TypeSession, "Current Session", 70},
	}

	for _, to := range typeOrder {
		mems := byType[to.t]
		if len(mems) == 0 {
			continue
		}

		var content strings.Builder
		for i, m := range mems {
			if i > 0 {
				content.WriteString("\n\n")
			}
			content.WriteString(m.Content)
		}

		blocks = append(blocks, ContextBlock{
			Title:    to.title,
			Content:  content.String(),
			Priority: to.priority,
		})
	}

	return blocks
}

// IsValidType checks if a type string is valid.
func IsValidType(t string) bool {
	for _, valid := range AllTypes() {
		if string(valid) == t {
			return true
		}
	}
	return false
}

// idCounter is used to ensure unique IDs even when called in rapid succession.
var idCounter uint64

// GenerateID generates a unique ID for a memory entry.
func GenerateID() string {
	idCounter++
	now := time.Now().UnixNano()
	hash := sha256.Sum256([]byte(fmt.Sprintf("%d-%d", now, idCounter)))
	return hex.EncodeToString(hash[:])[:16]
}
