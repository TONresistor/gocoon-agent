package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/sashabaranov/go-openai"
)

const stonfiAssetURL = "https://api.ston.fi/v1/assets/"

const stonfiTONAsset = "EQAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAM9c"

func fetchStonAsset(ctx context.Context, client *http.Client, addr string) (*stAsset, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, stonfiAssetURL+strings.TrimSpace(addr), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("fetch STON.fi asset: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("token %q not listed on STON.fi (status %d)", addr, resp.StatusCode)
	}
	var wrap struct {
		Asset *stAsset `json:"asset"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&wrap); err != nil || wrap.Asset == nil {
		return nil, fmt.Errorf("token %q not listed on STON.fi", addr)
	}
	return wrap.Asset, nil
}

func assetPrice(a *stAsset) string {
	p := a.DexPriceUSD
	if p == "" {
		p = a.ThirdPartyPriceUSD
	}
	return cleanPrice(p)
}

func cleanPrice(s string) string {
	f, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil {
		return s
	}
	return strconv.FormatFloat(f, 'g', 10, 64)
}

type TONPrice struct{ client *http.Client }

func NewTONPrice() *TONPrice {
	return &TONPrice{client: &http.Client{Timeout: 15 * time.Second}}
}

func (TONPrice) Name() string   { return "ton_price" }
func (TONPrice) Tags() []string { return []string{"ton", "data"} }

func (TONPrice) Spec() openai.Tool {
	return openai.Tool{
		Type: openai.ToolTypeFunction,
		Function: &openai.FunctionDefinition{
			Name:        "ton_price",
			Description: "Return the current GRAM price in USD (STON.fi DEX spot). Use this to value GRAM amounts or answer \"what is GRAM worth\". Read-only.",
			Parameters:  map[string]any{"type": "object", "properties": map[string]any{}},
		},
	}
}

func (t *TONPrice) Execute(ctx context.Context, _ json.RawMessage) (string, error) {
	a, err := fetchStonAsset(ctx, t.client, stonfiTONAsset)
	if err != nil {
		return "", fmt.Errorf("ton_price: %w", err)
	}
	out, _ := json.Marshal(map[string]any{
		"symbol":    "TON",
		"price_usd": assetPrice(a),
		"source":    "ston.fi",
	})
	return string(out), nil
}

type JettonPrice struct{ client *http.Client }

func NewJettonPrice() *JettonPrice {
	return &JettonPrice{client: &http.Client{Timeout: 15 * time.Second}}
}

func (JettonPrice) Name() string   { return "jetton_price" }
func (JettonPrice) Tags() []string { return []string{"ton", "data"} }

func (JettonPrice) Spec() openai.Tool {
	return openai.Tool{
		Type: openai.ToolTypeFunction,
		Function: &openai.FunctionDefinition{
			Name: "jetton_price",
			Description: "Return the current USD price of a TON jetton (token) by its master address, from the STON.fi DEX. " +
				"Pass the `address` from ton_token_search. Returns price_usd, symbol and decimals. Read-only.",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"address": map[string]any{
						"type":        "string",
						"description": "Jetton master address (EQ.../UQ...), e.g. from ton_token_search.",
					},
				},
				"required": []string{"address"},
			},
		},
	}
}

func (t *JettonPrice) Execute(ctx context.Context, args json.RawMessage) (string, error) {
	var p struct {
		Address string `json:"address"`
	}
	if err := json.Unmarshal(args, &p); err != nil {
		return "", fmt.Errorf("jetton_price: invalid arguments: %w", err)
	}
	if strings.TrimSpace(p.Address) == "" {
		return "", fmt.Errorf("jetton_price: `address` is required")
	}
	a, err := fetchStonAsset(ctx, t.client, p.Address)
	if err != nil {
		return "", fmt.Errorf("jetton_price: %w", err)
	}
	decimals := 9
	if a.Decimals != nil {
		decimals = *a.Decimals
	}
	name := a.DisplayName
	if name == "" {
		name = a.Symbol
	}
	out, _ := json.Marshal(map[string]any{
		"address":   p.Address,
		"symbol":    a.Symbol,
		"name":      name,
		"decimals":  decimals,
		"price_usd": assetPrice(a),
		"source":    "ston.fi",
	})
	return string(out), nil
}
