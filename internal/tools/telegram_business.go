package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/sashabaranov/go-openai"
)

type BusinessConnectionProvider interface {
	GetBusinessConnectionID(ctx context.Context) (string, bool, error)
}

type BusinessAPICaller interface {
	CallBusiness(ctx context.Context, method string, params map[string]any) ([]byte, error)
}

type TelegramChatAutomation struct {
	connections BusinessConnectionProvider
	caller      BusinessAPICaller
}

func NewTelegramChatAutomation(connections BusinessConnectionProvider, caller BusinessAPICaller) *TelegramChatAutomation {
	return &TelegramChatAutomation{connections: connections, caller: caller}
}

func (TelegramChatAutomation) Name() string   { return "telegram_chat_automation" }
func (TelegramChatAutomation) Tags() []string { return []string{"telegram", "business", "write"} }

var chatAutomationMethods = map[string]struct{}{
	"getBusinessConnection":             {},
	"sendMessage":                       {},
	"sendPhoto":                         {},
	"sendVideo":                         {},
	"sendAudio":                         {},
	"sendDocument":                      {},
	"sendAnimation":                     {},
	"sendVoice":                         {},
	"sendVideoNote":                     {},
	"sendMediaGroup":                    {},
	"sendLocation":                      {},
	"sendVenue":                         {},
	"sendContact":                       {},
	"sendPoll":                          {},
	"sendDice":                          {},
	"sendChatAction":                    {},
	"editMessageText":                   {},
	"editMessageCaption":                {},
	"editMessageMedia":                  {},
	"editMessageLiveLocation":           {},
	"stopMessageLiveLocation":           {},
	"editMessageReplyMarkup":            {},
	"readBusinessMessage":               {},
	"deleteBusinessMessages":            {},
	"setBusinessAccountName":            {},
	"setBusinessAccountUsername":        {},
	"setBusinessAccountBio":             {},
	"setBusinessAccountProfilePhoto":    {},
	"removeBusinessAccountProfilePhoto": {},
	"setBusinessAccountGiftSettings":    {},
	"getBusinessAccountStarBalance":     {},
	"transferBusinessAccountStars":      {},
	"getBusinessAccountGifts":           {},
	"convertGiftToStars":                {},
	"upgradeGift":                       {},
	"transferGift":                      {},
	"postStory":                         {},
	"editStory":                         {},
	"deleteStory":                       {},
	"repostStory":                       {},
	"sendMessageDraft":                  {},
}

func chatAutomationMethodNames() []string {
	names := make([]string, 0, len(chatAutomationMethods))
	for name := range chatAutomationMethods {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

func (TelegramChatAutomation) Spec() openai.Tool {
	return openai.Tool{
		Type: openai.ToolTypeFunction,
		Function: &openai.FunctionDefinition{
			Name:        "telegram_chat_automation",
			Description: "Call a Telegram Chat Automation / Business Bot API method for the admin's connected account. The tool only uses the active business connection owned by the configured admin; do not include business_connection_id because it is injected automatically. Supports JSON parameters only; media uploads must use Telegram file_id or public URL fields.",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"method": map[string]any{
						"type":        "string",
						"enum":        chatAutomationMethodNames(),
						"description": "Telegram Bot API method to call.",
					},
					"params": map[string]any{
						"type":        "object",
						"description": "Method parameters except business_connection_id. Include chat_id/message_id/etc. exactly as the Bot API expects.",
					},
				},
				"required": []string{"method", "params"},
			},
		},
	}
}

func (t *TelegramChatAutomation) Execute(ctx context.Context, args json.RawMessage) (string, error) {
	var p struct {
		Method string         `json:"method"`
		Params map[string]any `json:"params"`
	}
	if err := json.Unmarshal(args, &p); err != nil {
		return "", fmt.Errorf("telegram_chat_automation: invalid arguments: %w", err)
	}
	method := strings.TrimSpace(p.Method)
	if _, ok := chatAutomationMethods[method]; !ok {
		return "", fmt.Errorf("telegram_chat_automation: method %q is not allowed", method)
	}
	connectionID, ok, err := t.connections.GetBusinessConnectionID(ctx)
	if err != nil {
		return "", fmt.Errorf("telegram_chat_automation: read business connection: %w", err)
	}
	if !ok {
		return "", fmt.Errorf("telegram_chat_automation: no active admin Chat Automation connection")
	}
	params := map[string]any{}
	for k, v := range p.Params {
		params[k] = v
	}
	params["business_connection_id"] = connectionID

	result, err := t.caller.CallBusiness(ctx, method, params)
	if err != nil {
		return "", fmt.Errorf("telegram_chat_automation: %w", err)
	}
	out, _ := json.Marshal(map[string]any{
		"ok":     true,
		"method": method,
		"result": json.RawMessage(result),
	})
	return string(out), nil
}
