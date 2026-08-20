package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/TONresistor/gocoon-agent/internal/toolcontext"
	"github.com/sashabaranov/go-openai"
)

type TelegramAPICaller interface {
	CallAPI(ctx context.Context, method string, params map[string]any) ([]byte, error)
}

type TelegramAdmin struct {
	caller TelegramAPICaller
}

func NewTelegramAdmin(caller TelegramAPICaller) *TelegramAdmin {
	return &TelegramAdmin{caller: caller}
}

func (TelegramAdmin) Name() string   { return "telegram_admin" }
func (TelegramAdmin) Tags() []string { return []string{"telegram", "admin", "write"} }

var telegramAdminMethods = map[string]struct{}{
	"banChatMember":         {},
	"unbanChatMember":       {},
	"deleteMessage":         {},
	"getChatMember":         {},
	"getChatAdministrators": {},
	"getChat":               {},
	"pinChatMessage":        {},
	"unpinChatMessage":      {},
	"setChatTitle":          {},
	"setChatDescription":    {},
	"createChatInviteLink":  {},
	"revokeChatInviteLink":  {},
}

func TelegramAdminMethodAllowed(method string) bool {
	_, ok := telegramAdminMethods[strings.TrimSpace(method)]
	return ok
}

func telegramAdminMethodNames() []string {
	names := make([]string, 0, len(telegramAdminMethods))
	for name := range telegramAdminMethods {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

func (TelegramAdmin) Spec() openai.Tool {
	return openai.Tool{
		Type: openai.ToolTypeFunction,
		Function: &openai.FunctionDefinition{
			Name: "telegram_admin",
			Description: "Administer a Telegram chat the bot is admin of. " +
				"Member operations (ban/unban + info), chat-level settings " +
				"(title, description, pin), and invite-link management. " +
				"Pass the Bot API method name and its parameters exactly as " +
				"documented at core.telegram.org/bots/api — except never set " +
				"business_connection_id, this tool is non-business.",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"method": map[string]any{
						"type":        "string",
						"enum":        telegramAdminMethodNames(),
						"description": "Bot API method to call.",
					},
					"params": map[string]any{
						"type":        "object",
						"description": "Method parameters per the Bot API spec (chat_id, user_id, message_id, etc.).",
					},
				},
				"required": []string{"method", "params"},
			},
		},
	}
}

func (t *TelegramAdmin) Execute(ctx context.Context, args json.RawMessage) (string, error) {
	var p struct {
		Method string         `json:"method"`
		Params map[string]any `json:"params"`
	}
	if err := json.Unmarshal(args, &p); err != nil {
		return "", fmt.Errorf("telegram_admin: invalid arguments: %w", err)
	}
	method := strings.TrimSpace(p.Method)
	if !TelegramAdminMethodAllowed(method) {
		return "", fmt.Errorf("telegram_admin: method %q is not allowed", method)
	}
	if target, scoped := toolcontext.ModerationTargetFrom(ctx); scoped {
		if err := authorizeModerationAdminCall(method, p.Params, target); err != nil {
			return "", err
		}
	}

	if p.Params != nil {
		if _, ok := p.Params["business_connection_id"]; ok {
			return "", fmt.Errorf("telegram_admin: business_connection_id is not allowed; use telegram_chat_automation for business mode")
		}
	}
	result, err := t.caller.CallAPI(ctx, method, p.Params)
	if err != nil {
		return "", fmt.Errorf("telegram_admin: %w", err)
	}
	out, _ := json.Marshal(map[string]any{
		"ok":     true,
		"method": method,
		"result": json.RawMessage(result),
	})
	return string(out), nil
}

func authorizeModerationAdminCall(method string, params map[string]any, target toolcontext.ModerationTarget) error {
	chatID, chatOK := int64Param(params, "chat_id")
	if !chatOK || chatID != target.ChatID {
		return fmt.Errorf("telegram_admin: call is outside the moderation target chat")
	}
	switch method {
	case "deleteMessage":
		messageID, ok := int64Param(params, "message_id")
		if !ok || messageID != int64(target.MessageID) {
			return fmt.Errorf("telegram_admin: call is outside the moderation target message")
		}
	case "banChatMember":
		userID, ok := int64Param(params, "user_id")
		if !ok || userID != target.AuthorID {
			return fmt.Errorf("telegram_admin: call is outside the moderation target author")
		}
	default:
		return fmt.Errorf("telegram_admin: method %q is not allowed in moderation context", method)
	}
	return nil
}

func int64Param(params map[string]any, name string) (int64, bool) {
	v, ok := params[name]
	if !ok {
		return 0, false
	}
	switch n := v.(type) {
	case float64:
		if n != float64(int64(n)) {
			return 0, false
		}
		return int64(n), true
	case json.Number:
		i, err := n.Int64()
		return i, err == nil
	case string:
		i, err := strconv.ParseInt(strings.TrimSpace(n), 10, 64)
		return i, err == nil
	default:
		return 0, false
	}
}
