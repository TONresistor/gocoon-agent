package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"math/big"
	"strings"

	"github.com/sashabaranov/go-openai"
	"github.com/xssnick/tonutils-go/address"

	"github.com/TONresistor/gocoon-agent/pkg/wallet"
)

type WalletProvider interface {
	AddressString() string
	AddressStringNonBounceable() string
	GetBalance(ctx context.Context) (*big.Int, error)
	Send(ctx context.Context, to *address.Address, amount *big.Int, comment string) (*wallet.SendResult, error)
}

type TONGetAddress struct{ w WalletProvider }

func NewTONGetAddress(w WalletProvider) *TONGetAddress { return &TONGetAddress{w: w} }

func (TONGetAddress) Name() string   { return "ton_get_address" }
func (TONGetAddress) Tags() []string { return []string{"ton", "wallet"} }

func (TONGetAddress) Spec() openai.Tool {
	return openai.Tool{
		Type: openai.ToolTypeFunction,
		Function: &openai.FunctionDefinition{
			Name:        "ton_get_address",
			Description: "Return the agent's own TON wallet address in BOTH forms: non_bounceable_address (UQ...) and bounceable_address (EQ...). When the user wants to FUND the agent or send it tokens/NFTs, give them the non_bounceable_address (UQ...). NEVER convert between EQ and UQ yourself by changing letters: the two forms differ by an internal checksum, so a hand-edited address is invalid. Always return these exact strings verbatim.",
			Parameters: map[string]any{
				"type":       "object",
				"properties": map[string]any{},
			},
		},
	}
}

func (t *TONGetAddress) Execute(_ context.Context, _ json.RawMessage) (string, error) {
	out, _ := json.Marshal(map[string]any{
		"non_bounceable_address": t.w.AddressStringNonBounceable(),
		"bounceable_address":     t.w.AddressString(),
	})
	return string(out), nil
}

type TONGetBalance struct{ w WalletProvider }

func NewTONGetBalance(w WalletProvider) *TONGetBalance { return &TONGetBalance{w: w} }

func (TONGetBalance) Name() string   { return "ton_get_balance" }
func (TONGetBalance) Tags() []string { return []string{"ton", "wallet"} }

func (TONGetBalance) Spec() openai.Tool {
	return openai.Tool{
		Type: openai.ToolTypeFunction,
		Function: &openai.FunctionDefinition{
			Name:        "ton_get_balance",
			Description: "Return the agent's own TON wallet balance in GRAM (with 9-decimal precision). Use this to check what the agent can spend before proposing a transaction.",
			Parameters: map[string]any{
				"type":       "object",
				"properties": map[string]any{},
			},
		},
	}
}

func (t *TONGetBalance) Execute(ctx context.Context, _ json.RawMessage) (string, error) {
	bal, err := t.w.GetBalance(ctx)
	if err != nil {
		return "", fmt.Errorf("ton_get_balance: %w", err)
	}
	out, _ := json.Marshal(map[string]any{
		"address":      t.w.AddressString(),
		"balance_nano": bal.String(),
		"balance_ton":  formatNanoTON(bal),
	})
	return string(out), nil
}

type TONSend struct{ w WalletProvider }

func NewTONSend(w WalletProvider) *TONSend { return &TONSend{w: w} }

func (TONSend) Name() string   { return "ton_send" }
func (TONSend) Tags() []string { return []string{"ton", "wallet", "write"} }

func (TONSend) Spec() openai.Tool {
	return openai.Tool{
		Type: openai.ToolTypeFunction,
		Function: &openai.FunctionDefinition{
			Name:        "ton_send",
			Description: "Send GRAM from the agent's own wallet to a destination address. Verify the exact amount and destination before invoking this tool — once executed it cannot be reversed. The amount is in GRAM (not nanoGRAM). Bounceable destinations apply automatically based on the address format.",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"to": map[string]any{
						"type":        "string",
						"description": "Destination TON address (EQ... or UQ... format).",
					},
					"amount": map[string]any{
						"type":        "string",
						"description": "Amount in GRAM, decimal string (e.g. \"1.5\", \"0.01\").",
					},
					"comment": map[string]any{
						"type":        "string",
						"description": "Optional plain-text comment attached to the transfer.",
					},
				},
				"required": []string{"to", "amount"},
			},
		},
	}
}

func (t *TONSend) Execute(ctx context.Context, args json.RawMessage) (string, error) {
	var p struct {
		To      string `json:"to"`
		Amount  string `json:"amount"`
		Comment string `json:"comment"`
	}
	if err := json.Unmarshal(args, &p); err != nil {
		return "", fmt.Errorf("ton_send: invalid arguments: %w", err)
	}
	to, err := address.ParseAddr(strings.TrimSpace(p.To))
	if err != nil {
		return "", fmt.Errorf("ton_send: invalid destination address %q: %w", p.To, err)
	}
	nano, err := parseTONAmount(p.Amount)
	if err != nil {
		return "", fmt.Errorf("ton_send: %w", err)
	}
	res, err := t.w.Send(ctx, to, nano, p.Comment)
	if err != nil {
		return "", fmt.Errorf("ton_send: %w", err)
	}
	out, _ := json.Marshal(map[string]any{
		"sent":       true,
		"to":         res.To,
		"amount_ton": res.Amount,
		"comment":    p.Comment,
	})
	return string(out), nil
}

func parseTONAmount(s string) (*big.Int, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, fmt.Errorf("amount is empty")
	}
	parts := strings.SplitN(s, ".", 2)
	if len(parts) == 2 && len(parts[1]) > 9 {
		return nil, fmt.Errorf("amount has more than 9 decimal places")
	}
	frac := ""
	if len(parts) == 2 {
		frac = parts[1]
	}
	for len(frac) < 9 {
		frac += "0"
	}
	full := parts[0] + frac
	nano, ok := new(big.Int).SetString(strings.TrimLeft(full, "0"), 10)
	if !ok {

		if strings.Trim(full, "0") == "" {
			return nil, fmt.Errorf("amount must be > 0")
		}
		return nil, fmt.Errorf("invalid amount %q", s)
	}
	if nano.Sign() <= 0 {
		return nil, fmt.Errorf("amount must be > 0")
	}
	return nano, nil
}

func formatNanoTON(nano *big.Int) string {
	if nano.Sign() == 0 {
		return "0"
	}
	s := nano.String()
	if len(s) <= 9 {
		s = strings.Repeat("0", 9-len(s)+1) + s
	}
	whole := s[:len(s)-9]
	frac := strings.TrimRight(s[len(s)-9:], "0")
	if frac == "" {
		return whole
	}
	return whole + "." + frac
}
