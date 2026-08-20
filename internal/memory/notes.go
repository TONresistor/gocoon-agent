package memory

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"
)

type Note struct {
	Key       string
	Value     string
	Tags      []string
	CreatedAt time.Time
	UpdatedAt time.Time
}

func (s *Store) SetNote(ctx context.Context, key, value string, tags []string) error {
	key = strings.TrimSpace(key)
	if key == "" {
		return fmt.Errorf("memory: empty key")
	}
	tagsStr := normalizeTags(tags)
	now := time.Now().UnixMilli()
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO notes(key, value, tags, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?)
		ON CONFLICT(key) DO UPDATE SET
		  value = excluded.value,
		  tags = excluded.tags,
		  updated_at = excluded.updated_at
	`, key, value, tagsStr, now, now)
	if err != nil {
		return fmt.Errorf("memory: set note: %w", err)
	}
	return nil
}

func (s *Store) GetNote(ctx context.Context, key string) (Note, bool, error) {
	row := s.db.QueryRowContext(ctx, `
		SELECT key, value, tags, created_at, updated_at FROM notes WHERE key = ?
	`, key)
	var n Note
	var tags string
	var created, updated int64
	if err := row.Scan(&n.Key, &n.Value, &tags, &created, &updated); err != nil {
		if strings.Contains(err.Error(), "no rows") {
			return Note{}, false, nil
		}
		return Note{}, false, fmt.Errorf("memory: get note: %w", err)
	}
	n.Tags = splitTags(tags)
	n.CreatedAt = time.UnixMilli(created)
	n.UpdatedAt = time.UnixMilli(updated)
	return n, true, nil
}

func (s *Store) SearchNotes(ctx context.Context, query string, limit int) ([]Note, error) {
	if limit <= 0 {
		limit = 10
	}
	query = strings.TrimSpace(strings.ToLower(query))

	var rows = make([]Note, 0, limit)
	var sqlQuery string
	var args []any
	if query == "" {
		sqlQuery = `SELECT key, value, tags, created_at, updated_at FROM notes
		            ORDER BY updated_at DESC LIMIT ?`
		args = []any{limit}
	} else {

		sqlQuery = `SELECT key, value, tags, created_at, updated_at FROM notes
		            WHERE LOWER(value) LIKE ?
		               OR LOWER(key)   LIKE ?
		               OR (' ' || LOWER(tags) || ' ') LIKE ?
		            ORDER BY updated_at DESC LIMIT ?`
		like := "%" + query + "%"
		tagLike := "% " + query + " %"
		args = []any{like, like, tagLike, limit}
	}
	r, err := s.db.QueryContext(ctx, sqlQuery, args...)
	if err != nil {
		return nil, fmt.Errorf("memory: search: %w", err)
	}
	defer func() { _ = r.Close() }()
	for r.Next() {
		var n Note
		var tags string
		var created, updated int64
		if err := r.Scan(&n.Key, &n.Value, &tags, &created, &updated); err != nil {
			return nil, fmt.Errorf("memory: scan note: %w", err)
		}
		n.Tags = splitTags(tags)
		n.CreatedAt = time.UnixMilli(created)
		n.UpdatedAt = time.UnixMilli(updated)
		rows = append(rows, n)
	}
	return rows, r.Err()
}

func (s *Store) DeleteNote(ctx context.Context, key string) (bool, error) {
	res, err := s.db.ExecContext(ctx, `DELETE FROM notes WHERE key = ?`, key)
	if err != nil {
		return false, fmt.Errorf("memory: delete note: %w", err)
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

func normalizeTags(tags []string) string {
	seen := make(map[string]struct{})
	clean := make([]string, 0, len(tags))
	for _, t := range tags {
		t = strings.ToLower(strings.TrimSpace(t))
		t = strings.ReplaceAll(t, " ", "_")
		if t == "" {
			continue
		}
		if _, ok := seen[t]; ok {
			continue
		}
		seen[t] = struct{}{}
		clean = append(clean, t)
	}
	sort.Strings(clean)
	return strings.Join(clean, " ")
}

func splitTags(s string) []string {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	return strings.Fields(s)
}
