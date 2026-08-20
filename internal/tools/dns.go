package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/sashabaranov/go-openai"

	"github.com/TONresistor/gocoon-agent/pkg/wallet"
)

type DNSResolver interface {
	ResolveDNS(ctx context.Context, domain string) (*wallet.DNSResult, error)
	GetDomainInfo(ctx context.Context, domain string) (*wallet.DomainInfo, error)
}

type TONDNSResolve struct{ r DNSResolver }

func NewTONDNSResolve(r DNSResolver) *TONDNSResolve { return &TONDNSResolve{r: r} }

func (TONDNSResolve) Name() string   { return "ton_dns_resolve" }
func (TONDNSResolve) Tags() []string { return []string{"ton", "data"} }

func (TONDNSResolve) Spec() openai.Tool {
	return openai.Tool{
		Type: openai.ToolTypeFunction,
		Function: &openai.FunctionDefinition{
			Name: "ton_dns_resolve",
			Description: "Resolve a TON DNS domain (.ton) to the wallet address it points to. Input a domain like \"alice.ton\" (a bare \"alice\" is treated as \"alice.ton\"). " +
				"Returns the linked wallet in both non_bounceable (UQ...) and bounceable (EQ...) forms, or indicates the domain has no linked wallet. Use to turn a human-readable name into a real address before sending or swapping. Read-only.",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"domain": map[string]any{
						"type":        "string",
						"description": "TON DNS domain, e.g. \"foundation.ton\" or \"alice\".",
					},
				},
				"required": []string{"domain"},
			},
		},
	}
}

func (t *TONDNSResolve) Execute(ctx context.Context, args json.RawMessage) (string, error) {
	var p struct {
		Domain string `json:"domain"`
	}
	if err := json.Unmarshal(args, &p); err != nil {
		return "", fmt.Errorf("ton_dns_resolve: invalid arguments: %w", err)
	}
	if strings.TrimSpace(p.Domain) == "" {
		return "", fmt.Errorf("ton_dns_resolve: `domain` is required")
	}
	res, err := t.r.ResolveDNS(ctx, p.Domain)
	if err != nil {
		return "", fmt.Errorf("ton_dns_resolve: %w", err)
	}
	if res.WalletNonBounceable == "" {
		out, _ := json.Marshal(map[string]any{
			"domain":   res.Domain,
			"resolved": false,
			"note":     "domain resolves but has no linked wallet address",
		})
		return string(out), nil
	}
	out, _ := json.Marshal(map[string]any{
		"domain":                 res.Domain,
		"resolved":               true,
		"non_bounceable_address": res.WalletNonBounceable,
		"bounceable_address":     res.WalletBounceable,
	})
	return string(out), nil
}

type TONDNSInfo struct{ r DNSResolver }

func NewTONDNSInfo(r DNSResolver) *TONDNSInfo { return &TONDNSInfo{r: r} }

func (TONDNSInfo) Name() string   { return "ton_dns_info" }
func (TONDNSInfo) Tags() []string { return []string{"ton", "data"} }

func (TONDNSInfo) Spec() openai.Tool {
	return openai.Tool{
		Type: openai.ToolTypeFunction,
		Function: &openai.FunctionDefinition{
			Name: "ton_dns_info",
			Description: "Inspect a TON DNS domain (.ton) in full, on-chain. Input a domain like \"foundation.ton\" (a bare \"alice\" is treated as \"alice.ton\"). " +
				"Returns who OWNS the domain (it is an NFT), the wallet it resolves to (UQ + EQ), and the site it points to (a TON Site ADNL address or a TON Storage bag). " +
				"Use this when the user asks who owns a domain, where it points, or for a full picture; use ton_dns_resolve when you only need the linked wallet address. Read-only, keyless.",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"domain": map[string]any{
						"type":        "string",
						"description": "TON DNS domain, e.g. \"foundation.ton\" or \"alice\".",
					},
				},
				"required": []string{"domain"},
			},
		},
	}
}

func (t *TONDNSInfo) Execute(ctx context.Context, args json.RawMessage) (string, error) {
	var p struct {
		Domain string `json:"domain"`
	}
	if err := json.Unmarshal(args, &p); err != nil {
		return "", fmt.Errorf("ton_dns_info: invalid arguments: %w", err)
	}
	if strings.TrimSpace(p.Domain) == "" {
		return "", fmt.Errorf("ton_dns_info: `domain` is required")
	}
	info, err := t.r.GetDomainInfo(ctx, p.Domain)
	if err != nil {
		return "", fmt.Errorf("ton_dns_info: %w", err)
	}
	res := map[string]any{
		"domain": info.Domain,
		"owner":  firstNonEmpty(info.Owner, "unknown (domain may be unregistered)"),
	}
	if info.WalletNonBounceable != "" {
		res["resolves_to"] = map[string]any{
			"non_bounceable_address": info.WalletNonBounceable,
			"bounceable_address":     info.WalletBounceable,
		}
	} else {
		res["resolves_to"] = nil
	}
	if info.Site != "" {
		res["site"] = info.Site
	}
	if info.CollectionAddress != "" {
		res["collection"] = info.CollectionAddress
	}
	out, _ := json.Marshal(res)
	return string(out), nil
}
