package omniston

import (
	"encoding/json"
	"fmt"
)

type AssetId struct {
	Ton *TonAssetId `json:"ton,omitempty"`
}

type TonAssetId struct {
	Native *struct{} `json:"native,omitempty"`
	Jetton string    `json:"jetton,omitempty"`
}

func NativeTON() AssetId { return AssetId{Ton: &TonAssetId{Native: &struct{}{}}} }

func Jetton(master string) AssetId { return AssetId{Ton: &TonAssetId{Jetton: master}} }

type ChainAddress struct {
	Ton string `json:"ton,omitempty"`
}

func TonAddr(addr string) *ChainAddress { return &ChainAddress{Ton: addr} }

type QuoteRequest struct {
	InputAsset        AssetId            `json:"input_asset"`
	OutputAsset       AssetId            `json:"output_asset"`
	InputUnits        string             `json:"input_units,omitempty"`
	OutputUnits       string             `json:"output_units,omitempty"`
	IntegratorAddress *ChainAddress      `json:"integrator_address,omitempty"`
	IntegratorFeePips uint32             `json:"integrator_fee_pips,omitempty"`
	SettlementParams  []SettlementParams `json:"settlement_params,omitempty"`
}

type SettlementParams struct {
	Swap *SwapSettlementParams `json:"swap,omitempty"`
}

type SwapSettlementParams struct {
	MaxPriceSlippagePips uint32 `json:"max_price_slippage_pips,omitempty"`
	MaxRoutes            uint32 `json:"max_routes,omitempty"`
}

type QuoteEvent struct {
	Ack          *QuoteRequestAck `json:"ack,omitempty"`
	QuoteUpdated *Quote           `json:"quote_updated,omitempty"`
	NoQuote      *struct{}        `json:"no_quote,omitempty"`
	KeepAlive    *struct{}        `json:"keep_alive,omitempty"`
}

type QuoteRequestAck struct {
	RfqId string `json:"rfq_id"`
}

type Quote struct {
	RfqId            string              `json:"rfq_id"`
	QuoteId          string              `json:"quote_id"`
	ResolverId       string              `json:"resolver_id"`
	ResolverName     string              `json:"resolver_name"`
	InputAsset       AssetId             `json:"input_asset"`
	OutputAsset      AssetId             `json:"output_asset"`
	InputUnits       string              `json:"input_units"`
	OutputUnits      string              `json:"output_units"`
	ProtocolFeeUnits string              `json:"protocol_fee_units"`
	QuoteTimestamp   uint64              `json:"quote_timestamp"`
	GasBudget        string              `json:"gas_budget"`
	Swap             *SwapSettlementData `json:"swap"`
}

type SwapSettlementData struct {
	MinOutputAmount            string `json:"min_output_amount"`
	RecommendedMinOutputAmount string `json:"recommended_min_output_amount"`
	RecommendedSlippagePips    uint32 `json:"recommended_slippage_pips"`
}

type BuildSwapRequest struct {
	QuoteId                string        `json:"quote_id"`
	TransferSrcAddress     ChainAddress  `json:"transfer_src_address"`
	TraderDstAddress       *ChainAddress `json:"trader_dst_address,omitempty"`
	GasExcessAddress       *ChainAddress `json:"gas_excess_address,omitempty"`
	RefundSrcAddress       *ChainAddress `json:"refund_src_address,omitempty"`
	UseRecommendedSlippage bool          `json:"use_recommended_slippage,omitempty"`
}

type TonTransaction struct {
	Messages []TonMessage `json:"messages"`
}

type TonMessage struct {
	TargetAddress         string `json:"target_address"`
	SendAmount            string `json:"send_amount"`
	Payload               string `json:"payload"`
	JettonWalletStateInit string `json:"jetton_wallet_state_init,omitempty"`
}

type TrackSwapRequest struct {
	QuoteId         string       `json:"quote_id"`
	TraderAddress   ChainAddress `json:"trader_address"`
	OutgoingTxQuery string       `json:"outgoing_tx_query"`
}

type TradeStatus uint8

const (
	TradeInProgress TradeStatus = iota
	TradeFullyFilled
	TradePartiallyFilled
	TradeCancelled
	TradeFailed
)

func (s *TradeStatus) UnmarshalJSON(data []byte) error {
	var n uint8
	if err := json.Unmarshal(data, &n); err == nil && n <= uint8(TradeFailed) {
		*s = TradeStatus(n)
		return nil
	}
	var name string
	if err := json.Unmarshal(data, &name); err != nil {
		return fmt.Errorf("invalid trade status %s", string(data))
	}
	switch name {
	case "TRADE_STATUS_IN_PROGRESS":
		*s = TradeInProgress
	case "TRADE_STATUS_FULLY_FILLED":
		*s = TradeFullyFilled
	case "TRADE_STATUS_PARTIALLY_FILLED":
		*s = TradePartiallyFilled
	case "TRADE_STATUS_CANCELLED":
		*s = TradeCancelled
	case "TRADE_STATUS_FAILED":
		*s = TradeFailed
	default:
		return fmt.Errorf("unknown trade status %q", name)
	}
	return nil
}

func (s TradeStatus) String() string {
	switch s {
	case TradeInProgress:
		return "in_progress"
	case TradeFullyFilled:
		return "fully_filled"
	case TradePartiallyFilled:
		return "partially_filled"
	case TradeCancelled:
		return "cancelled"
	case TradeFailed:
		return "failed"
	default:
		return "unknown"
	}
}

func (s TradeStatus) Terminal() bool { return s != TradeInProgress }

type SwapProgress struct {
	Status         TradeStatus `json:"status"`
	OutgoingTxHash string      `json:"outgoing_tx_hash"`
}

type SwapProgressEvent struct {
	AwaitingTransfer *struct{}     `json:"awaiting_transfer,omitempty"`
	Progress         *SwapProgress `json:"progress,omitempty"`
	KeepAlive        *struct{}     `json:"keep_alive,omitempty"`
}
