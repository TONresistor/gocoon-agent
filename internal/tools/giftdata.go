package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/sashabaranov/go-openai"
)

type GiftFloor struct {
	endpoint string
	token    string
	client   *http.Client
}

func NewGiftFloor(endpoint, token string) *GiftFloor {
	return &GiftFloor{
		endpoint: strings.TrimRight(endpoint, "/") + "/api/v1/gifts",
		token:    token,
		client:   &http.Client{Timeout: 30 * time.Second},
	}
}

func (GiftFloor) Name() string   { return "gift_floor" }
func (GiftFloor) Tags() []string { return []string{"gifts"} }

func (GiftFloor) Spec() openai.Tool {
	return openai.Tool{
		Type: openai.ToolTypeFunction,
		Function: &openai.FunctionDefinition{
			Name:        "gift_floor",
			Description: "Telegram Gifts market data: the floor (lowest) price of a gift collection in TON across marketplaces (getgems, mrkt, portals, tonnel). Give a collection name (e.g. \"Plush Pepe\") for that collection's floors; omit it to get the top collections by market cap. Data is live and authoritative: base your answer on it.",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"collection": map[string]any{
						"type":        "string",
						"description": "Gift collection name (e.g. \"Plush Pepe\"). Omit for the top collections by market cap.",
					},
				},
			},
		},
	}
}

func (g *GiftFloor) Execute(ctx context.Context, args json.RawMessage) (string, error) {
	var p struct {
		Collection string `json:"collection"`
	}
	_ = json.Unmarshal(args, &p)
	var path string
	q := url.Values{}
	if collection := strings.TrimSpace(p.Collection); collection != "" {
		path = "/get_unique_gifts_price_list"
		q.Set("collection_name", collection)
	} else {
		path = "/get_gifts_collections_marketcap"
	}
	out, err := getGiftAsset(ctx, g.client, g.endpoint+path, g.token, q)
	if err != nil {
		return "", fmt.Errorf("gift_floor: %w", err)
	}
	return out, nil
}

type GiftCollectionStats struct {
	endpoint string
	token    string
	client   *http.Client
}

func NewGiftCollectionStats(endpoint, token string) *GiftCollectionStats {
	return &GiftCollectionStats{
		endpoint: strings.TrimRight(endpoint, "/") + "/api/v1/gifts/get_gifts_collections_health_index",
		token:    token,
		client:   &http.Client{Timeout: 30 * time.Second},
	}
}

func (GiftCollectionStats) Name() string   { return "gift_collection_stats" }
func (GiftCollectionStats) Tags() []string { return []string{"gifts"} }

func (GiftCollectionStats) Spec() openai.Tool {
	return openai.Tool{
		Type: openai.ToolTypeFunction,
		Function: &openai.FunctionDefinition{
			Name:        "gift_collection_stats",
			Description: "Telegram Gift collection stats: market cap (TON), liquidity, a health index, and a greed score with its components (whale concentration, hidden/upgrade/refund ratios). Give a collection name for that collection; omit it for the top collections by market cap. Use this to judge how big, liquid, healthy or risky a gift collection is.",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"collection": map[string]any{
						"type":        "string",
						"description": "Gift collection name. Omit for the top collections by market cap.",
					},
				},
			},
		},
	}
}

func (g *GiftCollectionStats) Execute(ctx context.Context, args json.RawMessage) (string, error) {
	var p struct {
		Collection string `json:"collection"`
	}
	if err := json.Unmarshal(args, &p); err != nil {
		return "", fmt.Errorf("gift_collection_stats: invalid arguments: %w", err)
	}
	out, err := getGiftAsset(ctx, g.client, g.endpoint, g.token, nil)
	if err != nil {
		return "", fmt.Errorf("gift_collection_stats: %w", err)
	}
	collection := strings.TrimSpace(p.Collection)
	if collection == "" {
		return out, nil
	}
	filtered, err := selectGiftCollection([]byte(out), collection)
	if err != nil {
		return "", fmt.Errorf("gift_collection_stats: %w", err)
	}
	return filtered, nil
}

func selectGiftCollection(body []byte, collection string) (string, error) {
	var payload any
	dec := json.NewDecoder(strings.NewReader(string(body)))
	dec.UseNumber()
	if err := dec.Decode(&payload); err != nil {
		return "", fmt.Errorf("decode provider response: %w", err)
	}
	match, ok := findGiftCollection(payload, collection)
	if !ok {
		return "", fmt.Errorf("collection %q not found in provider response", collection)
	}
	out, err := json.Marshal(match)
	if err != nil {
		return "", fmt.Errorf("encode filtered response: %w", err)
	}
	return string(out), nil
}

func findGiftCollection(value any, wanted string) (any, bool) {
	equal := func(value string) bool {
		return strings.EqualFold(strings.TrimSpace(value), strings.TrimSpace(wanted))
	}
	switch value := value.(type) {
	case []any:
		for _, item := range value {
			if match, ok := findGiftCollection(item, wanted); ok {
				return match, true
			}
		}
	case map[string]any:
		for _, field := range []string{"collection_name", "collection", "telegram_gift_title", "name"} {
			if name, ok := value[field].(string); ok && equal(name) {
				return value, true
			}
		}
		for key, item := range value {
			if equal(key) {
				return map[string]any{key: item}, true
			}
		}
		for _, field := range []string{"data", "collections", "items", "results"} {
			if item, ok := value[field]; ok {
				if match, ok := findGiftCollection(item, wanted); ok {
					return match, true
				}
			}
		}
	}
	return nil, false
}

type GiftRecentSales struct {
	endpoint string
	token    string
	client   *http.Client
}

func NewGiftRecentSales(endpoint, token string) *GiftRecentSales {
	return &GiftRecentSales{
		endpoint: strings.TrimRight(endpoint, "/") + "/api/v1/gifts/get_unique_last_sales",
		token:    token,
		client:   &http.Client{Timeout: 30 * time.Second},
	}
}

func (GiftRecentSales) Name() string   { return "gift_recent_sales" }
func (GiftRecentSales) Tags() []string { return []string{"gifts"} }

func (GiftRecentSales) Spec() openai.Tool {
	return openai.Tool{
		Type: openai.ToolTypeFunction,
		Function: &openai.FunctionDefinition{
			Name:        "gift_recent_sales",
			Description: "Recent sales of a Telegram Gift collection (model, price in TON, marketplace, time). Use it to gauge what is selling and at what price right now. Requires a collection name.",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"collection": map[string]any{
						"type":        "string",
						"description": "Gift collection name (e.g. \"Loot Bag\").",
					},
				},
				"required": []string{"collection"},
			},
		},
	}
}

func (g *GiftRecentSales) Execute(ctx context.Context, args json.RawMessage) (string, error) {
	var p struct {
		Collection string `json:"collection"`
	}
	_ = json.Unmarshal(args, &p)
	if strings.TrimSpace(p.Collection) == "" {
		return "", fmt.Errorf("gift_recent_sales: missing collection")
	}
	q := url.Values{"collection_name": {strings.TrimSpace(p.Collection)}, "limit": {"10"}}
	out, err := getGiftAsset(ctx, g.client, g.endpoint, g.token, q)
	if err != nil {
		return "", fmt.Errorf("gift_recent_sales: %w", err)
	}
	return out, nil
}

type GiftMarketVolume struct {
	endpoint string
	token    string
	client   *http.Client
}

func NewGiftMarketVolume(endpoint, token string) *GiftMarketVolume {
	return &GiftMarketVolume{
		endpoint: strings.TrimRight(endpoint, "/") + "/api/v1/gifts/get_providers_volumes",
		token:    token,
		client:   &http.Client{Timeout: 30 * time.Second},
	}
}

func (GiftMarketVolume) Name() string   { return "gift_market_volume" }
func (GiftMarketVolume) Tags() []string { return []string{"gifts"} }

func (GiftMarketVolume) Spec() openai.Tool {
	return openai.Tool{
		Type: openai.ToolTypeFunction,
		Function: &openai.FunctionDefinition{
			Name:        "gift_market_volume",
			Description: "Telegram Gift marketplaces' sales volumes: total and last-hour sales count and revenue (TON) per marketplace (getgems, mrkt, portals, tonnel). Use it to see how active the gift market is and which marketplace dominates. No arguments.",
			Parameters: map[string]any{
				"type":       "object",
				"properties": map[string]any{},
			},
		},
	}
}

func (g *GiftMarketVolume) Execute(ctx context.Context, _ json.RawMessage) (string, error) {
	out, err := getGiftAsset(ctx, g.client, g.endpoint, g.token, nil)
	if err != nil {
		return "", fmt.Errorf("gift_market_volume: %w", err)
	}
	return out, nil
}

type GiftUserValue struct {
	endpoint string
	token    string
	client   *http.Client
}

func NewGiftUserValue(endpoint, token string) *GiftUserValue {
	return &GiftUserValue{
		endpoint: strings.TrimRight(endpoint, "/") + "/api/v1/gifts/get_user_profile_price",
		token:    token,
		client:   &http.Client{Timeout: 30 * time.Second},
	}
}

func (GiftUserValue) Name() string   { return "gift_user_value" }
func (GiftUserValue) Tags() []string { return []string{"gifts"} }

func (GiftUserValue) Spec() openai.Tool {
	return openai.Tool{
		Type: openai.ToolTypeFunction,
		Function: &openai.FunctionDefinition{
			Name:        "gift_user_value",
			Description: "Estimate the value (in TON) of a Telegram user's gift collection, with their top gifts and floor prices. Requires a Telegram username. Note: the total covers the gifts shown, not necessarily the whole profile, and some accounts return no data.",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"username": map[string]any{
						"type":        "string",
						"description": "Telegram username (with or without @).",
					},
				},
				"required": []string{"username"},
			},
		},
	}
}

func (g *GiftUserValue) Execute(ctx context.Context, args json.RawMessage) (string, error) {
	var p struct {
		Username string `json:"username"`
	}
	_ = json.Unmarshal(args, &p)
	if strings.TrimSpace(p.Username) == "" {
		return "", fmt.Errorf("gift_user_value: missing username")
	}
	q := url.Values{"username": {strings.TrimPrefix(strings.TrimSpace(p.Username), "@")}, "limit": {strconv.Itoa(10)}}
	out, err := getGiftAsset(ctx, g.client, g.endpoint, g.token, q)
	if err != nil {
		return "", fmt.Errorf("gift_user_value: %w", err)
	}
	return out, nil
}

func getGiftAsset(ctx context.Context, client *http.Client, endpoint, token string, q url.Values) (string, error) {
	if len(q) > 0 {
		endpoint += "?" + q.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("x-api-token", token)
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer func() { _ = resp.Body.Close() }()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 256<<10))
	if resp.StatusCode/100 != 2 {
		return "", fmt.Errorf("GiftAsset HTTP %d: %s", resp.StatusCode, providerError(body))
	}
	if !json.Valid(body) {
		return "", fmt.Errorf("GiftAsset returned invalid JSON")
	}
	return string(body), nil
}
