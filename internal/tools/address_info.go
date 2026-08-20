package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"math/big"
	"strings"

	"github.com/sashabaranov/go-openai"

	"github.com/TONresistor/gocoon-agent/pkg/wallet"
)

type AddressInspector interface {
	AddressInfo(ctx context.Context, addr string) (*wallet.AddressInfo, error)
}

type TONAddressInfo struct{ ai AddressInspector }

func NewTONAddressInfo(ai AddressInspector) *TONAddressInfo { return &TONAddressInfo{ai: ai} }

func (TONAddressInfo) Name() string   { return "ton_address_info" }
func (TONAddressInfo) Tags() []string { return []string{"ton", "data"} }

func (TONAddressInfo) Spec() openai.Tool {
	return openai.Tool{
		Type: openai.ToolTypeFunction,
		Function: &openai.FunctionDefinition{
			Name: "ton_address_info",
			Description: "Inspect ANY TON address before interacting with it: its GRAM balance, account status (active / uninit / frozen / nonexist) and whether it holds contract code (is_contract). " +
				"Use to sanity-check a destination before sending: an `uninit` or `nonexist` account has never been deployed (a transfer still lands but the address is empty), `is_contract` true means it is a smart contract (wallet, jetton wallet, etc.). Read-only.",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"address": map[string]any{
						"type":        "string",
						"description": "Any TON address (EQ... or UQ... format).",
					},
				},
				"required": []string{"address"},
			},
		},
	}
}

func (t *TONAddressInfo) Execute(ctx context.Context, args json.RawMessage) (string, error) {
	var p struct {
		Address string `json:"address"`
	}
	if err := json.Unmarshal(args, &p); err != nil {
		return "", fmt.Errorf("ton_address_info: invalid arguments: %w", err)
	}
	if strings.TrimSpace(p.Address) == "" {
		return "", fmt.Errorf("ton_address_info: `address` is required")
	}
	info, err := t.ai.AddressInfo(ctx, p.Address)
	if err != nil {
		return "", fmt.Errorf("ton_address_info: %w", err)
	}
	balanceTON := "0"
	if nano, ok := new(big.Int).SetString(info.BalanceNano, 10); ok {
		balanceTON = formatNanoTON(nano)
	}
	out, _ := json.Marshal(map[string]any{
		"non_bounceable_address": info.NonBounceable,
		"bounceable_address":     info.Bounceable,
		"balance_ton":            balanceTON,
		"balance_nano":           info.BalanceNano,
		"status":                 info.Status,
		"is_active":              info.IsActive,
		"is_contract":            info.HasCode,
	})
	return string(out), nil
}
