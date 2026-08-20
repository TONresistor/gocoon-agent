package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/sashabaranov/go-openai"

	"github.com/TONresistor/gocoon-agent/pkg/dedust"
	"github.com/TONresistor/gocoon-agent/pkg/wallet"
)

type PortfolioReader interface {
	Portfolio(ctx context.Context, walletAddr string) ([]dedust.Asset, error)
}

type JettonPortfolio struct {
	r          PortfolioReader
	walletAddr string
}

func NewJettonPortfolio(r PortfolioReader, walletAddr string) *JettonPortfolio {
	return &JettonPortfolio{r: r, walletAddr: walletAddr}
}

func (JettonPortfolio) Name() string   { return "jetton_portfolio" }
func (JettonPortfolio) Tags() []string { return []string{"ton", "wallet", "data"} }

func (JettonPortfolio) Spec() openai.Tool {
	return openai.Tool{
		Type: openai.ToolTypeFunction,
		Function: &openai.FunctionDefinition{
			Name: "jetton_portfolio",
			Description: "List EVERY jetton (token) the agent's OWN wallet currently holds in one call: ticker, address, balance, and value in GRAM, plus the total portfolio value. " +
				"Use this when the user asks what tokens you hold, what your portfolio is worth, or wants an overview across tokens — no address needed. " +
				"For the native GRAM balance use ton_get_balance; for one specific token by its address use jetton_balance. No arguments.",
			Parameters: map[string]any{"type": "object", "properties": map[string]any{}},
		},
	}
}

func (t *JettonPortfolio) Execute(ctx context.Context, _ json.RawMessage) (string, error) {
	if t.r == nil || t.walletAddr == "" {
		return "", fmt.Errorf("jetton_portfolio: portfolio lookup unavailable")
	}
	assets, err := t.r.Portfolio(ctx, t.walletAddr)
	if err != nil {
		return "", fmt.Errorf("jetton_portfolio: %w", err)
	}
	var totalTON float64
	results := make([]map[string]any, 0, len(assets))
	for _, a := range assets {
		addr := a.AddressRaw
		if eq, err := wallet.FriendlyAddress(a.AddressRaw); err == nil {
			addr = eq
		}
		if v, err := strconv.ParseFloat(strings.TrimSpace(a.ValueTON), 64); err == nil {
			totalTON += v
		}
		results = append(results, map[string]any{
			"ticker":    a.Ticker,
			"name":      a.Name,
			"address":   addr,
			"balance":   a.BalanceFormatted,
			"value_ton": a.ValueTON,
		})
	}
	out, _ := json.Marshal(map[string]any{
		"count":           len(results),
		"jettons":         results,
		"total_value_ton": fmt.Sprintf("%.4f", totalTON),
		"note":            "Token holdings via DeDust (keyless), most valuable first. Native GRAM is separate — use ton_get_balance. Values are approximate market estimates.",
	})
	return string(out), nil
}
