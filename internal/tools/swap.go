package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"math/big"
	"strings"
	"time"

	"github.com/sashabaranov/go-openai"
	"github.com/xssnick/tonutils-go/address"
)

const (
	routerQuoteTimeout = 25 * time.Second
	routerBuildTimeout = 35 * time.Second
	routerTrackTimeout = 90 * time.Second
)

type SwapRouter interface {
	Quote(ctx context.Context, p QuoteParams) (*RouterQuote, error)
	PrepareSwap(ctx context.Context, quoteID string) (*PreparedSwap, error)
	TrackSwap(ctx context.Context, quoteID, outgoingTxHash string) (*RouterTrade, error)
}

type SwapWallet interface {
	SendSwap(ctx context.Context, msgs []RouterMessage) (txHash string, err error)
}

type AssetRef struct {
	Jetton   string
	Decimals int
}

type QuoteParams struct {
	In          AssetRef
	Out         AssetRef
	InputUnits  string
	SlippageBps uint32
}

type RouterQuote struct {
	QuoteID        string
	ResolverName   string
	OutputUnits    string
	MinOutputUnits string
	GasBudget      string
	Params         QuoteParams
	ExpiresAt      time.Time
}

type RouterMessage struct {
	To           string
	AmountNano   string
	PayloadHex   string
	StateInitHex string
}

type PreparedSwap struct {
	Quote    *RouterQuote
	Messages []RouterMessage
}

type TradeStatus string

const (
	TradeFullyFilled     TradeStatus = "fully_filled"
	TradePartiallyFilled TradeStatus = "partially_filled"
	TradeCancelled       TradeStatus = "cancelled"
	TradeFailed          TradeStatus = "failed"
)

type RouterTrade struct {
	Status         TradeStatus
	OutgoingTxHash string
}

const defaultSlippageBps = 100

type TONSwapQuote struct{ r SwapRouter }

func NewTONSwapQuote(r SwapRouter) *TONSwapQuote { return &TONSwapQuote{r: r} }

func (TONSwapQuote) Name() string   { return "ton_swap_quote" }
func (TONSwapQuote) Tags() []string { return []string{"ton", "swap"} }

func (TONSwapQuote) Spec() openai.Tool {
	return openai.Tool{
		Type: openai.ToolTypeFunction,
		Function: &openai.FunctionDefinition{
			Name: "ton_swap_quote",
			Description: "Preview the price of swapping one TON asset for another via the " +
				"Omniston aggregator (routes across DeDust, STON.fi and others). Read-only: " +
				"it moves NOTHING. Use it to show the user the expected output, the guaranteed " +
				"minimum, the route and the gas budget BEFORE proposing ton_swap. Assets are " +
				"\"TON\" or a jetton master address; for a token given by name/symbol (USDT, NOT, " +
				"...), call ton_token_search FIRST to get its address and decimals.",
			Parameters: swapParamsSchema(),
		},
	}
}

func (t *TONSwapQuote) Execute(ctx context.Context, args json.RawMessage) (string, error) {
	p, err := parseSwapArgs(args)
	if err != nil {
		return "", err
	}
	params, err := p.toQuoteParams()
	if err != nil {
		return "", err
	}
	qctx, cancel := context.WithTimeout(ctx, routerQuoteTimeout)
	defer cancel()
	q, err := t.r.Quote(qctx, params)
	if err != nil {
		return "", fmt.Errorf("ton_swap_quote: %w", err)
	}
	out, _ := json.Marshal(map[string]any{
		"quote_id":       q.QuoteID,
		"from":           p.fromLabel(),
		"to":             p.toLabel(),
		"amount_in":      p.Amount,
		"expected_out":   formatUnits(q.OutputUnits, p.outDecimals()),
		"minimum_out":    formatUnits(q.MinOutputUnits, p.outDecimals()),
		"route":          q.ResolverName,
		"gas_budget_ton": formatUnits(q.GasBudget, 9),
		"slippage_bps":   p.Slippage,
		"expires_at":     q.ExpiresAt.UTC().Format(time.RFC3339),
		"note":           "Quote prepared. Use quote_id with ton_swap while it remains valid.",
	})
	return string(out), nil
}

type TONSwap struct {
	r SwapRouter
	w SwapWallet
}

func NewTONSwap(r SwapRouter, w SwapWallet) *TONSwap { return &TONSwap{r: r, w: w} }

func (TONSwap) Name() string   { return "ton_swap" }
func (TONSwap) Tags() []string { return []string{"ton", "swap", "write"} }

func (TONSwap) Spec() openai.Tool {
	return openai.Tool{
		Type: openai.ToolTypeFunction,
		Function: &openai.FunctionDefinition{
			Name: "ton_swap",
			Description: "Execute one previously prepared Omniston quote from the agent's own wallet. " +
				"This tool accepts only the quote_id returned by ton_swap_quote and may run autonomously " +
				"when enabled for the owner DM.",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"quote_id": map[string]any{
						"type":        "string",
						"description": "Exact quote_id returned by ton_swap_quote.",
					},
				},
				"required":             []string{"quote_id"},
				"additionalProperties": false,
			},
		},
	}
}

func (t *TONSwap) Execute(ctx context.Context, args json.RawMessage) (string, error) {
	var payload map[string]json.RawMessage
	if err := json.Unmarshal(args, &payload); err != nil {
		return "", fmt.Errorf("ton_swap: invalid arguments: %w", err)
	}
	rawQuoteID, ok := payload["quote_id"]
	if !ok || len(payload) != 1 {
		return "", fmt.Errorf("ton_swap: only quote_id is accepted")
	}
	var quoteID string
	if err := json.Unmarshal(rawQuoteID, &quoteID); err != nil {
		return "", fmt.Errorf("ton_swap: quote_id must be a string")
	}
	quoteID = strings.TrimSpace(quoteID)
	if quoteID == "" || len(quoteID) > 512 {
		return "", fmt.Errorf("ton_swap: quote_id is required")
	}

	bctx, cancel := context.WithTimeout(ctx, routerBuildTimeout)
	prepared, err := t.r.PrepareSwap(bctx, quoteID)
	cancel()
	if err != nil {
		return "", fmt.Errorf("ton_swap: %w", err)
	}
	if prepared == nil || prepared.Quote == nil || prepared.Quote.QuoteID != quoteID {
		return "", fmt.Errorf("ton_swap: router returned a mismatched quote")
	}
	if len(prepared.Messages) == 0 {
		return "", fmt.Errorf("ton_swap: aggregator returned no messages")
	}
	txHash, err := t.w.SendSwap(ctx, prepared.Messages)
	if err != nil {
		return "", fmt.Errorf("ton_swap: send: %w", err)
	}
	q := prepared.Quote
	base := map[string]any{
		"quote_id":    q.QuoteID,
		"submitted":   true,
		"settled":     false,
		"swapped":     false,
		"from":        assetLabel(q.Params.In),
		"to":          assetLabel(q.Params.Out),
		"amount_in":   formatUnits(q.Params.InputUnits, q.Params.In.Decimals),
		"minimum_out": formatUnits(q.MinOutputUnits, q.Params.Out.Decimals),
		"route":       q.ResolverName,
		"tx_hash":     txHash,
	}

	tctx, trackCancel := context.WithTimeout(ctx, routerTrackTimeout)
	trade, trackErr := t.r.TrackSwap(tctx, q.QuoteID, txHash)
	trackCancel()
	if trackErr != nil {
		base["status"] = "tracking_unavailable"
		base["note"] = "The wallet transaction was submitted, but Omniston settlement tracking did not reach a final state. Check the transaction before retrying."
		out, _ := json.Marshal(base)
		return string(out), nil
	}
	if trade == nil {
		base["status"] = "tracking_unavailable"
		base["note"] = "The wallet transaction was submitted, but Omniston returned no settlement state. Check the transaction before retrying."
		out, _ := json.Marshal(base)
		return string(out), nil
	}
	base["settled"] = true
	base["status"] = trade.Status
	base["swapped"] = trade.Status == TradeFullyFilled
	if trade.OutgoingTxHash != "" {
		base["outgoing_tx_hash"] = trade.OutgoingTxHash
	}
	if trade.Status == TradeFullyFilled {
		base["note"] = "Omniston reports the swap as fully filled."
	} else {
		base["note"] = "Omniston reached a final state without a full fill."
	}
	out, _ := json.Marshal(base)
	return string(out), nil
}

type swapArgs struct {
	From         string `json:"from"`
	To           string `json:"to"`
	Amount       string `json:"amount"`
	FromDecimals *int   `json:"from_decimals,omitempty"`
	ToDecimals   *int   `json:"to_decimals,omitempty"`
	Slippage     uint32 `json:"max_slippage_bps,omitempty"`
}

func parseSwapArgs(args json.RawMessage) (*swapArgs, error) {
	var a swapArgs
	if err := json.Unmarshal(args, &a); err != nil {
		return nil, fmt.Errorf("invalid arguments: %w", err)
	}
	a.From = strings.TrimSpace(a.From)
	a.To = strings.TrimSpace(a.To)
	a.Amount = strings.TrimSpace(a.Amount)
	if a.From == "" {
		a.From = "TON"
	}
	if a.To == "" {
		return nil, fmt.Errorf("`to` asset is required (\"TON\" or a jetton master address)")
	}
	if a.Amount == "" {
		return nil, fmt.Errorf("`amount` is required")
	}
	if a.Slippage == 0 {
		a.Slippage = defaultSlippageBps
	}
	if a.Slippage > 10_000 {
		return nil, fmt.Errorf("`max_slippage_bps` must be between 1 and 10000")
	}

	if err := requireAddressOrTON(a.From); err != nil {
		return nil, err
	}
	if err := requireAddressOrTON(a.To); err != nil {
		return nil, err
	}

	if !strings.EqualFold(a.From, "TON") && a.FromDecimals == nil {
		return nil, fmt.Errorf("`from_decimals` is required for a non-TON input asset. "+
			"Call ton_token_search with query %q to get its decimals, then pass from_decimals.", a.From)
	}
	if !strings.EqualFold(a.To, "TON") && a.ToDecimals == nil {
		return nil, fmt.Errorf("`to_decimals` is required for a non-TON output asset. "+
			"Call ton_token_search with query %q to get its decimals, then pass to_decimals.", a.To)
	}
	if a.FromDecimals != nil && (*a.FromDecimals < 0 || *a.FromDecimals > 30) {
		return nil, fmt.Errorf("`from_decimals` must be between 0 and 30")
	}
	if a.ToDecimals != nil && (*a.ToDecimals < 0 || *a.ToDecimals > 30) {
		return nil, fmt.Errorf("`to_decimals` must be between 0 and 30")
	}
	if _, err := toBaseUnits(a.Amount, a.fromDecimals()); err != nil {
		return nil, fmt.Errorf("`amount`: %w", err)
	}
	return &a, nil
}

func requireAddressOrTON(asset string) error {
	if strings.EqualFold(asset, "TON") {
		return nil
	}
	a, err := address.ParseAddr(asset)
	if err == nil && !a.IsTestnetOnly() && a.Workchain() == 0 {
		return nil
	}
	return fmt.Errorf("%q is not a jetton master address. Call ton_token_search with query %q "+
		"to get its address and decimals, then pass that address here.", asset, asset)
}

func (a *swapArgs) fromDecimals() int { return decimalsOr(a.From, a.FromDecimals) }
func (a *swapArgs) outDecimals() int  { return decimalsOr(a.To, a.ToDecimals) }

func decimalsOr(asset string, override *int) int {
	if strings.EqualFold(asset, "TON") {
		return 9
	}
	if override != nil {
		return *override
	}
	return 9
}

func (a *swapArgs) asset(name string, decimals int) AssetRef {
	if strings.EqualFold(name, "TON") {
		return AssetRef{Jetton: "", Decimals: 9}
	}
	return AssetRef{Jetton: name, Decimals: decimals}
}

func (a *swapArgs) fromLabel() string { return strings.ToUpper(shortAsset(a.From)) }
func (a *swapArgs) toLabel() string   { return strings.ToUpper(shortAsset(a.To)) }

func (a *swapArgs) toQuoteParams() (QuoteParams, error) {
	inputUnits, err := toBaseUnits(a.Amount, a.fromDecimals())
	if err != nil {
		return QuoteParams{}, err
	}
	return QuoteParams{
		In:          a.asset(a.From, a.fromDecimals()),
		Out:         a.asset(a.To, a.outDecimals()),
		InputUnits:  inputUnits,
		SlippageBps: a.Slippage,
	}, nil
}

func swapParamsSchema() map[string]any {
	amountDesc := "Amount to swap, decimal string in `from` units (e.g. \"5\", \"0.1\")."
	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"from": map[string]any{
				"type":        "string",
				"description": "Input asset: \"TON\" or a jetton master address (EQ.../UQ...). Defaults to TON.",
			},
			"to": map[string]any{
				"type":        "string",
				"description": "Output asset: \"TON\" or a jetton master address (EQ.../UQ...).",
			},
			"amount": map[string]any{"type": "string", "description": amountDesc},
			"from_decimals": map[string]any{
				"type":        "integer",
				"minimum":     0,
				"maximum":     30,
				"description": "Decimals of the input jetton. REQUIRED when `from` is not TON (TON=9, USD₮=6); get it from ton_token_search. Omitting it for a non-TON input is rejected.",
			},
			"to_decimals": map[string]any{
				"type":        "integer",
				"minimum":     0,
				"maximum":     30,
				"description": "Decimals of the output jetton. REQUIRED when `to` is not TON; get it from ton_token_search. Omitting it for a non-TON output is rejected.",
			},
			"max_slippage_bps": map[string]any{
				"type":        "integer",
				"minimum":     1,
				"maximum":     10000,
				"description": "Max acceptable slippage in basis points (100 = 1%). Defaults to 100.",
			},
		},
		"required": []string{"to", "amount"},
	}
}

func toBaseUnits(amount string, decimals int) (string, error) {
	amount = strings.TrimSpace(amount)
	if decimals < 0 || decimals > 30 {
		return "", fmt.Errorf("decimals must be between 0 and 30")
	}
	if amount == "" || strings.HasPrefix(amount, "-") || strings.HasPrefix(amount, "+") || strings.Count(amount, ".") > 1 {
		return "", fmt.Errorf("must be a positive decimal string")
	}
	parts := strings.SplitN(amount, ".", 2)
	if parts[0] == "" {
		parts[0] = "0"
	}
	for _, part := range parts {
		for _, c := range part {
			if c < '0' || c > '9' {
				return "", fmt.Errorf("must be a positive decimal string")
			}
		}
	}
	frac := ""
	if len(parts) == 2 {
		frac = parts[1]
	}
	if len(frac) > decimals {
		return "", fmt.Errorf("has more than %d decimal places", decimals)
	}
	for len(frac) < decimals {
		frac += "0"
	}
	full := strings.TrimLeft(parts[0]+frac, "0")
	if full == "" {
		return "", fmt.Errorf("must be greater than zero")
	}
	if _, ok := new(big.Int).SetString(full, 10); !ok {
		return "", fmt.Errorf("must be a positive decimal string")
	}
	return full, nil
}

func formatUnits(units string, decimals int) string {
	units = strings.TrimSpace(units)
	if units == "" {
		return "-"
	}
	n, ok := new(big.Int).SetString(units, 10)
	if !ok {
		return units
	}
	if decimals <= 0 {
		return n.String()
	}
	s := n.String()
	if len(s) <= decimals {
		s = strings.Repeat("0", decimals-len(s)+1) + s
	}
	whole := s[:len(s)-decimals]
	frac := strings.TrimRight(s[len(s)-decimals:], "0")
	if frac == "" {
		return whole
	}
	return whole + "." + frac
}

func shortAsset(a string) string {
	if strings.EqualFold(a, "TON") {
		return "TON"
	}
	if len(a) > 10 {
		return a[:6] + "…" + a[len(a)-4:]
	}
	return a
}

func assetLabel(a AssetRef) string {
	if a.Jetton == "" {
		return "TON"
	}
	return strings.ToUpper(shortAsset(a.Jetton))
}
