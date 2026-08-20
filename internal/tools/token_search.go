package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/sashabaranov/go-openai"
)

const stonfiAssetsURL = "https://api.ston.fi/v1/assets"

type TONTokenSearch struct {
	client *http.Client
}

func NewTONTokenSearch() *TONTokenSearch {
	return &TONTokenSearch{client: &http.Client{Timeout: 20 * time.Second}}
}

func (TONTokenSearch) Name() string   { return "ton_token_search" }
func (TONTokenSearch) Tags() []string { return []string{"ton", "data"} }

func (TONTokenSearch) Spec() openai.Tool {
	return openai.Tool{
		Type: openai.ToolTypeFunction,
		Function: &openai.FunctionDefinition{
			Name: "ton_token_search",
			Description: "Search TON jettons by name or symbol on the STON.fi catalogue. " +
				"Returns each match's symbol, name, jetton master address, decimals, USD price " +
				"and a verified flag. Use this FIRST to turn a token name like \"USDT\" or \"NOT\" " +
				"into the address + decimals that ton_swap_quote / ton_swap require. Prefer a " +
				"verified result; verify the token address and market data before swapping.",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"query": map[string]any{
						"type":        "string",
						"description": "Token name or symbol, e.g. \"usdt\", \"not\", \"ston\".",
					},
					"limit": map[string]any{
						"type":        "integer",
						"description": "Max results (default 8, max 25).",
					},
				},
				"required": []string{"query"},
			},
		},
	}
}

type stAsset struct {
	ContractAddress    string   `json:"contract_address"`
	Symbol             string   `json:"symbol"`
	DisplayName        string   `json:"display_name"`
	Decimals           *int     `json:"decimals"`
	Kind               string   `json:"kind"`
	Blacklisted        bool     `json:"blacklisted"`
	Deprecated         bool     `json:"deprecated"`
	Community          bool     `json:"community"`
	DefaultSymbol      bool     `json:"default_symbol"`
	Tags               []string `json:"tags"`
	DexPriceUSD        string   `json:"dex_price_usd"`
	ThirdPartyPriceUSD string   `json:"third_party_price_usd"`
}

type tokenHit struct {
	Symbol   string `json:"symbol"`
	Name     string `json:"name"`
	Address  string `json:"address"`
	Decimals int    `json:"decimals"`
	PriceUSD string `json:"price_usd,omitempty"`
	Verified bool   `json:"verified"`
	score    int
}

func (t *TONTokenSearch) Execute(ctx context.Context, args json.RawMessage) (string, error) {
	var p struct {
		Query string `json:"query"`
		Limit int    `json:"limit"`
	}
	if err := json.Unmarshal(args, &p); err != nil {
		return "", fmt.Errorf("ton_token_search: invalid arguments: %w", err)
	}
	q := normTok(p.Query)
	if q == "" {
		return "", fmt.Errorf("ton_token_search: `query` is required")
	}
	limit := p.Limit
	if limit <= 0 {
		limit = 8
	}
	if limit > 25 {
		limit = 25
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, stonfiAssetsURL, nil)
	if err != nil {
		return "", fmt.Errorf("ton_token_search: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	resp, err := t.client.Do(req)
	if err != nil {
		return "", fmt.Errorf("ton_token_search: fetch STON.fi assets: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("ton_token_search: STON.fi API status %d", resp.StatusCode)
	}

	hits, err := scoreAssets(resp.Body, q)
	if err != nil {
		return "", fmt.Errorf("ton_token_search: %w", err)
	}

	sort.SliceStable(hits, func(i, j int) bool { return hits[i].score > hits[j].score })
	if len(hits) > limit {
		hits = hits[:limit]
	}

	out, _ := json.Marshal(map[string]any{
		"query":   p.Query,
		"count":   len(hits),
		"results": hits,
		"note":    "Pass a result's `address` (and `decimals` if not 9) to ton_swap_quote/ton_swap.",
	})
	return string(out), nil
}

func scoreAssets(body interface{ Read([]byte) (int, error) }, q string) ([]tokenHit, error) {
	dec := json.NewDecoder(body)
	if _, err := dec.Token(); err != nil {
		return nil, err
	}
	var hits []tokenHit
	const maxCollect = 800
	for dec.More() {
		keyTok, err := dec.Token()
		if err != nil {
			return nil, err
		}
		key, _ := keyTok.(string)
		if key != "asset_list" {
			var skip json.RawMessage
			if err := dec.Decode(&skip); err != nil {
				return nil, err
			}
			continue
		}
		if _, err := dec.Token(); err != nil {
			return nil, err
		}
		for dec.More() {
			var a stAsset
			if err := dec.Decode(&a); err != nil {
				return nil, err
			}
			if a.Blacklisted || a.Deprecated || a.Kind == "Ton" || a.ContractAddress == "" {
				continue
			}
			score := scoreAsset(&a, q)
			if score == 0 {
				continue
			}
			dec := 9
			if a.Decimals != nil {
				dec = *a.Decimals
			}
			price := a.DexPriceUSD
			if price == "" {
				price = a.ThirdPartyPriceUSD
			}
			name := a.DisplayName
			if name == "" {
				name = a.Symbol
			}
			hits = append(hits, tokenHit{
				Symbol:   a.Symbol,
				Name:     name,
				Address:  a.ContractAddress,
				Decimals: dec,
				PriceUSD: price,
				Verified: a.DefaultSymbol,
				score:    score,
			})
			if len(hits) >= maxCollect {
				break
			}
		}
		break
	}
	return hits, nil
}

func normTok(s string) string {
	return strings.ReplaceAll(strings.ToLower(strings.TrimSpace(s)), "₮", "t")
}

func scoreAsset(a *stAsset, q string) int {
	symbol := normTok(a.Symbol)
	name := normTok(a.DisplayName)

	var score int
	switch {
	case symbol == q:
		score = 100
	case strings.HasPrefix(symbol, q):
		score = 80
	case strings.Contains(symbol, q):
		score = 60
	case name == q:
		score = 50
	case strings.HasPrefix(name, q):
		score = 40
	case strings.Contains(name, q):
		score = 30
	default:
		return 0
	}
	if a.DefaultSymbol {
		score += 1000
	}
	for _, tag := range a.Tags {
		switch tag {
		case "asset:essential":
			score += 10
		case "asset:popular":
			score += 5
		}
	}
	if !a.Community {
		score += 3
	}
	return score
}
