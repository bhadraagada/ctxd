// Package store provides SQLite storage for ctxd.
package store

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/opencode-ai/ctxd/internal/memory"
	_ "modernc.org/sqlite"
)

// Store provides database operations for ctxd.
type Store struct {
	db *sql.DB
}

// New creates a new Store with the given database path.
func New(dbPath string) (*Store, error) {
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, fmt.Errorf("failed to open database: %w", err)
	}

	// Enable WAL mode for better concurrent access
	if _, err := db.Exec("PRAGMA journal_mode=WAL"); err != nil {
		db.Close()
		return nil, fmt.Errorf("failed to enable WAL mode: %w", err)
	}

	// Enable foreign keys
	if _, err := db.Exec("PRAGMA foreign_keys=ON"); err != nil {
		db.Close()
		return nil, fmt.Errorf("failed to enable foreign keys: %w", err)
	}

	store := &Store{db: db}

	if err := store.migrate(); err != nil {
		db.Close()
		return nil, fmt.Errorf("failed to run migrations: %w", err)
	}

	return store, nil
}

// Close closes the database connection.
func (s *Store) Close() error {
	return s.db.Close()
}

// migrate runs database migrations.
func (s *Store) migrate() error {
	migrations := []string{
		`CREATE TABLE IF NOT EXISTS memories (
			id TEXT PRIMARY KEY,
			scope TEXT NOT NULL,
			type TEXT NOT NULL,
			content TEXT NOT NULL,
			tags TEXT,
			confidence REAL DEFAULT 1.0,
			source TEXT,
			expires_at DATETIME,
			created_at DATETIME NOT NULL,
			updated_at DATETIME NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS idx_memories_scope ON memories(scope)`,
		`CREATE INDEX IF NOT EXISTS idx_memories_type ON memories(type)`,
		`CREATE INDEX IF NOT EXISTS idx_memories_expires ON memories(expires_at)`,

		`CREATE TABLE IF NOT EXISTS suggestions (
			id TEXT PRIMARY KEY,
			scope TEXT NOT NULL,
			type TEXT NOT NULL,
			content TEXT NOT NULL,
			tags TEXT,
			source TEXT,
			status TEXT DEFAULT 'pending',
			created_at DATETIME NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS idx_suggestions_status ON suggestions(status)`,

		`CREATE TABLE IF NOT EXISTS events (
			id TEXT PRIMARY KEY,
			tool TEXT NOT NULL,
			command TEXT,
			outcome TEXT,
			repo_scope TEXT,
			created_at DATETIME NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS idx_events_tool ON events(tool)`,
		`CREATE INDEX IF NOT EXISTS idx_events_created ON events(created_at)`,

		// Schema version tracking
		`CREATE TABLE IF NOT EXISTS schema_version (
			version INTEGER PRIMARY KEY
		)`,
		`INSERT OR IGNORE INTO schema_version (version) VALUES (1)`,
	}

	for _, m := range migrations {
		if _, err := s.db.Exec(m); err != nil {
			return fmt.Errorf("migration failed: %s: %w", m[:50], err)
		}
	}

	return nil
}

// CreateMemory creates a new memory entry.
func (s *Store) CreateMemory(m *memory.Memory) error {
	if m.ID == "" {
		m.ID = memory.GenerateID()
	}
	if m.CreatedAt.IsZero() {
		m.CreatedAt = time.Now()
	}
	m.UpdatedAt = time.Now()

	tags, err := json.Marshal(m.Tags)
	if err != nil {
		return fmt.Errorf("failed to marshal tags: %w", err)
	}

	var expiresAt *string
	if m.ExpiresAt != nil {
		t := m.ExpiresAt.Format(time.RFC3339)
		expiresAt = &t
	}

	_, err = s.db.Exec(`
		INSERT INTO memories (id, scope, type, content, tags, confidence, source, expires_at, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, m.ID, m.Scope, m.Type, m.Content, string(tags), m.Confidence, m.Source, expiresAt, m.CreatedAt.Format(time.RFC3339), m.UpdatedAt.Format(time.RFC3339))

	if err != nil {
		return fmt.Errorf("failed to create memory: %w", err)
	}

	return nil
}

// GetMemory retrieves a memory by ID.
func (s *Store) GetMemory(id string) (*memory.Memory, error) {
	row := s.db.QueryRow(`
		SELECT id, scope, type, content, tags, confidence, source, expires_at, created_at, updated_at
		FROM memories WHERE id = ?
	`, id)

	return s.scanMemory(row)
}

// UpdateMemory updates an existing memory.
func (s *Store) UpdateMemory(m *memory.Memory) error {
	m.UpdatedAt = time.Now()

	tags, err := json.Marshal(m.Tags)
	if err != nil {
		return fmt.Errorf("failed to marshal tags: %w", err)
	}

	var expiresAt *string
	if m.ExpiresAt != nil {
		t := m.ExpiresAt.Format(time.RFC3339)
		expiresAt = &t
	}

	result, err := s.db.Exec(`
		UPDATE memories SET scope = ?, type = ?, content = ?, tags = ?, confidence = ?, source = ?, expires_at = ?, updated_at = ?
		WHERE id = ?
	`, m.Scope, m.Type, m.Content, string(tags), m.Confidence, m.Source, expiresAt, m.UpdatedAt.Format(time.RFC3339), m.ID)

	if err != nil {
		return fmt.Errorf("failed to update memory: %w", err)
	}

	rows, _ := result.RowsAffected()
	if rows == 0 {
		return fmt.Errorf("memory not found: %s", m.ID)
	}

	return nil
}

// DeleteMemory deletes a memory by ID.
func (s *Store) DeleteMemory(id string) error {
	result, err := s.db.Exec("DELETE FROM memories WHERE id = ?", id)
	if err != nil {
		return fmt.Errorf("failed to delete memory: %w", err)
	}

	rows, _ := result.RowsAffected()
	if rows == 0 {
		return fmt.Errorf("memory not found: %s", id)
	}

	return nil
}

// ListMemoriesFilter specifies filters for listing memories.
type ListMemoriesFilter struct {
	Scopes         []string
	Types          []memory.Type
	Tags           []string
	IncludeExpired bool
	Limit          int
	Offset         int
}

// ListMemories lists memories with optional filters.
func (s *Store) ListMemories(filter ListMemoriesFilter) ([]memory.Memory, error) {
	query := strings.Builder{}
	query.WriteString("SELECT id, scope, type, content, tags, confidence, source, expires_at, created_at, updated_at FROM memories WHERE 1=1")

	var args []interface{}

	if len(filter.Scopes) > 0 {
		placeholders := make([]string, len(filter.Scopes))
		for i, scope := range filter.Scopes {
			placeholders[i] = "?"
			args = append(args, scope)
		}
		query.WriteString(" AND scope IN (")
		query.WriteString(strings.Join(placeholders, ", "))
		query.WriteString(")")
	}

	if len(filter.Types) > 0 {
		placeholders := make([]string, len(filter.Types))
		for i, t := range filter.Types {
			placeholders[i] = "?"
			args = append(args, string(t))
		}
		query.WriteString(" AND type IN (")
		query.WriteString(strings.Join(placeholders, ", "))
		query.WriteString(")")
	}

	if !filter.IncludeExpired {
		query.WriteString(" AND (expires_at IS NULL OR expires_at > ?)")
		args = append(args, time.Now().Format(time.RFC3339))
	}

	query.WriteString(" ORDER BY created_at DESC")

	if filter.Limit > 0 {
		query.WriteString(" LIMIT ?")
		args = append(args, filter.Limit)
	}

	if filter.Offset > 0 {
		query.WriteString(" OFFSET ?")
		args = append(args, filter.Offset)
	}

	rows, err := s.db.Query(query.String(), args...)
	if err != nil {
		return nil, fmt.Errorf("failed to list memories: %w", err)
	}
	defer rows.Close()

	var memories []memory.Memory
	for rows.Next() {
		m, err := s.scanMemoryRow(rows)
		if err != nil {
			return nil, err
		}
		memories = append(memories, *m)
	}

	return memories, rows.Err()
}

// SearchMemories searches memories by content.
func (s *Store) SearchMemories(query string, scopes []string) ([]memory.Memory, error) {
	sqlQuery := `
		SELECT id, scope, type, content, tags, confidence, source, expires_at, created_at, updated_at
		FROM memories
		WHERE content LIKE ?
		AND (expires_at IS NULL OR expires_at > ?)
	`
	args := []interface{}{"%" + query + "%", time.Now().Format(time.RFC3339)}

	if len(scopes) > 0 {
		placeholders := make([]string, len(scopes))
		for i, scope := range scopes {
			placeholders[i] = "?"
			args = append(args, scope)
		}
		sqlQuery += " AND scope IN (" + strings.Join(placeholders, ", ") + ")"
	}

	sqlQuery += " ORDER BY updated_at DESC LIMIT 100"

	rows, err := s.db.Query(sqlQuery, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to search memories: %w", err)
	}
	defer rows.Close()

	var memories []memory.Memory
	for rows.Next() {
		m, err := s.scanMemoryRow(rows)
		if err != nil {
			return nil, err
		}
		memories = append(memories, *m)
	}

	return memories, rows.Err()
}

// GetContextMemories retrieves all memories for the given scopes, merged in priority order.
func (s *Store) GetContextMemories(scopes []string) ([]memory.Memory, error) {
	return s.ListMemories(ListMemoriesFilter{
		Scopes:         scopes,
		IncludeExpired: false,
	})
}

// CreateSuggestion creates a new suggestion for approval.
func (s *Store) CreateSuggestion(sug *memory.Suggestion) error {
	if sug.ID == "" {
		sug.ID = memory.GenerateID()
	}
	if sug.Status == "" {
		sug.Status = "pending"
	}
	sug.CreatedAt = time.Now()

	tags, err := json.Marshal(sug.Tags)
	if err != nil {
		return fmt.Errorf("failed to marshal tags: %w", err)
	}

	_, err = s.db.Exec(`
		INSERT INTO suggestions (id, scope, type, content, tags, source, status, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
	`, sug.ID, sug.Scope, sug.Type, sug.Content, string(tags), sug.Source, sug.Status, sug.CreatedAt.Format(time.RFC3339))

	if err != nil {
		return fmt.Errorf("failed to create suggestion: %w", err)
	}

	return nil
}

// ListSuggestions lists suggestions with the given status.
func (s *Store) ListSuggestions(status string) ([]memory.Suggestion, error) {
	query := "SELECT id, scope, type, content, tags, source, status, created_at FROM suggestions"
	var args []interface{}

	if status != "" {
		query += " WHERE status = ?"
		args = append(args, status)
	}

	query += " ORDER BY created_at DESC"

	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to list suggestions: %w", err)
	}
	defer rows.Close()

	var suggestions []memory.Suggestion
	for rows.Next() {
		var sug memory.Suggestion
		var tagsJSON string
		var createdAt string

		if err := rows.Scan(&sug.ID, &sug.Scope, &sug.Type, &sug.Content, &tagsJSON, &sug.Source, &sug.Status, &createdAt); err != nil {
			return nil, fmt.Errorf("failed to scan suggestion: %w", err)
		}

		if tagsJSON != "" {
			json.Unmarshal([]byte(tagsJSON), &sug.Tags)
		}
		sug.CreatedAt, _ = time.Parse(time.RFC3339, createdAt)

		suggestions = append(suggestions, sug)
	}

	return suggestions, rows.Err()
}

// UpdateSuggestionStatus updates a suggestion's status.
func (s *Store) UpdateSuggestionStatus(id, status string) error {
	result, err := s.db.Exec("UPDATE suggestions SET status = ? WHERE id = ?", status, id)
	if err != nil {
		return fmt.Errorf("failed to update suggestion: %w", err)
	}

	rows, _ := result.RowsAffected()
	if rows == 0 {
		return fmt.Errorf("suggestion not found: %s", id)
	}

	return nil
}

// GetSuggestion retrieves a suggestion by ID.
func (s *Store) GetSuggestion(id string) (*memory.Suggestion, error) {
	row := s.db.QueryRow(`
		SELECT id, scope, type, content, tags, source, status, created_at
		FROM suggestions WHERE id = ?
	`, id)

	var sug memory.Suggestion
	var tagsJSON string
	var createdAt string

	if err := row.Scan(&sug.ID, &sug.Scope, &sug.Type, &sug.Content, &tagsJSON, &sug.Source, &sug.Status, &createdAt); err != nil {
		if err == sql.ErrNoRows {
			return nil, fmt.Errorf("suggestion not found: %s", id)
		}
		return nil, fmt.Errorf("failed to scan suggestion: %w", err)
	}

	if tagsJSON != "" {
		json.Unmarshal([]byte(tagsJSON), &sug.Tags)
	}
	sug.CreatedAt, _ = time.Parse(time.RFC3339, createdAt)

	return &sug, nil
}

// ApproveSuggestion approves a suggestion and creates a memory from it.
func (s *Store) ApproveSuggestion(id string) (*memory.Memory, error) {
	sug, err := s.GetSuggestion(id)
	if err != nil {
		return nil, err
	}

	if sug.Status != "pending" {
		return nil, fmt.Errorf("suggestion is not pending: %s", sug.Status)
	}

	// Create memory from suggestion
	m := &memory.Memory{
		Scope:      sug.Scope,
		Type:       sug.Type,
		Content:    sug.Content,
		Tags:       sug.Tags,
		Source:     sug.Source,
		Confidence: 1.0,
	}

	if err := s.CreateMemory(m); err != nil {
		return nil, err
	}

	// Update suggestion status
	if err := s.UpdateSuggestionStatus(id, "approved"); err != nil {
		return nil, err
	}

	return m, nil
}

// CreateEvent logs a tool event.
func (s *Store) CreateEvent(evt *memory.Event) error {
	if evt.ID == "" {
		evt.ID = memory.GenerateID()
	}
	evt.CreatedAt = time.Now()

	_, err := s.db.Exec(`
		INSERT INTO events (id, tool, command, outcome, repo_scope, created_at)
		VALUES (?, ?, ?, ?, ?, ?)
	`, evt.ID, evt.Tool, evt.Command, evt.Outcome, evt.RepoScope, evt.CreatedAt.Format(time.RFC3339))

	if err != nil {
		return fmt.Errorf("failed to create event: %w", err)
	}

	return nil
}

// CleanExpiredMemories removes expired memories.
func (s *Store) CleanExpiredMemories() (int64, error) {
	result, err := s.db.Exec("DELETE FROM memories WHERE expires_at IS NOT NULL AND expires_at < ?", time.Now().Format(time.RFC3339))
	if err != nil {
		return 0, fmt.Errorf("failed to clean expired memories: %w", err)
	}
	return result.RowsAffected()
}

// Helper methods

type scanner interface {
	Scan(dest ...interface{}) error
}

func (s *Store) scanMemory(row *sql.Row) (*memory.Memory, error) {
	var m memory.Memory
	var tagsJSON string
	var expiresAt, createdAt, updatedAt sql.NullString

	if err := row.Scan(&m.ID, &m.Scope, &m.Type, &m.Content, &tagsJSON, &m.Confidence, &m.Source, &expiresAt, &createdAt, &updatedAt); err != nil {
		if err == sql.ErrNoRows {
			return nil, fmt.Errorf("memory not found")
		}
		return nil, fmt.Errorf("failed to scan memory: %w", err)
	}

	if tagsJSON != "" {
		json.Unmarshal([]byte(tagsJSON), &m.Tags)
	}
	if expiresAt.Valid {
		t, _ := time.Parse(time.RFC3339, expiresAt.String)
		m.ExpiresAt = &t
	}
	m.CreatedAt, _ = time.Parse(time.RFC3339, createdAt.String)
	m.UpdatedAt, _ = time.Parse(time.RFC3339, updatedAt.String)

	return &m, nil
}

func (s *Store) scanMemoryRow(rows *sql.Rows) (*memory.Memory, error) {
	var m memory.Memory
	var tagsJSON string
	var expiresAt, createdAt, updatedAt sql.NullString

	if err := rows.Scan(&m.ID, &m.Scope, &m.Type, &m.Content, &tagsJSON, &m.Confidence, &m.Source, &expiresAt, &createdAt, &updatedAt); err != nil {
		return nil, fmt.Errorf("failed to scan memory: %w", err)
	}

	if tagsJSON != "" {
		json.Unmarshal([]byte(tagsJSON), &m.Tags)
	}
	if expiresAt.Valid {
		t, _ := time.Parse(time.RFC3339, expiresAt.String)
		m.ExpiresAt = &t
	}
	m.CreatedAt, _ = time.Parse(time.RFC3339, createdAt.String)
	m.UpdatedAt, _ = time.Parse(time.RFC3339, updatedAt.String)

	return &m, nil
}

// Stats returns database statistics.
func (s *Store) Stats() (map[string]int64, error) {
	stats := make(map[string]int64)

	tables := []string{"memories", "suggestions", "events"}
	for _, table := range tables {
		var count int64
		row := s.db.QueryRow("SELECT COUNT(*) FROM " + table)
		if err := row.Scan(&count); err != nil {
			return nil, err
		}
		stats[table] = count
	}

	// Count pending suggestions
	var pending int64
	row := s.db.QueryRow("SELECT COUNT(*) FROM suggestions WHERE status = 'pending'")
	if err := row.Scan(&pending); err != nil {
		return nil, err
	}
	stats["pending_suggestions"] = pending

	return stats, nil
}
