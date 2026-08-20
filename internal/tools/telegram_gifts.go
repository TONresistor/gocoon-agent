package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/sashabaranov/go-openai"
)

type TelegramGifts struct {
	caller TelegramAPICaller
}

func NewTelegramGifts(caller TelegramAPICaller) *TelegramGifts {
	return &TelegramGifts{caller: caller}
}

func (TelegramGifts) Name() string   { return "telegram_gifts" }
func (TelegramGifts) Tags() []string { return []string{"telegram", "gifts", "write"} }

var telegramGiftsMethods = map[string]struct{}{
	"getAvailableGifts":       {},
	"getUserGifts":            {},
	"getChatGifts":            {},
	"getMyStarBalance":        {},
	"getStarTransactions":     {},
	"sendGift":                {},
	"giftPremiumSubscription": {},
	"refundStarPayment":       {},
}

func TelegramGiftsMethodAllowed(method string) bool {
	_, ok := telegramGiftsMethods[strings.TrimSpace(method)]
	return ok
}

func telegramGiftsMethodNames() []string {
	names := make([]string, 0, len(telegramGiftsMethods))
	for name := range telegramGiftsMethods {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

func (TelegramGifts) Spec() openai.Tool {
	return openai.Tool{
		Type: openai.ToolTypeFunction,
		Function: &openai.FunctionDefinition{
			Name: "telegram_gifts",
			Description: "Manage the bot's own Telegram Gifts and Stars. Pass a Bot API method name and its parameters exactly as documented at core.telegram.org/bots/api. Available methods:\n" +
				"  - getAvailableGifts: gifts the bot can send (no params). Each gift has an id and a star_count (its price in Stars).\n" +
				"  - getUserGifts: gifts owned by a user (params: user_id). getChatGifts: gifts owned by a chat (params: chat_id).\n" +
				"  - getMyStarBalance: the bot's current Stars balance (no params). getStarTransactions: the bot's Stars history (optional offset, limit).\n" +
				"  - sendGift: send a gift to a user (params: gift_id + user_id) or to a channel the bot administers (gift_id + chat_id, a channel id or @username); optional text, pay_for_upgrade. Costs the gift's star_count from the bot's Stars balance.\n" +
				"  - giftPremiumSubscription: gift Telegram Premium (params: user_id, month_count [3, 6 or 12], star_count [1000, 1500 or 2500 respectively]; optional text). Costs Stars from the bot.\n" +
				"  - refundStarPayment: refund a Stars payment the bot received (params: user_id, telegram_payment_charge_id).\n" +
				"To request a Stars payment FROM a user (so the bot earns Stars to spend), use request_star_payment, not this tool. Never set business_connection_id here.",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"method": map[string]any{
						"type":        "string",
						"enum":        telegramGiftsMethodNames(),
						"description": "Bot API gifts/Stars method to call.",
					},
					"params": map[string]any{
						"type":        "object",
						"description": "Method parameters per the Bot API spec (gift_id, user_id, chat_id, star_count, etc.).",
					},
				},
				"required": []string{"method", "params"},
			},
		},
	}
}

func (t *TelegramGifts) Execute(ctx context.Context, args json.RawMessage) (string, error) {
	var p struct {
		Method string         `json:"method"`
		Params map[string]any `json:"params"`
	}
	if err := json.Unmarshal(args, &p); err != nil {
		return "", fmt.Errorf("telegram_gifts: invalid arguments: %w", err)
	}
	method := strings.TrimSpace(p.Method)
	if !TelegramGiftsMethodAllowed(method) {
		return "", fmt.Errorf("telegram_gifts: method %q is not allowed", method)
	}

	if p.Params != nil {
		if _, ok := p.Params["business_connection_id"]; ok {
			return "", fmt.Errorf("telegram_gifts: business_connection_id is not allowed; use telegram_chat_automation for business-account gifts")
		}
	}
	result, err := t.caller.CallAPI(ctx, method, p.Params)
	if err != nil {
		return "", fmt.Errorf("telegram_gifts: %w", err)
	}
	out, _ := json.Marshal(map[string]any{
		"ok":     true,
		"method": method,
		"result": json.RawMessage(result),
	})
	return string(out), nil
}
