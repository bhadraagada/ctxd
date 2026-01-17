package session

import (
	"database/sql"
	"encoding/json"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

// SQLiteStore persists sessions to SQLite.
type SQLiteStore struct {
	db     *sql.DB
	memory *Store // In-memory store for fast access
}

// NewSQLiteStore creates a new SQLite-backed session store.
func NewSQLiteStore(dbPath string) (*SQLiteStore, error) {
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, err
	}

	store := &SQLiteStore{
		db:     db,
		memory: NewStore(),
	}

	if err := store.init(); err != nil {
		db.Close()
		return nil, err
	}

	// Load active sessions into memory
	if err := store.loadActiveSessions(); err != nil {
		db.Close()
		return nil, err
	}

	return store, nil
}

func (s *SQLiteStore) init() error {
	schema := `
	CREATE TABLE IF NOT EXISTS sessions (
		id TEXT PRIMARY KEY,
		tool TEXT NOT NULL,
		repo TEXT,
		branch TEXT,
		status TEXT DEFAULT 'active',
		started_at DATETIME DEFAULT CURRENT_TIMESTAMP,
		updated_at DATETIME DEFAULT CURRENT_TIMESTAMP,
		data JSON
	);

	CREATE INDEX IF NOT EXISTS idx_sessions_repo ON sessions(repo);
	CREATE INDEX IF NOT EXISTS idx_sessions_tool ON sessions(tool);
	CREATE INDEX IF NOT EXISTS idx_sessions_status ON sessions(status);
	CREATE INDEX IF NOT EXISTS idx_sessions_updated ON sessions(updated_at DESC);
	`
	_, err := s.db.Exec(schema)
	return err
}

func (s *SQLiteStore) loadActiveSessions() error {
	rows, err := s.db.Query(`
		SELECT id, tool, repo, branch, status, started_at, updated_at, data 
		FROM sessions 
		WHERE status = 'active' OR updated_at > datetime('now', '-24 hours')
		ORDER BY updated_at DESC
	`)
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var id, tool, status string
		var repo, branch sql.NullString
		var startedAt, updatedAt time.Time
		var dataJSON []byte

		if err := rows.Scan(&id, &tool, &repo, &branch, &status, &startedAt, &updatedAt, &dataJSON); err != nil {
			continue
		}

		session := &Session{
			ID:        id,
			Tool:      tool,
			Repo:      repo.String,
			Branch:    branch.String,
			Status:    status,
			StartedAt: startedAt,
			UpdatedAt: updatedAt,
		}

		if len(dataJSON) > 0 {
			json.Unmarshal(dataJSON, session)
		}

		// Add to memory store
		s.memory.mu.Lock()
		s.memory.sessions[id] = session
		if repo.String != "" {
			s.memory.byRepo[repo.String] = append(s.memory.byRepo[repo.String], id)
		}
		s.memory.byTool[tool] = append(s.memory.byTool[tool], id)
		s.memory.mu.Unlock()
	}

	return nil
}

// Push updates or creates a session.
func (s *SQLiteStore) Push(push *SessionPush) (*Session, error) {
	// Update memory store first (fast)
	session, err := s.memory.Push(push)
	if err != nil {
		return nil, err
	}

	// Persist to SQLite (async-safe)
	go s.persist(session)

	return session, nil
}

func (s *SQLiteStore) persist(session *Session) error {
	dataJSON, err := json.Marshal(session)
	if err != nil {
		return err
	}

	_, err = s.db.Exec(`
		INSERT INTO sessions (id, tool, repo, branch, status, started_at, updated_at, data)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			status = excluded.status,
			updated_at = excluded.updated_at,
			data = excluded.data
	`, session.ID, session.Tool, session.Repo, session.Branch, session.Status,
		session.StartedAt, session.UpdatedAt, dataJSON)

	return err
}

// GetContext returns merged context for a tool/repo.
func (s *SQLiteStore) GetContext(req *ContextRequest) (*ContextResponse, error) {
	return s.memory.GetContext(req)
}

// GetSession returns a specific session by ID or ID prefix.
func (s *SQLiteStore) GetSession(id string) *Session {
	// Try exact match in memory first
	if sess := s.memory.GetSession(id); sess != nil {
		return sess
	}

	// Try prefix match in memory
	if len(id) >= 6 {
		s.memory.mu.RLock()
		for fullID, sess := range s.memory.sessions {
			if strings.HasPrefix(fullID, id) {
				s.memory.mu.RUnlock()
				return sess
			}
		}
		s.memory.mu.RUnlock()
	}

	// Fall back to database - try exact match first
	var foundID, tool, status string
	var repo, branch sql.NullString
	var startedAt, updatedAt time.Time
	var dataJSON []byte

	err := s.db.QueryRow(`
		SELECT id, tool, repo, branch, status, started_at, updated_at, data 
		FROM sessions WHERE id = ?
	`, id).Scan(&foundID, &tool, &repo, &branch, &status, &startedAt, &updatedAt, &dataJSON)

	if err != nil {
		// Try prefix match in database
		err = s.db.QueryRow(`
			SELECT id, tool, repo, branch, status, started_at, updated_at, data 
			FROM sessions WHERE id LIKE ? || '%' ORDER BY updated_at DESC LIMIT 1
		`, id).Scan(&foundID, &tool, &repo, &branch, &status, &startedAt, &updatedAt, &dataJSON)
		if err != nil {
			return nil
		}
	}

	session := &Session{
		ID:        foundID,
		Tool:      tool,
		Repo:      repo.String,
		Branch:    branch.String,
		Status:    status,
		StartedAt: startedAt,
		UpdatedAt: updatedAt,
	}

	if len(dataJSON) > 0 {
		json.Unmarshal(dataJSON, session)
	}

	return session
}

// ListSessions returns sessions optionally filtered by repo/tool.
func (s *SQLiteStore) ListSessions(repo, tool string, limit int) []*Session {
	return s.memory.ListSessions(repo, tool, limit)
}

// Subscribe returns a channel that receives session updates for a repo.
func (s *SQLiteStore) Subscribe(repo string) chan *Session {
	return s.memory.Subscribe(repo)
}

// Unsubscribe removes a subscription.
func (s *SQLiteStore) Unsubscribe(repo string, ch chan *Session) {
	s.memory.Unsubscribe(repo, ch)
}

// EndSession marks a session as completed.
func (s *SQLiteStore) EndSession(id string) error {
	// Find the full ID first
	fullID := id
	s.memory.mu.Lock()
	if sess := s.memory.sessions[id]; sess != nil {
		sess.Status = "completed"
		sess.UpdatedAt = time.Now()
	} else {
		// Try prefix match
		for fid, sess := range s.memory.sessions {
			if strings.HasPrefix(fid, id) {
				fullID = fid
				sess.Status = "completed"
				sess.UpdatedAt = time.Now()
				break
			}
		}
	}
	s.memory.mu.Unlock()

	_, err := s.db.Exec(`
		UPDATE sessions SET status = 'completed', updated_at = CURRENT_TIMESTAMP
		WHERE id = ? OR id LIKE ? || '%'
	`, fullID, id)
	return err
}

// Close closes the database connection.
func (s *SQLiteStore) Close() error {
	return s.db.Close()
}

// Stats returns session statistics.
func (s *SQLiteStore) Stats() (map[string]interface{}, error) {
	var total, active int

	s.db.QueryRow(`SELECT COUNT(*) FROM sessions`).Scan(&total)
	s.db.QueryRow(`SELECT COUNT(*) FROM sessions WHERE status = 'active'`).Scan(&active)

	return map[string]interface{}{
		"total_sessions":  total,
		"active_sessions": active,
	}, nil
}
