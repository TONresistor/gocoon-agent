package memory

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"time"

	_ "modernc.org/sqlite"
)

type Role string

const (
	RoleUser      Role = "user"
	RoleAssistant Role = "assistant"
	RoleSystem    Role = "system"
)

func (r Role) valid() bool {
	switch r {
	case RoleUser, RoleAssistant, RoleSystem:
		return true
	}
	return false
}

type Message struct {
	SessionKey string
	Role       Role
	Content    string
	CreatedAt  time.Time
}

type Store struct {
	db *sql.DB
}

func Open(path string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, fmt.Errorf("memory: mkdir: %w", err)
	}

	dsn := fmt.Sprintf("file:%s?_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)&_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)&_pragma=wal_autocheckpoint(256)&_pragma=journal_size_limit(2097152)", path)
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("memory: open: %w", err)
	}

	db.SetMaxOpenConns(1)

	for i, m := range []string{migration0001, migration0002, migration0003, migration0004, migration0005} {
		if _, err := db.Exec(m); err != nil {
			_ = db.Close()
			return nil, fmt.Errorf("memory: migrate %d: %w", i+1, err)
		}
	}
	if err := addSessionKeyColumn(db); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("memory: migrate 6 (session_key): %w", err)
	}
	if _, err := db.Exec(migration0006); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("memory: migrate 6 (index): %w", err)
	}
	if _, err := db.Exec(migration0007); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("memory: migrate 7 (drop dead index): %w", err)
	}
	return &Store{db: db}, nil
}

func addSessionKeyColumn(db *sql.DB) error {
	var n int
	if err := db.QueryRow(
		`SELECT COUNT(*) FROM pragma_table_info('messages') WHERE name = 'session_key'`,
	).Scan(&n); err != nil {
		return fmt.Errorf("probe column: %w", err)
	}
	if n > 0 {
		return nil
	}
	if _, err := db.Exec(`ALTER TABLE messages ADD COLUMN session_key TEXT NOT NULL DEFAULT ''`); err != nil {
		return fmt.Errorf("add column: %w", err)
	}

	if _, err := db.Exec(`UPDATE messages SET session_key = 'dm:' || user_id WHERE session_key = ''`); err != nil {
		return fmt.Errorf("backfill: %w", err)
	}
	return nil
}

const PrefThinking = "thinking"

func (s *Store) GetPref(ctx context.Context, userID int64, key, def string) (string, error) {
	var v string
	err := s.db.QueryRowContext(ctx,
		`SELECT value FROM user_prefs WHERE user_id = ? AND key = ?`,
		userID, key).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return def, nil
	}
	if err != nil {
		return "", fmt.Errorf("memory: getpref: %w", err)
	}
	return v, nil
}

func (s *Store) SetPref(ctx context.Context, userID int64, key, value string) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO user_prefs(user_id, key, value) VALUES (?, ?, ?)
		   ON CONFLICT(user_id, key) DO UPDATE SET value = excluded.value`,
		userID, key, value)
	if err != nil {
		return fmt.Errorf("memory: setpref: %w", err)
	}
	return nil
}

func (s *Store) GetThinking(ctx context.Context, userID int64) (bool, error) {
	v, err := s.GetPref(ctx, userID, PrefThinking, "1")
	if err != nil {
		return true, err
	}
	return v == "1", nil
}

func (s *Store) SetThinking(ctx context.Context, userID int64, on bool) error {
	v := "0"
	if on {
		v = "1"
	}
	return s.SetPref(ctx, userID, PrefThinking, v)
}

const prefPollerOffset = "poller_offset"

func (s *Store) GetPollerOffset(ctx context.Context) (int64, error) {
	v, err := s.GetPref(ctx, 0, prefPollerOffset, "0")
	if err != nil {
		return 0, err
	}
	n, perr := strconv.ParseInt(v, 10, 64)
	if perr != nil {
		return 0, nil
	}
	return n, nil
}

func (s *Store) SetPollerOffset(ctx context.Context, offset int64) error {
	return s.SetPref(ctx, 0, prefPollerOffset, strconv.FormatInt(offset, 10))
}

func (s *Store) Close() error { return s.db.Close() }

func (s *Store) Append(ctx context.Context, sessionKey string, role Role, content string) error {
	if !role.valid() {
		return fmt.Errorf("memory: invalid role %q", role)
	}

	_, err := s.db.ExecContext(ctx,
		`INSERT INTO messages(user_id, session_key, role, content, created_at) VALUES (?, ?, ?, ?, ?)`,
		0, sessionKey, string(role), content, time.Now().UnixMilli())
	if err != nil {
		return fmt.Errorf("memory: append: %w", err)
	}
	return nil
}

func (s *Store) PruneMessages(ctx context.Context, keepPerSession int) (int64, error) {
	if keepPerSession < 1 {
		return 0, nil
	}
	res, err := s.db.ExecContext(ctx, `
		DELETE FROM messages
		WHERE id IN (
		  SELECT id FROM (
		    SELECT id, ROW_NUMBER() OVER (
		      PARTITION BY session_key ORDER BY created_at DESC, id DESC
		    ) AS rn
		    FROM messages
		  ) WHERE rn > ?
		)`, keepPerSession)
	if err != nil {
		return 0, fmt.Errorf("memory: prune messages: %w", err)
	}
	n, _ := res.RowsAffected()

	if n > 0 {
		_, _ = s.db.ExecContext(ctx, `PRAGMA wal_checkpoint(TRUNCATE)`)
	}
	return n, nil
}

func (s *Store) Clear(ctx context.Context, sessionKey string) (int64, error) {
	res, err := s.db.ExecContext(ctx, `DELETE FROM messages WHERE session_key = ?`, sessionKey)
	if err != nil {
		return 0, fmt.Errorf("memory: clear: %w", err)
	}
	n, _ := res.RowsAffected()
	return n, nil
}

func (s *Store) Recent(ctx context.Context, sessionKey string, limit int) ([]Message, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT session_key, role, content, created_at
		   FROM messages
		   WHERE session_key = ?
		   ORDER BY created_at DESC, id DESC
		   LIMIT ?`,
		sessionKey, limit)
	if err != nil {
		return nil, fmt.Errorf("memory: recent: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var reversed []Message
	for rows.Next() {
		var m Message
		var role string
		var ms int64
		if err := rows.Scan(&m.SessionKey, &role, &m.Content, &ms); err != nil {
			return nil, fmt.Errorf("memory: scan: %w", err)
		}
		m.Role = Role(role)
		m.CreatedAt = time.UnixMilli(ms)
		reversed = append(reversed, m)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	out := make([]Message, len(reversed))
	for i, m := range reversed {
		out[len(reversed)-1-i] = m
	}
	return out, nil
}
