package memory

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

type PendingAction struct {
	ToolName  string
	ToolArgs  json.RawMessage
	CreatedAt time.Time
}

func (s *Store) SetPendingAction(ctx context.Context, chatID, messageID int64, buttonData, toolName string, toolArgs json.RawMessage) error {
	if buttonData == "" {
		return fmt.Errorf("memory: empty button_data")
	}
	if toolName == "" {
		return fmt.Errorf("memory: empty tool_name")
	}
	args := string(toolArgs)
	if args == "" {
		args = "{}"
	}
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO pending_actions(chat_id, message_id, button_data, tool_name, tool_args, created_at)
		VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT(chat_id, message_id, button_data) DO UPDATE SET
		  tool_name  = excluded.tool_name,
		  tool_args  = excluded.tool_args,
		  created_at = excluded.created_at
	`, chatID, messageID, buttonData, toolName, args, time.Now().UnixMilli())
	if err != nil {
		return fmt.Errorf("memory: set pending action: %w", err)
	}
	return nil
}

func (s *Store) GetPendingAction(ctx context.Context, chatID, messageID int64, buttonData string) (PendingAction, bool, error) {
	row := s.db.QueryRowContext(ctx, `
		SELECT tool_name, tool_args, created_at
		  FROM pending_actions
		 WHERE chat_id = ? AND message_id = ? AND button_data = ?
	`, chatID, messageID, buttonData)
	var p PendingAction
	var args string
	var created int64
	if err := row.Scan(&p.ToolName, &args, &created); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return PendingAction{}, false, nil
		}
		return PendingAction{}, false, fmt.Errorf("memory: get pending action: %w", err)
	}
	p.ToolArgs = json.RawMessage(args)
	p.CreatedAt = time.UnixMilli(created)
	return p, true, nil
}

func (s *Store) DeletePendingActionsByMessage(ctx context.Context, chatID, messageID int64) (int64, error) {
	res, err := s.db.ExecContext(ctx,
		`DELETE FROM pending_actions WHERE chat_id = ? AND message_id = ?`,
		chatID, messageID)
	if err != nil {
		return 0, fmt.Errorf("memory: delete pending actions: %w", err)
	}
	n, _ := res.RowsAffected()
	return n, nil
}

func (s *Store) SweepPendingActions(ctx context.Context, olderThan time.Duration) (int64, error) {
	cutoff := time.Now().Add(-olderThan).UnixMilli()
	res, err := s.db.ExecContext(ctx,
		`DELETE FROM pending_actions WHERE created_at < ?`, cutoff)
	if err != nil {
		return 0, fmt.Errorf("memory: sweep pending actions: %w", err)
	}
	n, _ := res.RowsAffected()
	return n, nil
}

func (s *Store) SetPendingInlineAction(ctx context.Context, inlineMessageID, buttonData, toolName string, toolArgs json.RawMessage) error {
	if inlineMessageID == "" {
		return fmt.Errorf("memory: empty inline_message_id")
	}
	if buttonData == "" {
		return fmt.Errorf("memory: empty button_data")
	}
	if toolName == "" {
		return fmt.Errorf("memory: empty tool_name")
	}
	args := string(toolArgs)
	if args == "" {
		args = "{}"
	}
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO pending_inline_actions(inline_message_id, button_data, tool_name, tool_args, created_at)
		VALUES (?, ?, ?, ?, ?)
		ON CONFLICT(inline_message_id, button_data) DO UPDATE SET
		  tool_name  = excluded.tool_name,
		  tool_args  = excluded.tool_args,
		  created_at = excluded.created_at
	`, inlineMessageID, buttonData, toolName, args, time.Now().UnixMilli())
	if err != nil {
		return fmt.Errorf("memory: set pending inline action: %w", err)
	}
	return nil
}

func (s *Store) GetPendingInlineAction(ctx context.Context, inlineMessageID, buttonData string) (PendingAction, bool, error) {
	row := s.db.QueryRowContext(ctx, `
		SELECT tool_name, tool_args, created_at
		  FROM pending_inline_actions
		 WHERE inline_message_id = ? AND button_data = ?
	`, inlineMessageID, buttonData)
	var p PendingAction
	var args string
	var created int64
	if err := row.Scan(&p.ToolName, &args, &created); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return PendingAction{}, false, nil
		}
		return PendingAction{}, false, fmt.Errorf("memory: get pending inline action: %w", err)
	}
	p.ToolArgs = json.RawMessage(args)
	p.CreatedAt = time.UnixMilli(created)
	return p, true, nil
}

func (s *Store) DeletePendingInlineActions(ctx context.Context, inlineMessageID string) (int64, error) {
	res, err := s.db.ExecContext(ctx,
		`DELETE FROM pending_inline_actions WHERE inline_message_id = ?`,
		inlineMessageID)
	if err != nil {
		return 0, fmt.Errorf("memory: delete pending inline actions: %w", err)
	}
	n, _ := res.RowsAffected()
	return n, nil
}

func (s *Store) SweepPendingInlineActions(ctx context.Context, olderThan time.Duration) (int64, error) {
	cutoff := time.Now().Add(-olderThan).UnixMilli()
	res, err := s.db.ExecContext(ctx,
		`DELETE FROM pending_inline_actions WHERE created_at < ?`, cutoff)
	if err != nil {
		return 0, fmt.Errorf("memory: sweep pending inline actions: %w", err)
	}
	n, _ := res.RowsAffected()
	return n, nil
}
