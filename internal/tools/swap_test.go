package tools

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/xssnick/tonutils-go/address"
)

type fakeSwapRouter struct {
	quote        *RouterQuote
	prepared     *PreparedSwap
	trade        *RouterTrade
	trackErr     error
	preparedID   string
	trackedID    string
	trackedHash  string
	prepareCalls int
}

func (f *fakeSwapRouter) Quote(context.Context, QuoteParams) (*RouterQuote, error) {
	return f.quote, nil
}

func (f *fakeSwapRouter) PrepareSwap(_ context.Context, quoteID string) (*PreparedSwap, error) {
	f.prepareCalls++
	f.preparedID = quoteID
	return f.prepared, nil
}

func (f *fakeSwapRouter) TrackSwap(_ context.Context, quoteID, hash string) (*RouterTrade, error) {
	f.trackedID = quoteID
	f.trackedHash = hash
	return f.trade, f.trackErr
}

type fakeSwapWallet struct {
	hash string
	msgs []RouterMessage
}

func (f *fakeSwapWallet) SendSwap(_ context.Context, msgs []RouterMessage) (string, error) {
	f.msgs = msgs
	return f.hash, nil
}

func testRouterQuote() *RouterQuote {
	jetton := address.MustParseRawAddr("0:0000000000000000000000000000000000000000000000000000000000000000").String()
	return &RouterQuote{
		QuoteID:        "quote-1",
		ResolverName:   "resolver",
		OutputUnits:    "2000000",
		MinOutputUnits: "1900000",
		GasBudget:      "30000000",
		Params: QuoteParams{
			In:         AssetRef{Decimals: 9},
			Out:        AssetRef{Jetton: jetton, Decimals: 6},
			InputUnits: "1000000000",
		},
		ExpiresAt: time.Now().Add(time.Minute),
	}
}

func TestTONSwapQuoteReturnsExecutableQuote(t *testing.T) {
	q := testRouterQuote()
	router := &fakeSwapRouter{quote: q}
	tool := NewTONSwapQuote(router)
	jetton := address.MustParseRawAddr("0:0000000000000000000000000000000000000000000000000000000000000000").String()

	out, err := tool.Execute(context.Background(), json.RawMessage(`{"to":"`+jetton+`","amount":"1","to_decimals":6}`))
	require.NoError(t, err)
	var result map[string]any
	require.NoError(t, json.Unmarshal([]byte(out), &result))
	require.Equal(t, "quote-1", result["quote_id"])
	require.NotContains(t, result, "confirmation_action")
}

func TestTONSwapAllowsAutonomousExecution(t *testing.T) {
	q := testRouterQuote()
	router := &fakeSwapRouter{
		prepared: &PreparedSwap{Quote: q, Messages: []RouterMessage{{To: "destination", AmountNano: "1", PayloadHex: "b5ee9c72"}}},
		trade:    &RouterTrade{Status: TradeFullyFilled, OutgoingTxHash: "outgoing"},
	}
	tool := NewTONSwap(router, &fakeSwapWallet{hash: "wallet-hash"})

	out, err := tool.Execute(context.Background(), json.RawMessage(`{"quote_id":"quote-1"}`))
	require.NoError(t, err)
	require.Contains(t, out, `"submitted":true`)
	require.Equal(t, 1, router.prepareCalls)
}

func TestTONSwapAcceptsOnlyQuoteID(t *testing.T) {
	router := &fakeSwapRouter{}
	tool := NewTONSwap(router, &fakeSwapWallet{})

	_, err := tool.Execute(context.Background(), json.RawMessage(`{"quote_id":"quote-1","amount":"999"}`))
	require.ErrorContains(t, err, "only quote_id is accepted")
	require.Zero(t, router.prepareCalls)
}

func TestTONSwapTracksSettlementBeforeReportingSwapped(t *testing.T) {
	q := testRouterQuote()
	msg := RouterMessage{To: "destination", AmountNano: "1", PayloadHex: "b5ee9c72"}
	router := &fakeSwapRouter{
		prepared: &PreparedSwap{Quote: q, Messages: []RouterMessage{msg}},
		trade:    &RouterTrade{Status: TradeFullyFilled, OutgoingTxHash: "outgoing"},
	}
	wallet := &fakeSwapWallet{hash: "wallet-hash"}
	tool := NewTONSwap(router, wallet)

	out, err := tool.Execute(context.Background(), json.RawMessage(`{"quote_id":"quote-1"}`))
	require.NoError(t, err)
	var result map[string]any
	require.NoError(t, json.Unmarshal([]byte(out), &result))
	require.Equal(t, true, result["submitted"])
	require.Equal(t, true, result["settled"])
	require.Equal(t, true, result["swapped"])
	require.Equal(t, "fully_filled", result["status"])
	require.Equal(t, "quote-1", router.preparedID)
	require.Equal(t, "quote-1", router.trackedID)
	require.Equal(t, "wallet-hash", router.trackedHash)
	require.Equal(t, []RouterMessage{msg}, wallet.msgs)
}

func TestTONSwapDoesNotReportSuccessWhenTrackingFails(t *testing.T) {
	q := testRouterQuote()
	router := &fakeSwapRouter{
		prepared: &PreparedSwap{Quote: q, Messages: []RouterMessage{{To: "destination", AmountNano: "1", PayloadHex: "b5ee9c72"}}},
		trackErr: errors.New("timeout"),
	}
	tool := NewTONSwap(router, &fakeSwapWallet{hash: "wallet-hash"})

	out, err := tool.Execute(context.Background(), json.RawMessage(`{"quote_id":"quote-1"}`))
	require.NoError(t, err)
	var result map[string]any
	require.NoError(t, json.Unmarshal([]byte(out), &result))
	require.Equal(t, true, result["submitted"])
	require.Equal(t, false, result["settled"])
	require.Equal(t, false, result["swapped"])
	require.Equal(t, "tracking_unavailable", result["status"])
}

func TestToBaseUnits(t *testing.T) {
	cases := []struct {
		amount   string
		decimals int
		want     string
	}{
		{"5", 9, "5000000000"},
		{"0.1", 9, "100000000"},
		{"1.5", 6, "1500000"},
		{"0.000000001", 9, "1"},
		{"10", 0, "10"},
	}
	for _, c := range cases {
		got, err := toBaseUnits(c.amount, c.decimals)
		require.NoError(t, err)
		require.Equal(t, c.want, got)
	}
}

func TestToBaseUnitsRejectsUnsafeValues(t *testing.T) {
	for _, value := range []string{"0", "-3", "abc", "2.1234567891", "1e9", "1.2.3"} {
		_, err := toBaseUnits(value, 9)
		require.Error(t, err, value)
	}
}

func TestFormatUnits(t *testing.T) {
	cases := []struct {
		units    string
		decimals int
		want     string
	}{
		{"5000000000", 9, "5"},
		{"100000000", 9, "0.1"},
		{"1500000", 6, "1.5"},
		{"1", 9, "0.000000001"},
		{"", 9, "-"},
		{"123", 0, "123"},
	}
	for _, c := range cases {
		require.Equal(t, c.want, formatUnits(c.units, c.decimals))
	}
}

func TestUnitsRoundTrip(t *testing.T) {
	for _, value := range []string{"5", "0.1", "1.5", "0.000000001", "1234.56789"} {
		units, err := toBaseUnits(value, 9)
		require.NoError(t, err)
		require.Equal(t, value, formatUnits(units, 9))
	}
}
