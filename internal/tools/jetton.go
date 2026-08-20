package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"math/big"
	"strings"

	"github.com/sashabaranov/go-openai"

	"github.com/TONresistor/gocoon-agent/pkg/wallet"
)

type JettonProvider interface {
	JettonData(ctx context.Context, master string) (*wallet.JettonMeta, error)
	JettonBalanceOf(ctx context.Context, master string) (*wallet.JettonHolding, error)
	SendJetton(ctx context.Context, master, to string, rawUnits *big.Int) (*wallet.JettonSendResult, error)
}

type JettonInfo struct{ jp JettonProvider }

func NewJettonInfo(jp JettonProvider) *JettonInfo { return &JettonInfo{jp: jp} }

func (JettonInfo) Name() string   { return "jetton_info" }
func (JettonInfo) Tags() []string { return []string{"ton", "data"} }

func (JettonInfo) Spec() openai.Tool {
	return openai.Tool{
		Type: openai.ToolTypeFunction,
		Function: &openai.FunctionDefinition{
			Name: "jetton_info",
			Description: "Return on-chain facts about a TON jetton from its master contract: total supply, whether it is still mintable, and the admin address (empty = immutable). " +
				"Pass `decimals` (from ton_token_search) to get a human-readable supply. For price/symbol use jetton_price / ton_token_search. For a DeDust Uranus/memepad memecoin, use uranus_info instead. Read-only.",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"address":  map[string]any{"type": "string", "description": "Jetton master address (EQ.../UQ...)."},
					"decimals": map[string]any{"type": "integer", "description": "Token decimals to format the supply (default 9)."},
				},
				"required": []string{"address"},
			},
		},
	}
}

func (t *JettonInfo) Execute(ctx context.Context, args json.RawMessage) (string, error) {
	var p struct {
		Address  string `json:"address"`
		Decimals *int   `json:"decimals"`
	}
	if err := json.Unmarshal(args, &p); err != nil {
		return "", fmt.Errorf("jetton_info: invalid arguments: %w", err)
	}
	if strings.TrimSpace(p.Address) == "" {
		return "", fmt.Errorf("jetton_info: `address` is required")
	}
	d, err := t.jp.JettonData(ctx, p.Address)
	if err != nil {
		return "", fmt.Errorf("jetton_info: %w", err)
	}
	dec := 9
	if p.Decimals != nil {
		dec = *p.Decimals
	}
	res := map[string]any{
		"address":          p.Address,
		"total_supply_raw": d.TotalSupplyRaw,
		"total_supply":     formatUnits(d.TotalSupplyRaw, dec),
		"mintable":         d.Mintable,
		"admin_address":    d.AdminAddress,
		"immutable":        d.AdminAddress == "",
	}
	out, _ := json.Marshal(res)
	return string(out), nil
}

type JettonBalance struct{ jp JettonProvider }

func NewJettonBalance(jp JettonProvider) *JettonBalance { return &JettonBalance{jp: jp} }

func (JettonBalance) Name() string   { return "jetton_balance" }
func (JettonBalance) Tags() []string { return []string{"ton", "wallet", "data"} }

func (JettonBalance) Spec() openai.Tool {
	return openai.Tool{
		Type: openai.ToolTypeFunction,
		Function: &openai.FunctionDefinition{
			Name: "jetton_balance",
			Description: "Return the agent's own balance of ONE jetton, by the jetton master address. Pass `decimals` (from ton_token_search) for a human-readable amount. " +
				"A token never received reads as 0. Read-only. For DeDust Uranus/memepad memecoins, use uranus_my_tokens (lists holdings) or uranus_info instead.",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"address":  map[string]any{"type": "string", "description": "Jetton master address (EQ.../UQ...), e.g. from ton_token_search."},
					"decimals": map[string]any{"type": "integer", "description": "Token decimals to format the balance (default 9)."},
				},
				"required": []string{"address"},
			},
		},
	}
}

func (t *JettonBalance) Execute(ctx context.Context, args json.RawMessage) (string, error) {
	var p struct {
		Address  string `json:"address"`
		Decimals *int   `json:"decimals"`
	}
	if err := json.Unmarshal(args, &p); err != nil {
		return "", fmt.Errorf("jetton_balance: invalid arguments: %w", err)
	}
	if strings.TrimSpace(p.Address) == "" {
		return "", fmt.Errorf("jetton_balance: `address` is required")
	}
	h, err := t.jp.JettonBalanceOf(ctx, p.Address)
	if err != nil {
		return "", fmt.Errorf("jetton_balance: %w", err)
	}
	dec := 9
	if p.Decimals != nil {
		dec = *p.Decimals
	}
	out, _ := json.Marshal(map[string]any{
		"address":       p.Address,
		"jetton_wallet": h.JettonWallet,
		"balance_raw":   h.BalanceRaw,
		"balance":       formatUnits(h.BalanceRaw, dec),
	})
	return string(out), nil
}

type JettonSend struct{ jp JettonProvider }

func NewJettonSend(jp JettonProvider) *JettonSend { return &JettonSend{jp: jp} }

func (JettonSend) Name() string   { return "jetton_send" }
func (JettonSend) Tags() []string { return []string{"ton", "wallet", "write"} }

func (JettonSend) Spec() openai.Tool {
	return openai.Tool{
		Type: openai.ToolTypeFunction,
		Function: &openai.FunctionDefinition{
			Name: "jetton_send",
			Description: "Send a TON jetton (token) from the agent's own wallet to a destination wallet. Verify the token, exact amount and destination before invoking — once executed it cannot be reversed. " +
				"`amount` is human units (e.g. \"1.5\"); the token's exact `decimals` from ton_token_search is mandatory so it is scaled correctly. About 0.05 GRAM of gas is spent and any excess returns to the agent.",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"address":  map[string]any{"type": "string", "description": "Jetton master address (EQ.../UQ...), from ton_token_search."},
					"to":       map[string]any{"type": "string", "description": "Destination owner wallet address (EQ.../UQ...)."},
					"amount":   map[string]any{"type": "string", "description": "Amount in human units, decimal string (e.g. \"1.5\", \"100\")."},
					"decimals": map[string]any{"type": "integer", "description": "Exact token decimals from ton_token_search. Required; never guess."},
				},
				"required": []string{"address", "to", "amount", "decimals"},
			},
		},
	}
}

func (t *JettonSend) Execute(ctx context.Context, args json.RawMessage) (string, error) {
	var p struct {
		Address  string `json:"address"`
		To       string `json:"to"`
		Amount   string `json:"amount"`
		Decimals *int   `json:"decimals"`
	}
	if err := json.Unmarshal(args, &p); err != nil {
		return "", fmt.Errorf("jetton_send: invalid arguments: %w", err)
	}
	if strings.TrimSpace(p.Address) == "" || strings.TrimSpace(p.To) == "" {
		return "", fmt.Errorf("jetton_send: `address` and `to` are required")
	}
	if p.Decimals == nil {
		return "", fmt.Errorf("jetton_send: `decimals` is required; call ton_token_search for the exact value")
	}
	rawUnits, err := parseUnits(p.Amount, *p.Decimals)
	if err != nil {
		return "", fmt.Errorf("jetton_send: %w", err)
	}
	res, err := t.jp.SendJetton(ctx, p.Address, p.To, rawUnits)
	if err != nil {
		return "", fmt.Errorf("jetton_send: %w", err)
	}
	out, _ := json.Marshal(map[string]any{
		"sent":          true,
		"to":            res.To,
		"amount":        p.Amount,
		"jetton":        p.Address,
		"jetton_wallet": res.JettonWallet,
		"tx_hash":       res.TxHash,
	})
	return string(out), nil
}

func parseUnits(s string, decimals int) (*big.Int, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, fmt.Errorf("amount is empty")
	}
	if decimals < 0 || decimals > 30 {
		return nil, fmt.Errorf("invalid decimals %d", decimals)
	}
	parts := strings.SplitN(s, ".", 2)
	frac := ""
	if len(parts) == 2 {
		frac = parts[1]
	}
	if len(frac) > decimals {
		return nil, fmt.Errorf("amount has more than %d decimal places", decimals)
	}
	for len(frac) < decimals {
		frac += "0"
	}
	full := strings.TrimLeft(parts[0]+frac, "0")
	if full == "" {
		return nil, fmt.Errorf("amount must be > 0")
	}
	n, ok := new(big.Int).SetString(full, 10)
	if !ok {
		return nil, fmt.Errorf("invalid amount %q", s)
	}
	if n.Sign() <= 0 {
		return nil, fmt.Errorf("amount must be > 0")
	}
	return n, nil
}
