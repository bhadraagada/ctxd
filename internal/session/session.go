// Package session handles AI coding session capture, sync, and restoration.
package session

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"sync"
	"time"
)

// Session represents a full AI coding session with all context.
type Session struct {
	ID        string    `json:"id"`
	Tool      string    `json:"tool"`   // opencode, claude, cursor, aider, codex, gemini
	Repo      string    `json:"repo"`   // repo identifier
	Branch    string    `json:"branch"` // git branch
	StartedAt time.Time `json:"started_at"`
	UpdatedAt time.Time `json:"updated_at"`
	Status    string    `json:"status"` // active, paused, completed

	// The meat - what was actually done/learned
	Task         *Task          `json:"task,omitempty"`
	Conversation []Message      `json:"conversation,omitempty"`
	Decisions    []Decision     `json:"decisions,omitempty"`
	FileChanges  []FileChange   `json:"file_changes,omitempty"`
	Learnings    []Learning     `json:"learnings,omitempty"`
	Errors       []ErrorContext `json:"errors,omitempty"`

	// Full context capture (from plugins)
	SystemPrompt string                 `json:"system_prompt,omitempty"` // Full system prompt
	Files        []string               `json:"files,omitempty"`         // Files in context
	Metadata     map[string]interface{} `json:"metadata,omitempty"`      // Extra metadata
}

// Task represents what the user is trying to accomplish.
type Task struct {
	Description string   `json:"description"`
	Status      string   `json:"status"` // in_progress, blocked, completed, abandoned
	Progress    string   `json:"progress,omitempty"`
	Blockers    []string `json:"blockers,omitempty"`
	NextSteps   []string `json:"next_steps,omitempty"`
}

// Message is a conversation turn (human or AI).
type Message struct {
	Role      string    `json:"role"` // user, assistant, system
	Content   string    `json:"content"`
	Timestamp time.Time `json:"timestamp"`
	// Summary for long messages to save context space
	Summary string `json:"summary,omitempty"`
}

// Decision records a choice made during the session.
type Decision struct {
	What         string    `json:"what"`                   // What was decided
	Why          string    `json:"why,omitempty"`          // Reasoning
	Alternatives []string  `json:"alternatives,omitempty"` // Other options considered
	Timestamp    time.Time `json:"timestamp"`
}

// FileChange tracks modifications to files.
type FileChange struct {
	Path      string    `json:"path"`
	Action    string    `json:"action"`            // created, modified, deleted
	Summary   string    `json:"summary,omitempty"` // What changed and why
	Timestamp time.Time `json:"timestamp"`
}

// Learning is something discovered about the codebase/project.
type Learning struct {
	Category  string    `json:"category"` // architecture, pattern, gotcha, convention, dependency
	Content   string    `json:"content"`
	File      string    `json:"file,omitempty"` // Related file if any
	Timestamp time.Time `json:"timestamp"`
}

// ErrorContext captures errors encountered and how they were resolved.
type ErrorContext struct {
	Error      string    `json:"error"`
	Context    string    `json:"context,omitempty"`
	Resolution string    `json:"resolution,omitempty"`
	Timestamp  time.Time `json:"timestamp"`
}

// SessionPush is what tools send to update session state.
type SessionPush struct {
	SessionID string `json:"session_id,omitempty"` // Empty = new session
	Tool      string `json:"tool"`
	Repo      string `json:"repo,omitempty"`
	Branch    string `json:"branch,omitempty"`

	// Incremental updates - only send what changed
	Task        *Task          `json:"task,omitempty"`
	Messages    []Message      `json:"messages,omitempty"` // New messages to append
	Decisions   []Decision     `json:"decisions,omitempty"`
	FileChanges []FileChange   `json:"file_changes,omitempty"`
	Learnings   []Learning     `json:"learnings,omitempty"`
	Errors      []ErrorContext `json:"errors,omitempty"`

	// Or send full conversation (for tools that can't do incremental)
	FullConversation []Message `json:"full_conversation,omitempty"`

	// Full context capture (from OpenCode plugin)
	SystemPrompt string                 `json:"system_prompt,omitempty"` // Full system prompt
	Files        []string               `json:"files,omitempty"`         // Files referenced in context
	Metadata     map[string]interface{} `json:"metadata,omitempty"`      // Extra metadata
}

// ContextRequest is what tools ask for when starting/resuming.
type ContextRequest struct {
	Tool   string `json:"tool"`
	Repo   string `json:"repo,omitempty"`
	Branch string `json:"branch,omitempty"`
	// What to include
	IncludeTask         bool `json:"include_task"`
	IncludeConversation bool `json:"include_conversation"`
	IncludeDecisions    bool `json:"include_decisions"`
	IncludeLearnings    bool `json:"include_learnings"`
	IncludeErrors       bool `json:"include_errors"`
	// Limits
	MaxMessages  int `json:"max_messages,omitempty"` // Last N messages
	MaxDecisions int `json:"max_decisions,omitempty"`
	MaxLearnings int `json:"max_learnings,omitempty"`
}

// ContextResponse is the merged context for injection.
type ContextResponse struct {
	// Active session from any tool for this repo
	ActiveSession *Session `json:"active_session,omitempty"`

	// Merged context from all recent sessions
	CurrentTask  *Task          `json:"current_task,omitempty"`
	RecentWork   string         `json:"recent_work,omitempty"` // Summary of recent activity
	KeyDecisions []Decision     `json:"key_decisions,omitempty"`
	Learnings    []Learning     `json:"learnings,omitempty"`
	OpenErrors   []ErrorContext `json:"open_errors,omitempty"` // Unresolved errors

	// Full context from plugins (for cross-tool sync)
	SystemPrompt string   `json:"system_prompt,omitempty"` // Full system prompt
	Files        []string `json:"files,omitempty"`         // Files in context

	// For direct injection into AI context
	ContextBlock string `json:"context_block"` // Formatted markdown ready to inject
}

// Store manages session persistence.
type Store struct {
	mu       sync.RWMutex
	sessions map[string]*Session // sessionID -> session
	byRepo   map[string][]string // repo -> sessionIDs (most recent first)
	byTool   map[string][]string // tool -> sessionIDs

	// Subscribers for real-time sync
	subs   map[string][]chan *Session // repo -> channels
	subsMu sync.RWMutex
}

// NewStore creates a new session store.
func NewStore() *Store {
	return &Store{
		sessions: make(map[string]*Session),
		byRepo:   make(map[string][]string),
		byTool:   make(map[string][]string),
		subs:     make(map[string][]chan *Session),
	}
}

// Push updates or creates a session.
func (s *Store) Push(push *SessionPush) (*Session, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	var session *Session
	isNew := false

	if push.SessionID != "" {
		session = s.sessions[push.SessionID]
	}

	if session == nil {
		// Create new session
		isNew = true
		session = &Session{
			ID:        generateSessionID(push.Tool, push.Repo),
			Tool:      push.Tool,
			Repo:      push.Repo,
			Branch:    push.Branch,
			StartedAt: time.Now(),
			Status:    "active",
		}
	}

	session.UpdatedAt = time.Now()

	// Apply updates
	if push.Task != nil {
		session.Task = push.Task
	}

	if len(push.FullConversation) > 0 {
		session.Conversation = push.FullConversation
	} else if len(push.Messages) > 0 {
		session.Conversation = append(session.Conversation, push.Messages...)
	}

	if len(push.Decisions) > 0 {
		session.Decisions = append(session.Decisions, push.Decisions...)
	}

	if len(push.FileChanges) > 0 {
		session.FileChanges = append(session.FileChanges, push.FileChanges...)
	}

	if len(push.Learnings) > 0 {
		session.Learnings = append(session.Learnings, push.Learnings...)
	}

	if len(push.Errors) > 0 {
		session.Errors = append(session.Errors, push.Errors...)
	}

	// Handle full context capture from plugins
	if push.SystemPrompt != "" {
		session.SystemPrompt = push.SystemPrompt
	}

	if len(push.Files) > 0 {
		session.Files = push.Files
	}

	if push.Metadata != nil {
		if session.Metadata == nil {
			session.Metadata = make(map[string]interface{})
		}
		for k, v := range push.Metadata {
			session.Metadata[k] = v
		}
	}

	// Store it
	s.sessions[session.ID] = session

	if isNew {
		s.byRepo[push.Repo] = append([]string{session.ID}, s.byRepo[push.Repo]...)
		s.byTool[push.Tool] = append([]string{session.ID}, s.byTool[push.Tool]...)
	}

	// Notify subscribers
	s.notifySubscribers(session)

	return session, nil
}

// GetContext returns merged context for a tool/repo.
func (s *Store) GetContext(req *ContextRequest) (*ContextResponse, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	resp := &ContextResponse{}

	// Find active/recent sessions for this repo
	sessionIDs := s.byRepo[req.Repo]
	if len(sessionIDs) == 0 {
		resp.ContextBlock = "No previous session context available."
		return resp, nil
	}

	// Get the most recent active session
	for _, id := range sessionIDs {
		sess := s.sessions[id]
		if sess != nil && sess.Status == "active" {
			resp.ActiveSession = sess
			break
		}
	}

	// Merge learnings from all sessions for this repo
	var allLearnings []Learning
	var allDecisions []Decision
	var openErrors []ErrorContext

	for _, id := range sessionIDs {
		sess := s.sessions[id]
		if sess == nil {
			continue
		}

		allLearnings = append(allLearnings, sess.Learnings...)
		allDecisions = append(allDecisions, sess.Decisions...)

		// Only include unresolved errors
		for _, err := range sess.Errors {
			if err.Resolution == "" {
				openErrors = append(openErrors, err)
			}
		}
	}

	// Apply limits
	if req.MaxLearnings > 0 && len(allLearnings) > req.MaxLearnings {
		allLearnings = allLearnings[:req.MaxLearnings]
	}
	if req.MaxDecisions > 0 && len(allDecisions) > req.MaxDecisions {
		allDecisions = allDecisions[:req.MaxDecisions]
	}

	resp.Learnings = allLearnings
	resp.KeyDecisions = allDecisions
	resp.OpenErrors = openErrors

	if resp.ActiveSession != nil {
		resp.CurrentTask = resp.ActiveSession.Task
		// Include full context from active session
		resp.SystemPrompt = resp.ActiveSession.SystemPrompt
		resp.Files = resp.ActiveSession.Files
	}

	// Build the injection block
	resp.ContextBlock = s.buildContextBlock(resp, req)

	return resp, nil
}

// buildContextBlock creates formatted markdown for injection.
func (s *Store) buildContextBlock(resp *ContextResponse, req *ContextRequest) string {
	var sb strings.Builder

	sb.WriteString("# Session Context from ctxd\n\n")

	if resp.CurrentTask != nil {
		sb.WriteString("## Current Task\n")
		sb.WriteString(resp.CurrentTask.Description + "\n")
		if resp.CurrentTask.Status != "" {
			sb.WriteString("Status: " + resp.CurrentTask.Status + "\n")
		}
		if resp.CurrentTask.Progress != "" {
			sb.WriteString("Progress: " + resp.CurrentTask.Progress + "\n")
		}
		if len(resp.CurrentTask.NextSteps) > 0 {
			sb.WriteString("Next steps:\n")
			for _, step := range resp.CurrentTask.NextSteps {
				sb.WriteString("- " + step + "\n")
			}
		}
		sb.WriteString("\n")
	}

	if len(resp.KeyDecisions) > 0 {
		sb.WriteString("## Recent Decisions\n")
		for _, d := range resp.KeyDecisions {
			sb.WriteString("- " + d.What)
			if d.Why != "" {
				sb.WriteString(" (" + d.Why + ")")
			}
			sb.WriteString("\n")
		}
		sb.WriteString("\n")
	}

	if len(resp.Learnings) > 0 {
		sb.WriteString("## What We've Learned\n")
		for _, l := range resp.Learnings {
			sb.WriteString("- [" + l.Category + "] " + l.Content + "\n")
		}
		sb.WriteString("\n")
	}

	if len(resp.OpenErrors) > 0 {
		sb.WriteString("## Unresolved Issues\n")
		for _, e := range resp.OpenErrors {
			sb.WriteString("- " + e.Error + "\n")
			if e.Context != "" {
				sb.WriteString("  Context: " + e.Context + "\n")
			}
		}
		sb.WriteString("\n")
	}

	if resp.ActiveSession != nil && req.IncludeConversation {
		msgs := resp.ActiveSession.Conversation
		if req.MaxMessages > 0 && len(msgs) > req.MaxMessages {
			msgs = msgs[len(msgs)-req.MaxMessages:]
		}
		if len(msgs) > 0 {
			sb.WriteString("## Recent Conversation\n")
			for _, m := range msgs {
				if m.Summary != "" {
					sb.WriteString("**" + m.Role + "**: " + m.Summary + "\n")
				} else {
					content := m.Content
					if len(content) > 500 {
						content = content[:500] + "..."
					}
					sb.WriteString("**" + m.Role + "**: " + content + "\n")
				}
			}
			sb.WriteString("\n")
		}
	}

	return sb.String()
}

// Subscribe returns a channel that receives session updates for a repo.
func (s *Store) Subscribe(repo string) chan *Session {
	s.subsMu.Lock()
	defer s.subsMu.Unlock()

	ch := make(chan *Session, 10)
	s.subs[repo] = append(s.subs[repo], ch)
	return ch
}

// Unsubscribe removes a subscription.
func (s *Store) Unsubscribe(repo string, ch chan *Session) {
	s.subsMu.Lock()
	defer s.subsMu.Unlock()

	subs := s.subs[repo]
	for i, sub := range subs {
		if sub == ch {
			s.subs[repo] = append(subs[:i], subs[i+1:]...)
			close(ch)
			break
		}
	}
}

func (s *Store) notifySubscribers(session *Session) {
	s.subsMu.RLock()
	defer s.subsMu.RUnlock()

	for _, ch := range s.subs[session.Repo] {
		select {
		case ch <- session:
		default:
			// Channel full, skip
		}
	}
}

// GetSession returns a specific session.
func (s *Store) GetSession(id string) *Session {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.sessions[id]
}

// ListSessions returns sessions optionally filtered by repo/tool.
func (s *Store) ListSessions(repo, tool string, limit int) []*Session {
	s.mu.RLock()
	defer s.mu.RUnlock()

	var ids []string
	if repo != "" {
		ids = s.byRepo[repo]
	} else if tool != "" {
		ids = s.byTool[tool]
	} else {
		for id := range s.sessions {
			ids = append(ids, id)
		}
	}

	if limit > 0 && len(ids) > limit {
		ids = ids[:limit]
	}

	sessions := make([]*Session, 0, len(ids))
	for _, id := range ids {
		if sess := s.sessions[id]; sess != nil {
			// If filtering by tool (when repo is also set), check tool matches
			if tool != "" && sess.Tool != tool {
				continue
			}
			sessions = append(sessions, sess)
		}
	}

	return sessions
}

func generateSessionID(tool, repo string) string {
	data := tool + repo + time.Now().String()
	hash := sha256.Sum256([]byte(data))
	return hex.EncodeToString(hash[:8])
}
