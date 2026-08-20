package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/sashabaranov/go-openai"
)

type TokenMarket struct {
	endpoint string
	client   *http.Client
}

func NewTokenMarket(endpoint string) *TokenMarket {
	return &TokenMarket{
		endpoint: strings.TrimRight(endpoint, "/") + "/latest/dex/search",
		client:   &http.Client{Timeout: 30 * time.Second},
	}
}

func (TokenMarket) Name() string   { return "token_market" }
func (TokenMarket) Tags() []string { return []string{"market"} }

func (TokenMarket) Spec() openai.Tool {
	return openai.Tool{
		Type: openai.ToolTypeFunction,
		Function: &openai.FunctionDefinition{
			Name:        "token_market",
			Description: "Look up any crypto token across decentralized exchanges (DexScreener), TON and every other chain. Give a symbol, name, or contract address. Returns the top markets with price (USD), liquidity, 24h volume, age, market cap, recent price change, buy/sell counts, and risk flags (low_liquidity, new_token, low_24h_volume). Use it to vet a token before trading: thin liquidity + brand-new + dead volume = a red flag. Data is live and authoritative.",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"query": map[string]any{
						"type":        "string",
						"description": "Token symbol, name, or contract address (e.g. \"NOT\", \"Notcoin\", or a jetton address).",
					},
					"chain": map[string]any{
						"type":        "string",
						"description": "Optional chain filter, e.g. \"ton\". Omit to search every chain.",
					},
				},
				"required": []string{"query"},
			},
		},
	}
}

func (t *TokenMarket) Execute(ctx context.Context, args json.RawMessage) (string, error) {
	var p struct {
		Query string `json:"query"`
		Chain string `json:"chain"`
	}
	_ = json.Unmarshal(args, &p)
	if strings.TrimSpace(p.Query) == "" {
		return "", fmt.Errorf("token_market: missing query")
	}
	u := t.endpoint + "?" + url.Values{"q": {strings.TrimSpace(p.Query)}}.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return "", fmt.Errorf("token_market: %w", err)
	}
	req.Header.Set("User-Agent", "gocoon-agent/0.1 (+https://github.com/TONresistor/gocoon-agent)")
	resp, err := t.client.Do(req)
	if err != nil {
		return "", fmt.Errorf("token_market: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 256<<10))
	if resp.StatusCode/100 != 2 {
		return "", fmt.Errorf("token_market: DexScreener HTTP %d", resp.StatusCode)
	}
	var envelope struct {
		Pairs []json.RawMessage `json:"pairs"`
	}
	if err := json.Unmarshal(body, &envelope); err != nil {
		return "", fmt.Errorf("token_market: invalid DexScreener response: %w", err)
	}
	chain := strings.TrimSpace(p.Chain)
	filtered := make([]json.RawMessage, 0, 10)
	for _, pair := range envelope.Pairs {
		if chain != "" {
			var identity struct {
				ChainID string `json:"chainId"`
			}
			if json.Unmarshal(pair, &identity) != nil || !strings.EqualFold(identity.ChainID, chain) {
				continue
			}
		}
		filtered = append(filtered, pair)
		if len(filtered) == 10 {
			break
		}
	}
	out, _ := json.Marshal(map[string]any{"query": strings.TrimSpace(p.Query), "pairs": filtered})
	return string(out), nil
}
