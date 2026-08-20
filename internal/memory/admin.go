package memory

import (
	"context"
	"fmt"
	"strconv"
	"strings"
)

const adminChatIDKey = "admin_chat_id"

func (s *Store) GetAdminChatID(ctx context.Context) (int64, bool, error) {
	n, ok, err := s.GetNote(ctx, adminChatIDKey)
	if err != nil || !ok {
		return 0, ok, err
	}
	id, perr := strconv.ParseInt(strings.TrimSpace(n.Value), 10, 64)
	if perr != nil || id <= 0 {
		return 0, false, fmt.Errorf("memory: bad admin_chat_id stored value %q: %w", n.Value, perr)
	}
	return id, true, nil
}

func (s *Store) SetAdminChatID(ctx context.Context, chatID int64) error {
	return s.SetNote(ctx, adminChatIDKey, fmt.Sprintf("%d", chatID), []string{"system"})
}

func (s *Store) DeleteAdminChatID(ctx context.Context) (bool, error) {
	return s.DeleteNote(ctx, adminChatIDKey)
}
