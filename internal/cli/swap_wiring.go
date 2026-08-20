package cli

import (
	"context"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"math/big"
	"strings"
	"sync"
	"time"

	"github.com/TONresistor/gocoon-agent/internal/tools"
	"github.com/TONresistor/gocoon-agent/pkg/omniston"
	"github.com/TONresistor/gocoon-agent/pkg/wallet"
	"github.com/xssnick/tonutils-go/address"
	"github.com/xssnick/tonutils-go/tlb"
	"github.com/xssnick/tonutils-go/tvm/cell"
)

const (
	omnistonQuoteTTL    = 2 * time.Minute
	omnistonMaxQuotes   = 128
	omnistonMaxMessages = 4
)

func registerSwapTools(registry *tools.Registry, wcli *wallet.Client, wsURL, integrator string, feePips uint32) {
	router := &omniRouter{
		client:     omniston.New(wsURL),
		trader:     wcli.AddressString(),
		integrator: integrator,
		feePips:    feePips,
	}
	registry.Register(tools.NewTONSwapQuote(router))
	registry.Register(tools.NewTONSwap(router, &swapWalletAdapter{cli: wcli}))
}

type omniRouter struct {
	client     *omniston.Client
	trader     string
	integrator string
	feePips    uint32
	mu         sync.Mutex
	quotes     map[string]cachedOmnistonQuote
}

type cachedOmnistonQuote struct {
	quote     *omniston.Quote
	router    *tools.RouterQuote
	expiresAt time.Time
}

func (o *omniRouter) Quote(ctx context.Context, p tools.QuoteParams) (*tools.RouterQuote, error) {
	cn, err := o.client.Dial(ctx)
	if err != nil {
		return nil, err
	}
	defer cn.Close()
	q, err := cn.Quote(ctx, o.quoteRequest(p))
	if err != nil {
		return nil, err
	}
	if err := validateOmnistonQuote(q, p); err != nil {
		return nil, err
	}
	expiresAt := time.Now().Add(omnistonQuoteTTL)
	routerQuote := toRouterQuote(q, p, expiresAt)
	if err := o.storeQuote(q, routerQuote, expiresAt); err != nil {
		return nil, err
	}
	return routerQuote, nil
}

func (o *omniRouter) PrepareSwap(ctx context.Context, quoteID string) (*tools.PreparedSwap, error) {
	cached, err := o.takeQuote(quoteID, time.Now())
	if err != nil {
		return nil, err
	}
	cn, err := o.client.Dial(ctx)
	if err != nil {
		return nil, err
	}
	defer cn.Close()

	tx, err := cn.BuildSwap(ctx, &omniston.BuildSwapRequest{
		QuoteId:            cached.quote.QuoteId,
		TransferSrcAddress: *omniston.TonAddr(o.trader),
		TraderDstAddress:   omniston.TonAddr(o.trader),
		GasExcessAddress:   omniston.TonAddr(o.trader),
		RefundSrcAddress:   omniston.TonAddr(o.trader),
	})
	if err != nil {
		return nil, err
	}
	msgs := make([]tools.RouterMessage, 0, len(tx.Messages))
	for _, m := range tx.Messages {
		msgs = append(msgs, tools.RouterMessage{
			To:           m.TargetAddress,
			AmountNano:   m.SendAmount,
			PayloadHex:   m.Payload,
			StateInitHex: m.JettonWalletStateInit,
		})
	}
	if err := validateSwapMessages(msgs, cached.router); err != nil {
		return nil, fmt.Errorf("omniston: unsafe build response: %w", err)
	}
	return &tools.PreparedSwap{Quote: cached.router, Messages: msgs}, nil
}

func (o *omniRouter) TrackSwap(ctx context.Context, quoteID, outgoingTxHash string) (*tools.RouterTrade, error) {
	cn, err := o.client.Dial(ctx)
	if err != nil {
		return nil, err
	}
	defer cn.Close()
	progress, err := cn.TrackSwap(ctx, &omniston.TrackSwapRequest{
		QuoteId:         quoteID,
		TraderAddress:   *omniston.TonAddr(o.trader),
		OutgoingTxQuery: outgoingTxHash,
	})
	if err != nil {
		return nil, err
	}
	status, err := routerTradeStatus(progress.Status)
	if err != nil {
		return nil, err
	}
	return &tools.RouterTrade{Status: status, OutgoingTxHash: progress.OutgoingTxHash}, nil
}

func (o *omniRouter) quoteRequest(p tools.QuoteParams) *omniston.QuoteRequest {
	req := &omniston.QuoteRequest{
		InputAsset:  assetID(p.In),
		OutputAsset: assetID(p.Out),
		InputUnits:  p.InputUnits,
		SettlementParams: []omniston.SettlementParams{{
			Swap: &omniston.SwapSettlementParams{
				MaxPriceSlippagePips: p.SlippageBps * 100,
				MaxRoutes:            omnistonMaxMessages,
			},
		}},
	}
	if o.integrator != "" {
		req.IntegratorAddress = omniston.TonAddr(o.integrator)
		req.IntegratorFeePips = o.feePips
	}
	return req
}

func assetID(a tools.AssetRef) omniston.AssetId {
	if a.Jetton == "" {
		return omniston.NativeTON()
	}
	return omniston.Jetton(a.Jetton)
}

func toRouterQuote(q *omniston.Quote, p tools.QuoteParams, expiresAt time.Time) *tools.RouterQuote {
	min := ""
	if q.Swap != nil {
		min = q.Swap.MinOutputAmount
	}
	return &tools.RouterQuote{
		QuoteID:        q.QuoteId,
		ResolverName:   q.ResolverName,
		OutputUnits:    q.OutputUnits,
		MinOutputUnits: min,
		GasBudget:      q.GasBudget,
		Params:         p,
		ExpiresAt:      expiresAt,
	}
}

func (o *omniRouter) storeQuote(q *omniston.Quote, router *tools.RouterQuote, expiresAt time.Time) error {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.quotes == nil {
		o.quotes = make(map[string]cachedOmnistonQuote)
	}
	for id, cached := range o.quotes {
		if !cached.expiresAt.After(time.Now()) {
			delete(o.quotes, id)
		}
	}
	if _, exists := o.quotes[q.QuoteId]; exists {
		return fmt.Errorf("omniston: duplicate quote_id")
	}
	if len(o.quotes) >= omnistonMaxQuotes {
		var oldestID string
		var oldest time.Time
		for id, cached := range o.quotes {
			if oldestID == "" || cached.expiresAt.Before(oldest) {
				oldestID = id
				oldest = cached.expiresAt
			}
		}
		delete(o.quotes, oldestID)
	}
	o.quotes[q.QuoteId] = cachedOmnistonQuote{quote: q, router: router, expiresAt: expiresAt}
	return nil
}

func (o *omniRouter) takeQuote(quoteID string, now time.Time) (cachedOmnistonQuote, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	id := strings.TrimSpace(quoteID)
	cached, ok := o.quotes[id]
	if ok {
		delete(o.quotes, id)
	}
	if !ok || !cached.expiresAt.After(now) {
		return cachedOmnistonQuote{}, fmt.Errorf("omniston: quote is unknown, expired or already consumed; request a new quote")
	}
	return cached, nil
}

func validateOmnistonQuote(q *omniston.Quote, p tools.QuoteParams) error {
	if q == nil || strings.TrimSpace(q.QuoteId) == "" {
		return fmt.Errorf("omniston: quote response has no quote_id")
	}
	if !sameAsset(q.InputAsset, assetID(p.In)) || !sameAsset(q.OutputAsset, assetID(p.Out)) {
		return fmt.Errorf("omniston: quote assets do not match the request")
	}
	if q.InputUnits != p.InputUnits {
		return fmt.Errorf("omniston: quote input amount does not match the request")
	}
	output, err := positiveInteger("output_units", q.OutputUnits)
	if err != nil {
		return fmt.Errorf("omniston: %w", err)
	}
	if _, err := positiveInteger("gas_budget", q.GasBudget); err != nil {
		return fmt.Errorf("omniston: %w", err)
	}
	if q.Swap == nil {
		return fmt.Errorf("omniston: quote has no swap settlement data")
	}
	minimum, err := positiveInteger("min_output_amount", q.Swap.MinOutputAmount)
	if err != nil {
		return fmt.Errorf("omniston: %w", err)
	}
	if minimum.Cmp(output) > 0 {
		return fmt.Errorf("omniston: minimum output exceeds expected output")
	}
	return nil
}

func validateSwapMessages(msgs []tools.RouterMessage, q *tools.RouterQuote) error {
	if len(msgs) == 0 || len(msgs) > omnistonMaxMessages {
		return fmt.Errorf("expected between 1 and %d messages, got %d", omnistonMaxMessages, len(msgs))
	}
	if q == nil {
		return fmt.Errorf("quote is missing")
	}
	limit, err := positiveInteger("gas budget", q.GasBudget)
	if err != nil {
		return err
	}
	if q.Params.In.Jetton == "" {
		input, err := positiveInteger("input units", q.Params.InputUnits)
		if err != nil {
			return err
		}
		limit.Add(limit, input)
	}
	total := new(big.Int)
	for i, msg := range msgs {
		if err := validMainnetBasechainAddress(msg.To); err != nil {
			return fmt.Errorf("message %d destination: %w", i, err)
		}
		amount, err := positiveInteger(fmt.Sprintf("message %d amount", i), msg.AmountNano)
		if err != nil {
			return err
		}
		total.Add(total, amount)
		if strings.TrimSpace(msg.PayloadHex) == "" {
			return fmt.Errorf("message %d payload is missing", i)
		}
		if err := validBOCHex(msg.PayloadHex); err != nil {
			return fmt.Errorf("message %d payload: %w", i, err)
		}
		if strings.TrimSpace(msg.StateInitHex) != "" {
			if err := validStateInitHex(msg.StateInitHex); err != nil {
				return fmt.Errorf("message %d state init: %w", i, err)
			}
		}
	}
	if total.Cmp(limit) > 0 {
		return fmt.Errorf("total attached amount %s exceeds quote limit %s", total.String(), limit.String())
	}
	return nil
}

func sameAsset(a, b omniston.AssetId) bool {
	if a.Ton == nil || b.Ton == nil {
		return false
	}
	if a.Ton.Native != nil || b.Ton.Native != nil {
		return a.Ton.Native != nil && b.Ton.Native != nil && a.Ton.Jetton == "" && b.Ton.Jetton == ""
	}
	aa, errA := address.ParseAddr(a.Ton.Jetton)
	bb, errB := address.ParseAddr(b.Ton.Jetton)
	return errA == nil && errB == nil && aa.StringRaw() == bb.StringRaw()
}

func positiveInteger(name, value string) (*big.Int, error) {
	n, ok := new(big.Int).SetString(strings.TrimSpace(value), 10)
	if !ok || n.Sign() <= 0 {
		return nil, fmt.Errorf("%s must be a positive integer", name)
	}
	return n, nil
}

func routerTradeStatus(status omniston.TradeStatus) (tools.TradeStatus, error) {
	switch status {
	case omniston.TradeFullyFilled:
		return tools.TradeFullyFilled, nil
	case omniston.TradePartiallyFilled:
		return tools.TradePartiallyFilled, nil
	case omniston.TradeCancelled:
		return tools.TradeCancelled, nil
	case omniston.TradeFailed:
		return tools.TradeFailed, nil
	default:
		return "", fmt.Errorf("omniston: non-terminal trade status %s", status.String())
	}
}

type swapWalletAdapter struct{ cli *wallet.Client }

func (s *swapWalletAdapter) SendSwap(ctx context.Context, msgs []tools.RouterMessage) (string, error) {
	if len(msgs) == 0 {
		return "", fmt.Errorf("swap: no messages to send")
	}
	out := make([]wallet.OutMessage, 0, len(msgs))
	for _, m := range msgs {
		out = append(out, wallet.OutMessage{
			To:           m.To,
			AmountNano:   m.AmountNano,
			PayloadHex:   m.PayloadHex,
			StateInitHex: m.StateInitHex,
		})
	}
	hash, err := s.cli.SendRaw(ctx, out)
	if err != nil {
		return "", err
	}
	return outgoingTxHash(hash), nil
}

func outgoingTxHash(hash string) string {
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(hash))
	if err != nil || len(raw) != 32 {
		return hash
	}
	return hex.EncodeToString(raw)
}

func validMainnetBasechainAddress(value string) error {
	a, err := address.ParseAddr(strings.TrimSpace(value))
	if err != nil {
		return err
	}
	if a.IsTestnetOnly() || a.Workchain() != 0 {
		return fmt.Errorf("address must be a mainnet basechain address")
	}
	return nil
}

func validBOCHex(value string) error {
	raw, err := hex.DecodeString(strings.TrimSpace(value))
	if err != nil {
		return err
	}
	if _, err := cell.FromBOC(raw); err != nil {
		return err
	}
	return nil
}

func validStateInitHex(value string) error {
	raw, err := hex.DecodeString(strings.TrimSpace(value))
	if err != nil {
		return err
	}
	root, err := cell.FromBOC(raw)
	if err != nil {
		return err
	}
	stateInit := &tlb.StateInit{}
	return tlb.LoadFromCell(stateInit, root.BeginParse())
}
