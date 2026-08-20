package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/sashabaranov/go-openai"

	"github.com/TONresistor/gocoon-agent/internal/bot"
	"github.com/TONresistor/gocoon-agent/internal/toolcontext"
)

type MessageDispatcher interface {
	Send(ctx context.Context, chatID int64, text string, replyToMessageID int) error
	SendWithKeyboard(ctx context.Context, chatID int64, text string, keyboard [][]bot.Button, replyToMessageID int) (messageID int, err error)
	AnswerGuestQueryWithKeyboard(ctx context.Context, queryID, text string, keyboard [][]bot.Button) (inlineMessageID string, err error)
}

type PendingActionStore interface {
	SetPendingAction(ctx context.Context, chatID, messageID int64, buttonData, toolName string, toolArgs json.RawMessage) error
	SetPendingInlineAction(ctx context.Context, inlineMessageID, buttonData, toolName string, toolArgs json.RawMessage) error
}

type TelegramSendMessage struct {
	d     MessageDispatcher
	store PendingActionStore
}

func NewTelegramSendMessage(d MessageDispatcher, store PendingActionStore) *TelegramSendMessage {
	return &TelegramSendMessage{d: d, store: store}
}

func (TelegramSendMessage) Name() string   { return "telegram_send_message" }
func (TelegramSendMessage) Tags() []string { return []string{"telegram", "write"} }

func (TelegramSendMessage) Spec() openai.Tool {
	return openai.Tool{
		Type: openai.ToolTypeFunction,
		Function: &openai.FunctionDefinition{
			Name: "telegram_send_message",
			Description: "Send a Telegram message to a known chat (DM or group), or answer the current guest-mode query. For normal chats, set chat_id to a numeric Telegram identifier (negative for groups). You can only message chats the bot has previously interacted with — the bot cannot DM strangers. In guest mode, set guest_query_id from the Current conversation block instead of chat_id; the reply is sent with answerGuestQuery because the bot is not a chat member.\n\n" +
				"Optional `buttons` attaches an inline keyboard (rows × buttons). For each button:\n" +
				"  - `text`: visible label\n" +
				"  - `data`: short callback_data (≤ 64 bytes, keep it 1-3 chars)\n" +
				"  - `action`: optional. When set, clicking that button executes the named tool with the given args DIRECTLY (no further LLM round-trip). Use this for confirmable destructive actions like ton_send.\n" +
				"  - When `action` is omitted, the click is re-injected as a fresh user turn into the conversation, and you'll get a chance to react.\n\n" +
				"Pattern: a 'Yes/No' confirmation for an action you have all the args for → set action on Yes, leave No without action. A 'Pick a preference' question → leave all buttons actionless.",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"chat_id": map[string]any{
						"type":        "string",
						"description": "Numeric Telegram chat_id as a string (e.g. \"123456789\" for a DM, \"-1001234567890\" for a supergroup).",
					},
					"guest_query_id": map[string]any{
						"type":        "string",
						"description": "Guest-mode query id from the Current conversation block. Use this instead of chat_id when mode is guest.",
					},
					"text": map[string]any{
						"type":        "string",
						"description": "Message body. Plain text recommended. Telegram's 4096-char limit applies.",
					},
					"buttons": map[string]any{
						"type":        "array",
						"description": "Optional inline keyboard, as rows of buttons.",
						"items": map[string]any{
							"type": "array",
							"items": map[string]any{
								"type": "object",
								"properties": map[string]any{
									"text": map[string]any{
										"type":        "string",
										"description": "Visible button label.",
									},
									"data": map[string]any{
										"type":        "string",
										"description": "Short callback_data identifying this button (≤ 64 bytes).",
									},
									"action": map[string]any{
										"type":        "object",
										"description": "Optional. When set, clicking executes the tool directly without LLM round-trip.",
										"properties": map[string]any{
											"tool": map[string]any{
												"type":        "string",
												"description": "Tool name to execute on click (e.g. \"ton_send\").",
											},
											"args": map[string]any{
												"type":        "object",
												"description": "Tool arguments as a JSON object — must be fully resolved at send time.",
											},
										},
										"required": []string{"tool", "args"},
									},
								},
								"required": []string{"text", "data"},
							},
						},
					},
				},
				"required": []string{"text"},
			},
		},
	}
}

type buttonArg struct {
	Text   string           `json:"text"`
	Data   string           `json:"data"`
	Action *buttonActionArg `json:"action,omitempty"`
}

type buttonActionArg struct {
	Tool string          `json:"tool"`
	Args json.RawMessage `json:"args"`
}

func (t *TelegramSendMessage) Execute(ctx context.Context, args json.RawMessage) (string, error) {
	var p struct {
		ChatID       string          `json:"chat_id"`
		GuestQueryID string          `json:"guest_query_id"`
		Text         string          `json:"text"`
		Buttons      json.RawMessage `json:"buttons,omitempty"`
	}
	if err := json.Unmarshal(args, &p); err != nil {
		return "", fmt.Errorf("telegram_send_message: invalid arguments: %w", err)
	}
	if strings.TrimSpace(p.Text) == "" {
		return "", fmt.Errorf("telegram_send_message: empty text")
	}
	buttons, err := parseButtons(p.Buttons)
	if err != nil {
		return "", err
	}
	perm, ok := toolcontext.PermissionFrom(ctx)
	if !ok {
		return "", fmt.Errorf("telegram_send_message: missing caller authorization context")
	}
	if !perm.IsOwner && hasButtonActions(buttons) {
		return "", fmt.Errorf("telegram_send_message: direct action buttons require the owner")
	}
	if !perm.IsOwner {
		destination, ok := toolcontext.TelegramDestinationFrom(ctx)
		if !ok || !destination.Bound {
			return "", fmt.Errorf("telegram_send_message: non-owner call is not bound to a current conversation")
		}
		guestID := strings.TrimSpace(p.GuestQueryID)
		chatID := strings.TrimSpace(p.ChatID)
		if destination.IsGuest {
			if destination.GuestQueryID == "" || guestID != destination.GuestQueryID || chatID != "" {
				return "", fmt.Errorf("telegram_send_message: non-owner may target only the current guest query")
			}
		} else {
			id, parseErr := strconv.ParseInt(chatID, 10, 64)
			if parseErr != nil || guestID != "" || id != destination.ChatID {
				return "", fmt.Errorf("telegram_send_message: non-owner may target only the current conversation")
			}
		}
	}

	if strings.TrimSpace(p.GuestQueryID) != "" {
		if len(buttons) == 0 {
			return "", fmt.Errorf("telegram_send_message: guest_query_id requires buttons; plain guest replies should be returned as normal assistant text")
		}
		return t.sendGuestWithKeyboard(ctx, strings.TrimSpace(p.GuestQueryID), p.Text, buttons)
	}

	id, err := strconv.ParseInt(strings.TrimSpace(p.ChatID), 10, 64)
	if err != nil {
		return "", fmt.Errorf("telegram_send_message: invalid chat_id %q: %w", p.ChatID, err)
	}

	if len(buttons) == 0 {
		if err := t.d.Send(ctx, id, p.Text, 0); err != nil {
			return "", fmt.Errorf("telegram_send_message: %w", err)
		}
		out, _ := json.Marshal(map[string]any{"sent": true, "chat_id": id})
		return string(out), nil
	}

	keyboard, err := buildKeyboard(buttons)
	if err != nil {
		return "", err
	}
	msgID, err := t.d.SendWithKeyboard(ctx, id, p.Text, keyboard, 0)
	if err != nil {
		return "", fmt.Errorf("telegram_send_message: %w", err)
	}

	var registered []string
	if t.store != nil {
		for _, row := range buttons {
			for _, b := range row {
				if b.Action == nil {
					continue
				}
				if err := t.store.SetPendingAction(ctx, id, int64(msgID), b.Data, b.Action.Tool, b.Action.Args); err != nil {
					return "", fmt.Errorf("telegram_send_message: store pending action %q: %w", b.Data, err)
				}
				registered = append(registered, b.Data+"→"+b.Action.Tool)
			}
		}
	}

	out, _ := json.Marshal(map[string]any{
		"sent":               true,
		"chat_id":            id,
		"message_id":         msgID,
		"buttons":            countButtons(buttons),
		"registered_actions": registered,
	})
	return string(out), nil
}

func (t *TelegramSendMessage) sendGuestWithKeyboard(ctx context.Context, queryID, text string, buttons [][]buttonArg) (string, error) {
	keyboard, err := buildKeyboard(buttons)
	if err != nil {
		return "", err
	}
	inlineID, err := t.d.AnswerGuestQueryWithKeyboard(ctx, queryID, text, keyboard)
	if err != nil {
		return "", fmt.Errorf("telegram_send_message: %w", err)
	}
	if inlineID == "" && hasButtonActions(buttons) {
		return "", fmt.Errorf("telegram_send_message: Telegram did not return inline_message_id for guest action buttons")
	}
	var registered []string
	if t.store != nil && inlineID != "" {
		for _, row := range buttons {
			for _, b := range row {
				if b.Action == nil {
					continue
				}
				if err := t.store.SetPendingInlineAction(ctx, inlineID, b.Data, b.Action.Tool, b.Action.Args); err != nil {
					return "", fmt.Errorf("telegram_send_message: store pending inline action %q: %w", b.Data, err)
				}
				registered = append(registered, b.Data+"→"+b.Action.Tool)
			}
		}
	}
	out, _ := json.Marshal(map[string]any{
		"sent":               true,
		"guest":              true,
		"inline_message_id":  inlineID,
		"buttons":            countButtons(buttons),
		"registered_actions": registered,
	})
	return string(out), nil
}

func hasButtonActions(rows [][]buttonArg) bool {
	for _, row := range rows {
		for _, b := range row {
			if b.Action != nil {
				return true
			}
		}
	}
	return false
}

func parseButtons(raw json.RawMessage) ([][]buttonArg, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	var rows []json.RawMessage
	if err := json.Unmarshal(raw, &rows); err != nil {
		return nil, fmt.Errorf("telegram_send_message: invalid buttons: %w", err)
	}
	out := make([][]buttonArg, len(rows))
	for i, rowRaw := range rows {
		var cells []json.RawMessage
		if err := json.Unmarshal(rowRaw, &cells); err != nil {
			return nil, fmt.Errorf("telegram_send_message: invalid buttons row %d: %w", i, err)
		}
		out[i] = make([]buttonArg, len(cells))
		for j, cellRaw := range cells {
			var b buttonArg
			if err := json.Unmarshal(cellRaw, &b); err != nil {
				var encoded string
				if stringErr := json.Unmarshal(cellRaw, &encoded); stringErr != nil {
					return nil, fmt.Errorf("telegram_send_message: invalid button [%d,%d]: %w", i, j, err)
				}
				if err := json.Unmarshal([]byte(encoded), &b); err != nil {
					return nil, fmt.Errorf("telegram_send_message: invalid encoded button [%d,%d]: %w", i, j, err)
				}
			}
			out[i][j] = b
		}
	}
	return out, nil
}

func buildKeyboard(rows [][]buttonArg) ([][]bot.Button, error) {
	keyboard := make([][]bot.Button, len(rows))
	for i, row := range rows {
		cells := make([]bot.Button, len(row))
		for j, b := range row {
			if strings.TrimSpace(b.Text) == "" {
				return nil, fmt.Errorf("telegram_send_message: button [%d,%d] has empty text", i, j)
			}
			if strings.TrimSpace(b.Data) == "" {
				return nil, fmt.Errorf("telegram_send_message: button [%d,%d] (%q) has empty data", i, j, b.Text)
			}
			if len(b.Data) > 64 {
				return nil, fmt.Errorf("telegram_send_message: button [%d,%d] data is %d bytes (Telegram limit is 64)", i, j, len(b.Data))
			}
			if b.Action != nil && strings.TrimSpace(b.Action.Tool) == "" {
				return nil, fmt.Errorf("telegram_send_message: button [%d,%d] action.tool is empty", i, j)
			}
			cells[j] = bot.Button{Text: b.Text, Data: b.Data}
		}
		keyboard[i] = cells
	}
	return keyboard, nil
}

func countButtons(rows [][]buttonArg) int {
	n := 0
	for _, r := range rows {
		n += len(r)
	}
	return n
}
