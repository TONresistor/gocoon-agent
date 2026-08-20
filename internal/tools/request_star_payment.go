package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/sashabaranov/go-openai"
)

const StarInvoicePayloadPrefix = "mda-star:"

const maxStarInvoiceAmount = 100000

type RequestStarPayment struct {
	caller TelegramAPICaller
}

func NewRequestStarPayment(caller TelegramAPICaller) *RequestStarPayment {
	return &RequestStarPayment{caller: caller}
}

func (RequestStarPayment) Name() string   { return "request_star_payment" }
func (RequestStarPayment) Tags() []string { return []string{"telegram", "gifts", "write"} }

func (RequestStarPayment) Spec() openai.Tool {
	return openai.Tool{
		Type: openai.ToolTypeFunction,
		Function: &openai.FunctionDefinition{
			Name:        "request_star_payment",
			Description: "Ask someone to pay the bot in Telegram Stars. Sends a message with a native \"Pay N Stars\" button to the given chat; on payment the Stars are credited to the bot (spendable with telegram_gifts). Use this to let the bot earn the Stars it needs to send gifts or gift Premium. Stars are a separate Telegram currency, unrelated to the bot's TON wallet or account credits.",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"chat_id": map[string]any{
						"type":        "string",
						"description": "Numeric Telegram chat_id to send the invoice to (e.g. \"123456789\" for a DM). Take it from the Current conversation block.",
					},
					"amount": map[string]any{
						"type":        "integer",
						"description": fmt.Sprintf("Number of Stars to request (1 to %d).", maxStarInvoiceAmount),
					},
					"description": map[string]any{
						"type":        "string",
						"description": "What the payment is for, shown on the invoice (1-255 chars).",
					},
					"title": map[string]any{
						"type":        "string",
						"description": "Optional short invoice title (1-32 chars). Defaults to \"Payment\".",
					},
				},
				"required": []string{"chat_id", "amount", "description"},
			},
		},
	}
}

func (t *RequestStarPayment) Execute(ctx context.Context, args json.RawMessage) (string, error) {
	var p struct {
		ChatID      string `json:"chat_id"`
		Amount      int64  `json:"amount"`
		Description string `json:"description"`
		Title       string `json:"title"`
	}
	if err := json.Unmarshal(args, &p); err != nil {
		return "", fmt.Errorf("request_star_payment: invalid arguments: %w", err)
	}

	chatID, err := strconv.ParseInt(strings.TrimSpace(p.ChatID), 10, 64)
	if err != nil {
		return "", fmt.Errorf("request_star_payment: invalid chat_id %q: %w", p.ChatID, err)
	}
	if p.Amount < 1 || p.Amount > maxStarInvoiceAmount {
		return "", fmt.Errorf("request_star_payment: amount must be between 1 and %d Stars (got %d)", maxStarInvoiceAmount, p.Amount)
	}
	desc := strings.TrimSpace(p.Description)
	if desc == "" {
		return "", fmt.Errorf("request_star_payment: description is required")
	}

	desc = truncateRunes(desc, 255)
	title := truncateRunes(strings.TrimSpace(p.Title), 32)
	if title == "" {
		title = "Payment"
	}

	payload := fmt.Sprintf("%s%d:%d", StarInvoicePayloadPrefix, chatID, p.Amount)
	params := map[string]any{
		"chat_id":        chatID,
		"title":          title,
		"description":    desc,
		"payload":        payload,
		"currency":       "XTR",
		"provider_token": "",
		"prices": []map[string]any{
			{"label": title, "amount": p.Amount},
		},
	}

	result, err := t.caller.CallAPI(ctx, "sendInvoice", params)
	if err != nil {
		return "", fmt.Errorf("request_star_payment: %w", err)
	}

	var msg struct {
		MessageID int64 `json:"message_id"`
	}
	_ = json.Unmarshal(result, &msg)
	out, _ := json.Marshal(map[string]any{
		"sent":       true,
		"chat_id":    chatID,
		"amount":     p.Amount,
		"currency":   "XTR",
		"message_id": msg.MessageID,
	})
	return string(out), nil
}

func truncateRunes(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n])
}
