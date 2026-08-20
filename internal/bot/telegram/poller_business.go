package telegram

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"

	"github.com/go-telegram/bot/models"

	"github.com/TONresistor/gocoon-agent/internal/bot"
)

func (p *Poller) dispatchBusinessConnection(ctx context.Context, raw json.RawMessage) {
	var bc models.BusinessConnection
	if err := json.Unmarshal(raw, &bc); err != nil {
		p.logger.Warn("poller: parse business_connection failed", "err", err)
		return
	}
	if err := p.handler.OnBusinessConnection(ctx, bot.BusinessConnectionUpdate{
		ID:         bc.ID,
		UserID:     bc.User.ID,
		UserChatID: bc.UserChatID,
		IsEnabled:  bc.IsEnabled,
	}); err != nil {
		p.logger.Error("poller: business connection handler error",
			"err", err, "connection_id", bc.ID, "user", bc.User.ID)
	}
}

func (p *Poller) dispatchBusinessMessage(ctx context.Context, raw json.RawMessage, edited bool) {
	var m models.Message
	if err := json.Unmarshal(raw, &m); err != nil {
		p.logger.Warn("poller: parse business_message failed", "err", err)
		return
	}
	var fromID int64
	if m.From != nil {
		fromID = m.From.ID
	}
	if m.BusinessConnectionID != "" {
		if bc, err := p.getBusinessConnection(ctx, m.BusinessConnectionID); err != nil {
			p.logger.Warn("poller: get business connection failed",
				"err", err, "connection_id", m.BusinessConnectionID)
		} else if err := p.handler.OnBusinessConnection(ctx, bot.BusinessConnectionUpdate{
			ID:         bc.ID,
			UserID:     bc.User.ID,
			UserChatID: bc.UserChatID,
			IsEnabled:  bc.IsEnabled,
		}); err != nil {
			p.logger.Error("poller: business connection refresh handler error",
				"err", err, "connection_id", bc.ID, "user", bc.User.ID)
		}
	}
	if edited {
		p.logger.Info("poller: edited business message",
			"connection_id", m.BusinessConnectionID, "chat", m.Chat.ID, "from", fromID, "message_id", m.ID)
		return
	}
	text := m.Text
	if text == "" {
		text = m.Caption
	}
	if err := p.handler.OnBusinessMessage(ctx, m.BusinessConnectionID, m.Chat.ID, fromID, m.ID, text); err != nil {
		p.logger.Error("poller: business message handler error",
			"err", err, "connection_id", m.BusinessConnectionID, "chat", m.Chat.ID)
	}
}

func (p *Poller) dispatchDeletedBusinessMessages(ctx context.Context, raw json.RawMessage) {
	var deleted models.BusinessMessagesDeleted
	if err := json.Unmarshal(raw, &deleted); err != nil {
		p.logger.Warn("poller: parse deleted_business_messages failed", "err", err)
		return
	}
	p.logger.Info("poller: deleted business messages",
		"connection_id", deleted.BusinessConnectionID, "chat", deleted.Chat.ID, "message_ids", deleted.MessageIDs)
}

func (p *Poller) getBusinessConnection(ctx context.Context, connectionID string) (*models.BusinessConnection, error) {
	body := map[string]any{"business_connection_id": connectionID}
	buf, _ := json.Marshal(body)
	endpoint := fmt.Sprintf("https://api.telegram.org/bot%s/getBusinessConnection",
		url.PathEscape(p.token))
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(buf))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := p.httpClient.Do(req)
	if err != nil {
		return nil, sanitizeTransportErr("getBusinessConnection", err)
	}
	defer func() { _ = resp.Body.Close() }()
	respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 256*1024))
	if resp.StatusCode/100 != 2 {
		return nil, fmt.Errorf("getBusinessConnection http %d: %s", resp.StatusCode, string(respBody))
	}
	var env struct {
		OK     bool                      `json:"ok"`
		Desc   string                    `json:"description"`
		Result models.BusinessConnection `json:"result"`
	}
	if err := json.Unmarshal(respBody, &env); err != nil {
		return nil, fmt.Errorf("getBusinessConnection decode: %w", err)
	}
	if !env.OK {
		return nil, fmt.Errorf("getBusinessConnection: %s", env.Desc)
	}
	return &env.Result, nil
}
