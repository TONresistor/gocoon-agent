package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/sashabaranov/go-openai"

	"github.com/TONresistor/gocoon-agent/pkg/dedust"
	"github.com/TONresistor/gocoon-agent/pkg/wallet"
)

type MemeResolver interface {
	Search(ctx context.Context, query string, limit int, onlyUranus bool) ([]dedust.Coin, error)
	ByAddress(ctx context.Context, rawAddr string) (*dedust.Coin, error)
	Latest(ctx context.Context, order string, limit int, onlyUranus bool) ([]dedust.Coin, error)
	Holdings(ctx context.Context, walletAddr string) ([]dedust.Holding, error)
}

type UranusMyTokens struct {
	r          MemeResolver
	walletAddr string
}

func NewUranusMyTokens(r MemeResolver, walletAddr string) *UranusMyTokens {
	return &UranusMyTokens{r: r, walletAddr: walletAddr}
}

func (UranusMyTokens) Name() string   { return "uranus_my_tokens" }
func (UranusMyTokens) Tags() []string { return []string{"ton", "uranus", "wallet", "data"} }

func (UranusMyTokens) Spec() openai.Tool {
	return openai.Tool{
		Type: openai.ToolTypeFunction,
		Function: &openai.FunctionDefinition{
			Name: "uranus_my_tokens",
			Description: "List the DeDust Uranus memecoins the agent's OWN wallet currently holds: ticker, address, balance, value, and whether the agent created it (created_by_you=true means you can claim its fees). " +
				"Call this FIRST when the user asks to sell a memecoin or claim fees and hasn't given an address: it tells you what you hold and the exact address to pass to uranus_sell / uranus_claim_fees. No arguments.",
			Parameters: map[string]any{"type": "object", "properties": map[string]any{}},
		},
	}
}

func (t *UranusMyTokens) Execute(ctx context.Context, _ json.RawMessage) (string, error) {
	if t.r == nil || t.walletAddr == "" {
		return "", fmt.Errorf("uranus_my_tokens: holdings lookup unavailable")
	}
	hs, err := t.r.Holdings(ctx, t.walletAddr)
	if err != nil {
		return "", fmt.Errorf("uranus_my_tokens: %w", err)
	}
	selfRaw, _ := wallet.RawAddress(t.walletAddr)
	results := make([]map[string]any, 0, len(hs))
	for _, h := range hs {
		addr := h.AddressRaw
		if eq, err := wallet.FriendlyAddress(h.AddressRaw); err == nil {
			addr = eq
		}
		results = append(results, map[string]any{
			"ticker":         h.Ticker,
			"name":           h.Name,
			"address":        addr,
			"balance":        h.BalanceFormatted,
			"value_ton":      h.ValueTON,
			"created_by_you": selfRaw != "" && h.AuthorRaw == selfRaw,
			"graduation_pct": ratioPct(h.CurveCollected, h.CurveMax),
		})
	}
	out, _ := json.Marshal(map[string]any{
		"count":    len(results),
		"holdings": results,
		"note":     "To sell, pass an address to uranus_sell. To claim fees, use uranus_claim_fees on a token where created_by_you is true.",
	})
	return string(out), nil
}

type UranusTokenSearch struct{ r MemeResolver }

func NewUranusTokenSearch(r MemeResolver) *UranusTokenSearch { return &UranusTokenSearch{r: r} }

func (UranusTokenSearch) Name() string   { return "uranus_token_search" }
func (UranusTokenSearch) Tags() []string { return []string{"ton", "uranus", "data"} }

func (UranusTokenSearch) Spec() openai.Tool {
	return openai.Tool{
		Type: openai.ToolTypeFunction,
		Function: &openai.FunctionDefinition{
			Name: "uranus_token_search",
			Description: "Find DeDust Uranus memecoins by ticker or name (e.g. \"MEME\"), returning candidates with their address, market cap, price, liquidity, holders and age. Use this to get a token's address before uranus_info/uranus_buy/uranus_sell. " +
				"Multiple tokens can share a ticker (scams/impersonators), so candidates are ranked by liquidity (highest first): verify the address, liquidity, market cap, and holders before trading. Leave `query` empty to list the newest launches.",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"query": map[string]any{"type": "string", "description": "Ticker or name to search, e.g. \"MEME\". Empty = list the newest tokens."},
					"limit": map[string]any{"type": "integer", "description": "Max candidates to return (default 10, max 50)."},
				},
			},
		},
	}
}

func (t *UranusTokenSearch) Execute(ctx context.Context, args json.RawMessage) (string, error) {
	if t.r == nil {
		return "", fmt.Errorf("uranus_token_search: token discovery is unavailable")
	}
	var p struct {
		Query string `json:"query"`
		Limit int    `json:"limit"`
	}
	if err := json.Unmarshal(args, &p); err != nil {
		return "", fmt.Errorf("uranus_token_search: invalid arguments: %w", err)
	}
	limit := p.Limit
	if limit <= 0 {
		limit = 10
	}

	var coins []dedust.Coin
	var err error
	if strings.TrimSpace(p.Query) == "" {
		coins, err = t.r.Latest(ctx, "desc", limit, true)
	} else {
		coins, err = t.r.Search(ctx, p.Query, limit, true)

		sort.SliceStable(coins, func(i, j int) bool {
			return coins[i].LiquidityFloat() > coins[j].LiquidityFloat()
		})
	}
	if err != nil {
		return "", fmt.Errorf("uranus_token_search: %w", err)
	}
	if len(coins) == 0 {
		out, _ := json.Marshal(map[string]any{"query": p.Query, "results": []any{}, "note": "No Uranus memecoin matched."})
		return string(out), nil
	}

	results := make([]map[string]any, 0, len(coins))
	for _, c := range coins {
		results = append(results, coinSummary(c))
	}
	out, _ := json.Marshal(map[string]any{
		"query":   p.Query,
		"count":   len(results),
		"results": results,
		"note":    "Ranked by liquidity. Same ticker can be faked: verify the address, liquidity, market cap, and holders before trading.",
	})
	return string(out), nil
}

func coinSummary(c dedust.Coin) map[string]any {
	addr := c.AddressRaw
	if eq, err := wallet.FriendlyAddress(c.AddressRaw); err == nil {
		addr = eq
	}
	return map[string]any{
		"ticker":         c.Ticker,
		"name":           c.Name,
		"address":        addr,
		"market_cap_usd": c.MarketCapUSD,
		"price_usd":      c.PriceUSD,
		"liquidity_ton":  c.LiquidityTON,
		"holders":        c.Holders,
		"change_24h_pct": pct1(c.Change24h * 100),
		"created_at":     c.CreatedAt,
	}
}
