package omniston

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestRequestsUseOmnistonV1Beta8FieldNames(t *testing.T) {
	req := QuoteRequest{
		InputAsset:  NativeTON(),
		OutputAsset: Jetton("jetton"),
		InputUnits:  "1000",
		SettlementParams: []SettlementParams{{Swap: &SwapSettlementParams{
			MaxPriceSlippagePips: 10_000,
			MaxRoutes:            4,
		}}},
	}
	raw, err := json.Marshal(req)
	require.NoError(t, err)
	require.JSONEq(t, `{
		"input_asset":{"ton":{"native":{}}},
		"output_asset":{"ton":{"jetton":"jetton"}},
		"input_units":"1000",
		"settlement_params":[{"swap":{"max_price_slippage_pips":10000,"max_routes":4}}]
	}`, string(raw))
}

func TestBuildAndTrackRequestsBindQuoteAndTrader(t *testing.T) {
	build := BuildSwapRequest{
		QuoteId:            "quote-1",
		TransferSrcAddress: *TonAddr("wallet"),
		TraderDstAddress:   TonAddr("wallet"),
		GasExcessAddress:   TonAddr("wallet"),
		RefundSrcAddress:   TonAddr("wallet"),
	}
	raw, err := json.Marshal(build)
	require.NoError(t, err)
	require.Contains(t, string(raw), `"quote_id":"quote-1"`)
	require.Contains(t, string(raw), `"refund_src_address":{"ton":"wallet"}`)
	require.NotContains(t, string(raw), "quoteId")

	track := TrackSwapRequest{
		QuoteId:         "quote-1",
		TraderAddress:   *TonAddr("wallet"),
		OutgoingTxQuery: "abc123",
	}
	raw, err = json.Marshal(track)
	require.NoError(t, err)
	require.JSONEq(t, `{
		"quote_id":"quote-1",
		"trader_address":{"ton":"wallet"},
		"outgoing_tx_query":"abc123"
	}`, string(raw))
}

func TestTradeStatusAcceptsNumericAndNamedValues(t *testing.T) {
	for input, want := range map[string]TradeStatus{
		`0`:                           TradeInProgress,
		`1`:                           TradeFullyFilled,
		`2`:                           TradePartiallyFilled,
		`3`:                           TradeCancelled,
		`4`:                           TradeFailed,
		`"TRADE_STATUS_FULLY_FILLED"`: TradeFullyFilled,
		`"TRADE_STATUS_FAILED"`:       TradeFailed,
	} {
		var status TradeStatus
		require.NoError(t, json.Unmarshal([]byte(input), &status), input)
		require.Equal(t, want, status, input)
	}
}
