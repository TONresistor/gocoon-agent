package telegram

import (
	"context"
	"encoding/json"

	"github.com/TONresistor/gocoon-agent/internal/bot"
)

type callbackQueryRaw struct {
	ID   string `json:"id"`
	From struct {
		ID int64 `json:"id"`
	} `json:"from"`
	Message *struct {
		MessageID int `json:"message_id"`
		Chat      struct {
			ID   int64  `json:"id"`
			Type string `json:"type"`
		} `json:"chat"`
		Text string `json:"text,omitempty"`
	} `json:"message,omitempty"`
	InlineMessageID string `json:"inline_message_id,omitempty"`
	Data            string `json:"data,omitempty"`
}

func (p *Poller) dispatchCallback(ctx context.Context, raw json.RawMessage) {
	var cq callbackQueryRaw
	if err := json.Unmarshal(raw, &cq); err != nil {
		p.logger.Warn("poller: parse callback_query failed", "err", err)
		return
	}
	if cq.ID == "" || cq.From.ID == 0 {
		p.logger.Warn("poller: callback_query missing id or from")
		return
	}
	in := bot.CallbackQuery{
		ID:              cq.ID,
		UserID:          cq.From.ID,
		InlineMessageID: cq.InlineMessageID,
		Data:            cq.Data,
	}
	if cq.Message != nil {
		in.ChatID = cq.Message.Chat.ID
		in.ChatType = bot.ChatType(cq.Message.Chat.Type)
		in.MessageID = cq.Message.MessageID
		in.Text = cq.Message.Text
	}
	p.logger.Info("poller: callback_query received",
		"id", cq.ID, "user", cq.From.ID, "chat", in.ChatID,
		"message_id", in.MessageID, "inline_message_id", in.InlineMessageID,
		"data", cq.Data)
	if err := p.handler.OnCallbackQuery(ctx, in); err != nil {
		p.logger.Error("poller: callback handler error",
			"err", err, "data", cq.Data)
	}
}
