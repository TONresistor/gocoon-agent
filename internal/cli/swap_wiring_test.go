package cli

import (
	"encoding/base64"
	"encoding/hex"
	"strings"
	"testing"
	"time"

	"github.com/TONresistor/gocoon-agent/internal/tools"
	"github.com/TONresistor/gocoon-agent/pkg/omniston"
	"github.com/stretchr/testify/require"
	"github.com/xssnick/tonutils-go/address"
	"github.com/xssnick/tonutils-go/tvm/cell"
)

const testRawAddress = "0:0000000000000000000000000000000000000000000000000000000000000000"

var testFriendlyAddress = address.MustParseRawAddr(testRawAddress).String()

func testPayloadHex() string {
	root := cell.BeginCell().MustStoreUInt(1, 1).EndCell()
	return hex.EncodeToString(root.ToBOC())
}

func testNativeRouterQuote() *tools.RouterQuote {
	return &tools.RouterQuote{
		QuoteID:        "quote-1",
		OutputUnits:    "2000",
		MinOutputUnits: "1900",
		GasBudget:      "100",
		Params: tools.QuoteParams{
			In:         tools.AssetRef{Decimals: 9},
			Out:        tools.AssetRef{Jetton: testFriendlyAddress, Decimals: 6},
			InputUnits: "1000",
		},
	}
}

func TestOmniRouterQuoteCacheIsSingleUseAndExpires(t *testing.T) {
	router := &omniRouter{}
	now := time.Now()
	quote := &omniston.Quote{QuoteId: "quote-1"}
	routerQuote := testNativeRouterQuote()
	require.NoError(t, router.storeQuote(quote, routerQuote, now.Add(time.Minute)))
	require.ErrorContains(t, router.storeQuote(quote, routerQuote, now.Add(time.Minute)), "duplicate quote_id")

	got, err := router.takeQuote("quote-1", now)
	require.NoError(t, err)
	require.Same(t, quote, got.quote)
	_, err = router.takeQuote("quote-1", now)
	require.ErrorContains(t, err, "already consumed")

	require.NoError(t, router.storeQuote(&omniston.Quote{QuoteId: "expired"}, routerQuote, now.Add(-time.Second)))
	_, err = router.takeQuote("expired", now)
	require.ErrorContains(t, err, "expired")
}

func TestValidateOmnistonQuoteBindsAssetsAndAmounts(t *testing.T) {
	params := tools.QuoteParams{
		In:         tools.AssetRef{Decimals: 9},
		Out:        tools.AssetRef{Jetton: testFriendlyAddress, Decimals: 6},
		InputUnits: "1000",
	}
	quote := &omniston.Quote{
		QuoteId:     "quote-1",
		InputAsset:  omniston.NativeTON(),
		OutputAsset: omniston.Jetton(testFriendlyAddress),
		InputUnits:  "1000",
		OutputUnits: "2000",
		GasBudget:   "100",
		Swap:        &omniston.SwapSettlementData{MinOutputAmount: "1900"},
	}
	require.NoError(t, validateOmnistonQuote(quote, params))

	quote.InputUnits = "1001"
	require.ErrorContains(t, validateOmnistonQuote(quote, params), "input amount")
	quote.InputUnits = "1000"
	quote.OutputAsset = omniston.NativeTON()
	require.ErrorContains(t, validateOmnistonQuote(quote, params), "assets")
}

func TestValidateSwapMessagesEnforcesNativeQuoteLimit(t *testing.T) {
	quote := testNativeRouterQuote()
	valid := tools.RouterMessage{To: testFriendlyAddress, AmountNano: "1100", PayloadHex: testPayloadHex()}
	require.NoError(t, validateSwapMessages([]tools.RouterMessage{valid}, quote))

	tooLarge := valid
	tooLarge.AmountNano = "1101"
	require.ErrorContains(t, validateSwapMessages([]tools.RouterMessage{tooLarge}, quote), "exceeds quote limit")

	testnet := valid
	testnet.To = address.MustParseRawAddr(testRawAddress).Testnet(true).String()
	require.ErrorContains(t, validateSwapMessages([]tools.RouterMessage{testnet}, quote), "mainnet basechain")

	badPayload := valid
	badPayload.PayloadHex = "00"
	require.ErrorContains(t, validateSwapMessages([]tools.RouterMessage{badPayload}, quote), "payload")
}

func TestValidateSwapMessagesUsesGasLimitForJettonInput(t *testing.T) {
	quote := testNativeRouterQuote()
	quote.Params.In = tools.AssetRef{Jetton: testFriendlyAddress, Decimals: 6}
	valid := tools.RouterMessage{To: testFriendlyAddress, AmountNano: "100", PayloadHex: testPayloadHex()}
	require.NoError(t, validateSwapMessages([]tools.RouterMessage{valid}, quote))

	valid.AmountNano = "101"
	require.ErrorContains(t, validateSwapMessages([]tools.RouterMessage{valid}, quote), "exceeds quote limit")
}

func TestOutgoingTxHashConvertsWalletBase64ToOmnistonHex(t *testing.T) {
	raw := []byte(strings.Repeat("a", 32))
	walletHash := base64.StdEncoding.EncodeToString(raw)
	require.Equal(t, hex.EncodeToString(raw), outgoingTxHash(walletHash))
	require.Equal(t, "already-hex", outgoingTxHash("already-hex"))
}

func TestQuoteRequestUsesBoundedRoutesAndSlippagePips(t *testing.T) {
	router := &omniRouter{}
	req := router.quoteRequest(tools.QuoteParams{
		In:          tools.AssetRef{Decimals: 9},
		Out:         tools.AssetRef{Jetton: testFriendlyAddress, Decimals: 6},
		InputUnits:  "1000",
		SlippageBps: 100,
	})
	require.Len(t, req.SettlementParams, 1)
	require.Equal(t, uint32(10_000), req.SettlementParams[0].Swap.MaxPriceSlippagePips)
	require.Equal(t, uint32(4), req.SettlementParams[0].Swap.MaxRoutes)
}
