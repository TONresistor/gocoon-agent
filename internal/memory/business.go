package memory

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

const businessConnectionKey = "telegram_business_connection"

type BusinessConnection struct {
	ID         string `json:"id"`
	UserID     int64  `json:"user_id"`
	UserChatID int64  `json:"user_chat_id"`
	IsEnabled  bool   `json:"is_enabled"`
}

func (s *Store) SetBusinessConnection(ctx context.Context, id string, userID, userChatID int64, isEnabled bool) error {
	id = strings.TrimSpace(id)
	if id == "" {
		return fmt.Errorf("memory: empty business connection id")
	}
	b, err := json.Marshal(BusinessConnection{
		ID:         id,
		UserID:     userID,
		UserChatID: userChatID,
		IsEnabled:  isEnabled,
	})
	if err != nil {
		return fmt.Errorf("memory: marshal business connection: %w", err)
	}
	return s.SetNote(ctx, businessConnectionKey, string(b), []string{"system", "telegram", "business"})
}

func (s *Store) GetBusinessConnectionID(ctx context.Context) (string, bool, error) {
	n, ok, err := s.GetNote(ctx, businessConnectionKey)
	if err != nil || !ok {
		return "", ok, err
	}
	var bc BusinessConnection
	if err := json.Unmarshal([]byte(n.Value), &bc); err != nil {
		return "", false, fmt.Errorf("memory: bad business connection value: %w", err)
	}
	if !bc.IsEnabled || strings.TrimSpace(bc.ID) == "" {
		return "", false, nil
	}
	return bc.ID, true, nil
}

func (s *Store) DeleteBusinessConnection(ctx context.Context) (bool, error) {
	return s.DeleteNote(ctx, businessConnectionKey)
}
