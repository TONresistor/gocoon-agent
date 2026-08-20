package telegram

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"

	"github.com/TONresistor/gocoon-agent/internal/bot"
)

func shortRandomID() string {
	var b [9]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "fallback"
	}
	return base64.RawURLEncoding.EncodeToString(b[:])
}

func (p *Poller) dispatchGuest(ctx context.Context, raw json.RawMessage) {

	p.logger.Debug("poller: guest_message raw", "json", string(raw))

	var gm guestMessage
	if err := json.Unmarshal(raw, &gm); err != nil {
		p.logger.Warn("poller: parse guest_message failed", "err", err)
		return
	}
	if gm.From == nil {
		p.logger.Warn("poller: guest_message has no From", "query_id", gm.GuestQueryID)
		return
	}
	in := guestIncoming(&gm, p.botID, p.botUsername)
	p.logger.Info("poller: guest query received",
		"query_id", gm.GuestQueryID,
		"from", gm.From.ID,
		"chat", gm.Chat.ID,
		"chat_type", gm.Chat.Type,
		"text", in.Text)
	if err := p.handler.OnMessage(ctx, in); err != nil {
		p.logger.Error("poller: guest handler error",
			"err", err, "query_id", gm.GuestQueryID)
	}
}

func guestIncoming(gm *guestMessage, botID int64, botUsername string) bot.Incoming {
	tr := extractTrigger(&gm.Message, botID, botUsername)
	return bot.Incoming{
		ChatID:          gm.Chat.ID,
		UserID:          gm.From.ID,
		ChatType:        bot.ChatType(string(gm.Chat.Type)),
		MessageID:       gm.ID,
		Text:            tr.cleanedText,
		BotMentioned:    tr.mentioned,
		RepliedToBotMsg: tr.repliedToBotMsg,
		IsGuest:         true,
		GuestQueryID:    gm.GuestQueryID,
		MediaFileID:     largestPhotoFileID(&gm.Message),
	}
}

func (p *Poller) answerGuestQuery(ctx context.Context, queryID, text, parseMode string, keyboard [][]bot.Button) (string, error) {

	inputMsg := map[string]any{
		"message_text": text,
	}
	if parseMode != "" {
		inputMsg["parse_mode"] = parseMode
	}
	result := map[string]any{
		"id":                    shortRandomID(),
		"type":                  "article",
		"title":                 "Reply",
		"input_message_content": inputMsg,
	}
	if len(keyboard) > 0 {
		rows := make([][]map[string]string, len(keyboard))
		for i, row := range keyboard {
			cells := make([]map[string]string, len(row))
			for j, btn := range row {
				cells[j] = map[string]string{
					"text":          btn.Text,
					"callback_data": btn.Data,
				}
			}
			rows[i] = cells
		}
		result["reply_markup"] = map[string]any{
			"inline_keyboard": rows,
		}
	}
	body := map[string]any{
		"guest_query_id": queryID,
		"result":         result,
	}
	buf, _ := json.Marshal(body)
	endpoint := fmt.Sprintf("https://api.telegram.org/bot%s/answerGuestQuery",
		url.PathEscape(p.token))
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(buf))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := p.httpClient.Do(req)
	if err != nil {
		return "", sanitizeTransportErr("answerGuestQuery", err)
	}
	defer func() { _ = resp.Body.Close() }()
	respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 256*1024))
	if resp.StatusCode/100 != 2 {
		return "", fmt.Errorf("answerGuestQuery http %d: %s", resp.StatusCode, string(respBody))
	}
	var env struct {
		OK     bool   `json:"ok"`
		Desc   string `json:"description"`
		Result struct {
			InlineMessageID string `json:"inline_message_id"`
		} `json:"result"`
	}
	if err := json.Unmarshal(respBody, &env); err != nil {
		return "", fmt.Errorf("answerGuestQuery decode: %w", err)
	}
	if !env.OK {
		return "", fmt.Errorf("answerGuestQuery: %s", env.Desc)
	}
	return env.Result.InlineMessageID, nil
}
