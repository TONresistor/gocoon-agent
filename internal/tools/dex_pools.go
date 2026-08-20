package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/sashabaranov/go-openai"
)

const stonfiPoolsURL = "https://api.ston.fi/v1/pools"

type TONDexPools struct{ client *http.Client }

func NewTONDexPools() *TONDexPools {
	return &TONDexPools{client: &http.Client{Timeout: 45 * time.Second}}
}

func (TONDexPools) Name() string   { return "dex_pools" }
func (TONDexPools) Tags() []string { return []string{"ton", "data"} }

func (TONDexPools) Spec() openai.Tool {
	return openai.Tool{
		Type: openai.ToolTypeFunction,
		Function: &openai.FunctionDefinition{
			Name: "dex_pools",
			Description: "List the deepest STON.fi liquidity pools on TON, sorted by USD TVL (biggest first). Returns each pool's two token addresses, reserves and TVL. " +
				"Use to see where liquidity is concentrated or to answer \"what is the biggest pool\". Token addresses can be resolved to symbols with ton_token_search. Read-only.",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"limit": map[string]any{
						"type":        "integer",
						"description": "Max pools to return (default 10, max 25).",
					},
				},
			},
		},
	}
}

type stPool struct {
	Address       string `json:"address"`
	Token0Address string `json:"token0_address"`
	Token1Address string `json:"token1_address"`
	Reserve0      string `json:"reserve0"`
	Reserve1      string `json:"reserve1"`
	LPTotalSupUSD string `json:"lp_total_supply_usd"`
	LPFee         string `json:"lp_fee"`
}

func (t *TONDexPools) Execute(ctx context.Context, args json.RawMessage) (string, error) {
	var p struct {
		Limit int `json:"limit"`
	}
	_ = json.Unmarshal(args, &p)
	limit := p.Limit
	if limit <= 0 {
		limit = 10
	}
	if limit > 25 {
		limit = 25
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, stonfiPoolsURL, nil)
	if err != nil {
		return "", fmt.Errorf("dex_pools: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	resp, err := t.client.Do(req)
	if err != nil {
		return "", fmt.Errorf("dex_pools: fetch STON.fi pools: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("dex_pools: STON.fi API status %d", resp.StatusCode)
	}

	top, err := streamTopPools(resp.Body, limit)
	if err != nil {
		return "", fmt.Errorf("dex_pools: %w", err)
	}

	results := make([]map[string]any, 0, len(top))
	for _, pt := range top {
		results = append(results, map[string]any{
			"pool_address": pt.p.Address,
			"token0":       pt.p.Token0Address,
			"token1":       pt.p.Token1Address,
			"reserve0":     pt.p.Reserve0,
			"reserve1":     pt.p.Reserve1,
			"tvl_usd":      trimUSD(pt.p.LPTotalSupUSD),
			"lp_fee_pct":   lpFeePct(pt.p.LPFee),
		})
	}

	out, _ := json.Marshal(map[string]any{
		"count":   len(results),
		"pools":   results,
		"sort_by": "tvl_usd desc",
		"note":    "Resolve token0/token1 addresses to symbols with ton_token_search.",
	})
	return string(out), nil
}

type poolTVL struct {
	p   stPool
	tvl float64
}

func streamTopPools(body io.Reader, limit int) ([]poolTVL, error) {
	dec := json.NewDecoder(body)
	if _, err := dec.Token(); err != nil {
		return nil, err
	}
	buf := make([]poolTVL, 0, limit)
	for dec.More() {
		keyTok, err := dec.Token()
		if err != nil {
			return nil, err
		}
		key, _ := keyTok.(string)
		if key != "pool_list" {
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
			var pl stPool
			if err := dec.Decode(&pl); err != nil {
				return nil, err
			}
			buf = insertTopPool(buf, poolTVL{p: pl, tvl: tvlFloat(pl.LPTotalSupUSD)}, limit)
		}
		break
	}

	for i, j := 0, len(buf)-1; i < j; i, j = i+1, j-1 {
		buf[i], buf[j] = buf[j], buf[i]
	}
	return buf, nil
}

func insertTopPool(buf []poolTVL, item poolTVL, limit int) []poolTVL {
	if len(buf) < limit {
		buf = append(buf, item)
		for i := len(buf) - 1; i > 0 && buf[i].tvl < buf[i-1].tvl; i-- {
			buf[i], buf[i-1] = buf[i-1], buf[i]
		}
		return buf
	}
	if item.tvl <= buf[0].tvl {
		return buf
	}
	buf[0] = item
	for i := 0; i+1 < len(buf) && buf[i].tvl > buf[i+1].tvl; i++ {
		buf[i], buf[i+1] = buf[i+1], buf[i]
	}
	return buf
}

func tvlFloat(s string) float64 {
	f, _ := strconv.ParseFloat(s, 64)
	return f
}

func trimUSD(s string) string {
	f, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return s
	}
	return strconv.FormatFloat(f, 'f', 2, 64)
}

func lpFeePct(s string) string {
	bps, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return ""
	}
	return strconv.FormatFloat(bps/100, 'f', -1, 64)
}
