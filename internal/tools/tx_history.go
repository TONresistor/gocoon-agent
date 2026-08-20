package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"math/big"

	"github.com/sashabaranov/go-openai"

	"github.com/TONresistor/gocoon-agent/pkg/wallet"
)

type TxLister interface {
	ListRecentTransactions(ctx context.Context, limit uint32) ([]wallet.TxRecord, error)
}

type TONTxHistory struct{ tl TxLister }

func NewTONTxHistory(tl TxLister) *TONTxHistory { return &TONTxHistory{tl: tl} }

func (TONTxHistory) Name() string   { return "ton_tx_history" }
func (TONTxHistory) Tags() []string { return []string{"ton", "wallet", "data"} }

func (TONTxHistory) Spec() openai.Tool {
	return openai.Tool{
		Type: openai.ToolTypeFunction,
		Function: &openai.FunctionDefinition{
			Name: "ton_tx_history",
			Description: "Return the agent wallet's most recent TON transactions, newest first: direction (in/out), the counterparty address, the GRAM amount, an optional comment and the timestamp. " +
				"Use to confirm whether a payment was received or a transfer went through. Read-only.",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"limit": map[string]any{
						"type":        "integer",
						"description": "How many recent transactions to return (default 10, max 50).",
					},
				},
			},
		},
	}
}

func (t *TONTxHistory) Execute(ctx context.Context, args json.RawMessage) (string, error) {
	var p struct {
		Limit int `json:"limit"`
	}
	_ = json.Unmarshal(args, &p)
	limit := uint32(10)
	if p.Limit > 0 {
		limit = uint32(p.Limit)
	}

	recs, err := t.tl.ListRecentTransactions(ctx, limit)
	if err != nil {
		return "", fmt.Errorf("ton_tx_history: %w", err)
	}

	txs := make([]map[string]any, 0, len(recs))
	for _, r := range recs {
		nano, _ := new(big.Int).SetString(r.ValueNano, 10)
		valueTON := "0"
		if nano != nil {
			valueTON = formatNanoTON(nano)
		}
		txs = append(txs, map[string]any{
			"direction":    r.Direction,
			"counterparty": r.Counterparty,
			"value_ton":    valueTON,
			"comment":      r.Comment,
			"time":         r.Time,
			"lt":           r.LT,
			"hash":         r.Hash,
		})
	}

	out, _ := json.Marshal(map[string]any{
		"count":        len(txs),
		"transactions": txs,
	})
	return string(out), nil
}
