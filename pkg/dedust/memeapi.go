package dedust

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

const uranusTag = "dedust_v3_memepad"

const coinsURL = "https://mainnet.api.dedust.io/v4/api/coins"

type Coin struct {
	AddressRaw   string
	Ticker       string
	Name         string
	Description  string
	ImageURL     string
	Decimals     int
	MarketCapUSD string
	PriceUSD     string
	PriceTON     string
	LiquidityTON string
	Holders      int
	Change24h    float64
	CreatedAt    string
	IsUranus     bool
}

type Client struct {
	http *http.Client
}

func NewClient() *Client {
	return &Client{http: &http.Client{Timeout: 15 * time.Second}}
}

func (c *Client) Search(ctx context.Context, query string, limit int, onlyUranus bool) ([]Coin, error) {
	return c.fetch(ctx, url.Values{"query": {strings.TrimSpace(query)}}, limit, onlyUranus)
}

func (c *Client) ByAddress(ctx context.Context, rawAddr string) (*Coin, error) {
	raw := normalizeRaw(rawAddr)
	if raw == "" {
		return nil, fmt.Errorf("dedust: empty address")
	}
	coins, err := c.fetch(ctx, url.Values{"query": {"jetton:" + raw}}, 1, false)
	if err != nil {
		return nil, err
	}
	if len(coins) == 0 {
		return nil, nil
	}
	return &coins[0], nil
}

func (c *Client) Latest(ctx context.Context, order string, limit int, onlyUranus bool) ([]Coin, error) {
	if order != "asc" && order != "desc" {
		order = "desc"
	}
	return c.fetch(ctx, url.Values{"sort": {"age"}, "order": {order}}, limit, onlyUranus)
}

func (c *Client) fetch(ctx context.Context, q url.Values, limit int, onlyUranus bool) ([]Coin, error) {
	if limit <= 0 || limit > 50 {
		limit = 20
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, coinsURL+"?"+q.Encode(), nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("dedust: request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4*1024*1024))
	if resp.StatusCode/100 != 2 {
		return nil, fmt.Errorf("dedust: http %d", resp.StatusCode)
	}
	var raw struct {
		Items []apiCoin `json:"items"`
	}
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, fmt.Errorf("dedust: decode: %w", err)
	}
	out := make([]Coin, 0, len(raw.Items))
	for _, it := range raw.Items {
		coin := it.toCoin()
		if onlyUranus && !coin.IsUranus {
			continue
		}
		out = append(out, coin)
		if len(out) >= limit {
			break
		}
	}
	return out, nil
}

const portfolioURL = "https://mainnet.api.dedust.io/v4/api/portfolio"

type Holding struct {
	AddressRaw       string
	Ticker           string
	Name             string
	Decimals         int
	BalanceFormatted string
	JettonWallet     string
	ValueTON         string
	AuthorRaw        string
	CurveCollected   string
	CurveMax         string
}

func (c *Client) Holdings(ctx context.Context, walletAddr string) ([]Holding, error) {
	w := strings.TrimSpace(walletAddr)
	if w == "" {
		return nil, fmt.Errorf("dedust: empty wallet address")
	}
	u := portfolioURL + "/" + url.PathEscape(w) + "?memecoin_extra_details=true"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("dedust: portfolio request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4*1024*1024))
	if resp.StatusCode/100 != 2 {
		return nil, fmt.Errorf("dedust: portfolio http %d", resp.StatusCode)
	}
	var raw struct {
		JettonBalances []apiBalance `json:"jetton_balances"`
	}
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, fmt.Errorf("dedust: portfolio decode: %w", err)
	}
	out := make([]Holding, 0, len(raw.JettonBalances))
	for _, b := range raw.JettonBalances {
		if b.Extra == nil || b.Extra.ContractType != uranusTag {
			continue
		}
		out = append(out, Holding{
			AddressRaw:       normalizeRaw(b.Asset),
			Ticker:           b.Metadata.Ticker,
			Name:             b.Metadata.Name,
			Decimals:         b.Metadata.Decimals,
			BalanceFormatted: b.BalanceFormatted,
			JettonWallet:     b.JettonWallet,
			ValueTON:         b.ValueTON,
			AuthorRaw:        normalizeRaw(b.Extra.Author),
			CurveCollected:   b.Extra.CurveCollected,
			CurveMax:         b.Extra.CurveMax,
		})
	}
	return out, nil
}

type Asset struct {
	AddressRaw       string
	Ticker           string
	Name             string
	BalanceFormatted string
	ValueTON         string
}

func (c *Client) Portfolio(ctx context.Context, walletAddr string) ([]Asset, error) {
	w := strings.TrimSpace(walletAddr)
	if w == "" {
		return nil, fmt.Errorf("dedust: empty wallet address")
	}
	u := portfolioURL + "/" + url.PathEscape(w)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("dedust: portfolio request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4*1024*1024))
	if resp.StatusCode/100 != 2 {
		return nil, fmt.Errorf("dedust: portfolio http %d", resp.StatusCode)
	}
	var raw struct {
		JettonBalances []apiBalance `json:"jetton_balances"`
	}
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, fmt.Errorf("dedust: portfolio decode: %w", err)
	}
	out := make([]Asset, 0, len(raw.JettonBalances))
	for _, b := range raw.JettonBalances {
		if !strings.HasPrefix(b.Asset, "jetton:") {
			continue
		}
		if tonFloat(b.BalanceFormatted) <= 0 {
			continue
		}
		out = append(out, Asset{
			AddressRaw:       normalizeRaw(b.Asset),
			Ticker:           b.Metadata.Ticker,
			Name:             b.Metadata.Name,
			BalanceFormatted: b.BalanceFormatted,
			ValueTON:         b.ValueTON,
		})
	}

	sort.SliceStable(out, func(i, j int) bool {
		return tonFloat(out[i].ValueTON) > tonFloat(out[j].ValueTON)
	})
	if len(out) > 50 {
		out = out[:50]
	}
	return out, nil
}

func tonFloat(s string) float64 {
	f, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil {
		return 0
	}
	return f
}

type apiBalance struct {
	Asset            string `json:"asset"`
	BalanceFormatted string `json:"balance_formatted"`
	JettonWallet     string `json:"jetton_wallet"`
	ValueTON         string `json:"value_ton"`
	Metadata         struct {
		Decimals int    `json:"decimals"`
		Name     string `json:"name"`
		Ticker   string `json:"ticker"`
	} `json:"metadata"`
	Extra *struct {
		Author         string `json:"author"`
		ContractType   string `json:"contract_type"`
		CurveCollected string `json:"curve_ton_collected"`
		CurveMax       string `json:"curve_ton_max"`
	} `json:"memecoin_extra_details"`
}

type apiCoin struct {
	Asset     string   `json:"asset"`
	MarketCap string   `json:"market_cap"`
	Liquidity string   `json:"liquidity"`
	Holders   int      `json:"holders"`
	CreatedAt string   `json:"created_at"`
	Tags      []string `json:"tags"`
	Metadata  struct {
		Decimals    int    `json:"decimals"`
		Description string `json:"description"`
		ImageURL    string `json:"image_url"`
		Name        string `json:"name"`
		Ticker      string `json:"ticker"`
		USDPrice    string `json:"usd_price"`
	} `json:"metadata"`
	Price struct {
		TONValue  string `json:"ton_value"`
		USDChange struct {
			H24 float64 `json:"h24"`
		} `json:"usd_change"`
	} `json:"price"`
}

func (a apiCoin) toCoin() Coin {
	isUranus := false
	for _, t := range a.Tags {
		if t == uranusTag {
			isUranus = true
			break
		}
	}
	return Coin{
		AddressRaw:   normalizeRaw(a.Asset),
		Ticker:       a.Metadata.Ticker,
		Name:         a.Metadata.Name,
		Description:  a.Metadata.Description,
		ImageURL:     a.Metadata.ImageURL,
		Decimals:     a.Metadata.Decimals,
		MarketCapUSD: a.MarketCap,
		PriceUSD:     a.Metadata.USDPrice,
		PriceTON:     a.Price.TONValue,
		LiquidityTON: a.Liquidity,
		Holders:      a.Holders,
		Change24h:    a.Price.USDChange.H24,
		CreatedAt:    a.CreatedAt,
		IsUranus:     isUranus,
	}
}

func (c Coin) LiquidityFloat() float64 {
	f, _ := strconv.ParseFloat(strings.TrimSpace(c.LiquidityTON), 64)
	return f
}

func normalizeRaw(s string) string {
	s = strings.TrimSpace(s)
	s = strings.TrimPrefix(s, "jetton:")
	return s
}
