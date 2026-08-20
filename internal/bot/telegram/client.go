package telegram

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"

	"github.com/TONresistor/gocoon-agent/internal/bot"
	tgb "github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"
)

type Adapter struct {
	tg          *tgb.Bot
	handler     *bot.Handler
	logger      *slog.Logger
	botID       int64
	botUsername string
	token       string
	poller      *Poller
}

func New(ctx context.Context, token string, handler *bot.Handler, offsets OffsetStore, logger *slog.Logger) (*Adapter, error) {
	if logger == nil {
		logger = slog.Default()
	}
	a := &Adapter{handler: handler, logger: logger, token: token}
	tg, err := tgb.New(token)
	if err != nil {
		return nil, fmt.Errorf("telegram: %w", err)
	}
	a.tg = tg

	me, err := tg.GetMe(ctx)
	if err != nil {
		return nil, fmt.Errorf("telegram: getMe: %w", err)
	}
	a.botID = me.ID
	a.botUsername = me.Username

	if _, cerr := tg.SetMyCommands(ctx, &tgb.SetMyCommandsParams{
		Commands: []models.BotCommand{
			{Command: "think", Description: "Toggle step-by-step reasoning on or off"},
			{Command: "wallet", Description: "Show the agent's TON wallet address and balance"},
			{Command: "reset", Description: "Clear this chat's conversation history"},
		},
	}); cerr != nil {
		logger.Warn("telegram: setMyCommands failed (autocomplete unavailable)", "err", cerr)
	}

	a.poller = NewPoller(token, handler, me.ID, me.Username, offsets, logger)

	return a, nil
}

func (a *Adapter) Run(ctx context.Context) error {
	return a.poller.Run(ctx)
}

func (a *Adapter) Username() string {
	return a.botUsername
}

func (a *Adapter) Send(ctx context.Context, chatID int64, text string, replyToMessageID int) error {
	body, mode := formatReply(text)
	params := &tgb.SendMessageParams{
		ChatID:    chatID,
		Text:      body,
		ParseMode: mode,
	}
	if replyToMessageID > 0 {
		params.ReplyParameters = &models.ReplyParameters{
			MessageID:                replyToMessageID,
			AllowSendingWithoutReply: true,
		}
	}
	_, err := a.tg.SendMessage(ctx, params)
	if err != nil && isParseError(err) {
		params.Text = stripMarkup(text)
		params.ParseMode = ""
		_, err = a.tg.SendMessage(ctx, params)
	}
	return err
}

func (a *Adapter) SendRichThinkingDraft(ctx context.Context, chatID int64, draftID int, statusText string) error {
	html := "<tg-thinking>" + escapeHTML(statusText) + "</tg-thinking>"
	_, err := a.callAPI(ctx, "sendRichMessageDraft", map[string]any{
		"chat_id":      chatID,
		"draft_id":     draftID,
		"rich_message": map[string]any{"html": html},
	})
	return err
}

func (a *Adapter) SendRichMessage(ctx context.Context, chatID int64, text string) error {
	body, _ := formatReply(text)
	_, err := a.callAPI(ctx, "sendRichMessage", map[string]any{
		"chat_id":      chatID,
		"rich_message": map[string]any{"html": body},
	})
	return err
}

func isParseError(err error) bool {
	if err == nil {
		return false
	}
	s := err.Error()
	return strings.Contains(s, "can't parse entities") ||
		strings.Contains(s, "can't find end") ||
		strings.Contains(s, "Unsupported start tag")
}

func (a *Adapter) Typing(ctx context.Context, chatID int64) error {
	_, err := a.tg.SendChatAction(ctx, &tgb.SendChatActionParams{
		ChatID: chatID,
		Action: models.ChatActionTyping,
	})
	return err
}

func (a *Adapter) SendPhotoBytes(ctx context.Context, chatID int64, data []byte, filename, caption string) error {
	_, err := a.tg.SendPhoto(ctx, &tgb.SendPhotoParams{
		ChatID:  chatID,
		Photo:   &models.InputFileUpload{Filename: filename, Data: bytes.NewReader(data)},
		Caption: caption,
	})
	return err
}

func (a *Adapter) BeginGuestImage(ctx context.Context, guestQueryID string) (string, error) {
	return a.poller.answerGuestQuery(ctx, guestQueryID, "Generating image…", "", nil)
}

// CompleteGuestImage uses Telegram itself as the short-lived media cache: the
// bot silently uploads the bytes to the caller's DM, uses the resulting file_id
// to replace the guest placeholder, then removes the cache message. Inline/guest
// messages cannot accept a fresh multipart upload directly.
func (a *Adapter) CompleteGuestImage(ctx context.Context, inlineMessageID string, cacheChatID int64, data []byte, filename, caption string) error {
	sent, err := a.tg.SendPhoto(ctx, &tgb.SendPhotoParams{
		ChatID:              cacheChatID,
		Photo:               &models.InputFileUpload{Filename: filename, Data: bytes.NewReader(data)},
		DisableNotification: true,
	})
	if err != nil {
		return fmt.Errorf("cache photo in caller DM: %w", err)
	}
	fileID := largestPhotoFileID(sent)
	if fileID == "" {
		return fmt.Errorf("cache photo in caller DM: Telegram returned no photo file_id")
	}
	media := map[string]any{"type": "photo", "media": fileID}
	if caption != "" {
		media["caption"] = caption
	}
	_, editErr := a.callAPI(ctx, "editMessageMedia", map[string]any{
		"inline_message_id": inlineMessageID,
		"media":             media,
	})
	if _, deleteErr := a.tg.DeleteMessage(ctx, &tgb.DeleteMessageParams{ChatID: cacheChatID, MessageID: sent.ID}); deleteErr != nil {
		a.logger.Warn("telegram: guest image cache cleanup failed", "chat", cacheChatID, "message", sent.ID, "err", deleteErr)
	}
	return editErr
}

func (a *Adapter) FailGuestImage(ctx context.Context, inlineMessageID, text string) error {
	return a.EditInlineMessageText(ctx, inlineMessageID, text)
}

func (a *Adapter) SendVoiceBytes(ctx context.Context, chatID int64, data []byte, filename string, replyTo int) error {
	params := &tgb.SendVoiceParams{
		ChatID: chatID,
		Voice:  &models.InputFileUpload{Filename: filename, Data: bytes.NewReader(data)},
	}
	if replyTo > 0 {
		params.ReplyParameters = &models.ReplyParameters{MessageID: replyTo, AllowSendingWithoutReply: true}
	}
	_, err := a.tg.SendVoice(ctx, params)
	return err
}

func (a *Adapter) AnswerGuestQuery(ctx context.Context, queryID, text string) error {
	body, mode := formatReply(text)
	if _, err := a.poller.answerGuestQuery(ctx, queryID, body, string(mode), nil); err != nil {

		if isParseError(err) {
			_, err = a.poller.answerGuestQuery(ctx, queryID, stripMarkup(text), "", nil)
			return err
		}
		return err
	}
	return nil
}

func (a *Adapter) AnswerGuestQueryWithKeyboard(ctx context.Context, queryID, text string, keyboard [][]bot.Button) (string, error) {
	body, mode := formatReply(text)
	inlineID, err := a.poller.answerGuestQuery(ctx, queryID, body, string(mode), keyboard)
	if err != nil && isParseError(err) {
		return a.poller.answerGuestQuery(ctx, queryID, stripMarkup(text), "", keyboard)
	}
	return inlineID, err
}

func (a *Adapter) SendBusiness(ctx context.Context, businessConnectionID string, chatID int64, text string, replyToMessageID int) error {
	body, mode := formatReply(text)
	params := map[string]any{
		"business_connection_id": businessConnectionID,
		"chat_id":                chatID,
		"text":                   body,
	}
	if mode != "" {
		params["parse_mode"] = mode
	}
	if replyToMessageID > 0 {
		params["reply_parameters"] = map[string]any{
			"message_id":                  replyToMessageID,
			"allow_sending_without_reply": true,
		}
	}
	if _, err := a.CallBusiness(ctx, "sendMessage", params); err != nil {
		if replyToMessageID > 0 && strings.Contains(err.Error(), "BUSINESS_PEER_INVALID") {
			delete(params, "reply_parameters")
			_, err = a.CallBusiness(ctx, "sendMessage", params)
		}
		if isParseError(err) {
			params["text"] = stripMarkup(text)
			delete(params, "parse_mode")
			_, err = a.CallBusiness(ctx, "sendMessage", params)
		}
		return err
	}
	return nil
}

func (a *Adapter) SendWithKeyboard(ctx context.Context, chatID int64, text string, keyboard [][]bot.Button, replyToMessageID int) (int, error) {
	body, mode := formatReply(text)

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

	params := map[string]any{
		"chat_id": chatID,
		"text":    body,
		"reply_markup": map[string]any{
			"inline_keyboard": rows,
		},
	}
	if mode != "" {
		params["parse_mode"] = string(mode)
	}
	if replyToMessageID > 0 {
		params["reply_parameters"] = map[string]any{
			"message_id":                  replyToMessageID,
			"allow_sending_without_reply": true,
		}
	}

	raw, err := a.CallBusiness(ctx, "sendMessage", params)
	if err != nil && isParseError(err) {
		params["text"] = stripMarkup(text)
		delete(params, "parse_mode")
		raw, err = a.CallBusiness(ctx, "sendMessage", params)
	}
	if err != nil {
		return 0, err
	}
	var sent struct {
		MessageID int `json:"message_id"`
	}
	if err := json.Unmarshal(raw, &sent); err != nil {
		return 0, fmt.Errorf("sendMessage: parse result: %w", err)
	}
	return sent.MessageID, nil
}

func (a *Adapter) AnswerCallbackQuery(ctx context.Context, callbackQueryID, text string) error {
	params := map[string]any{
		"callback_query_id": callbackQueryID,
	}
	if text != "" {
		params["text"] = text
	}
	_, err := a.CallBusiness(ctx, "answerCallbackQuery", params)
	return err
}

func (a *Adapter) EditMessageText(ctx context.Context, chatID int64, messageID int, text string) error {
	body, mode := formatReply(text)
	params := map[string]any{
		"chat_id":    chatID,
		"message_id": messageID,
		"text":       body,
	}
	if mode != "" {
		params["parse_mode"] = string(mode)
	}
	_, err := a.CallBusiness(ctx, "editMessageText", params)
	if err != nil && isParseError(err) {
		params["text"] = stripMarkup(text)
		delete(params, "parse_mode")
		_, err = a.CallBusiness(ctx, "editMessageText", params)
	}
	return err
}

func (a *Adapter) EditInlineMessageText(ctx context.Context, inlineMessageID, text string) error {
	body, mode := formatReply(text)
	params := map[string]any{
		"inline_message_id": inlineMessageID,
		"text":              body,
	}
	if mode != "" {
		params["parse_mode"] = string(mode)
	}
	_, err := a.CallBusiness(ctx, "editMessageText", params)
	if err != nil && isParseError(err) {
		params["text"] = stripMarkup(text)
		delete(params, "parse_mode")
		_, err = a.CallBusiness(ctx, "editMessageText", params)
	}
	return err
}
