package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/sashabaranov/go-openai"

	"github.com/TONresistor/gocoon-agent/pkg/wallet"
)

type NFTProvider interface {
	GetNFTInfo(ctx context.Context, addr string) (*wallet.NFTItemInfo, error)
	GetNFTCollectionInfo(ctx context.Context, addr string) (*wallet.NFTCollectionInfo, error)
	SendNFT(ctx context.Context, nftAddr, toOwner string) (string, error)
}

type NFTInfo struct{ p NFTProvider }

func NewNFTInfo(p NFTProvider) *NFTInfo { return &NFTInfo{p: p} }

func (NFTInfo) Name() string   { return "nft_info" }
func (NFTInfo) Tags() []string { return []string{"ton", "nft", "data"} }

func (NFTInfo) Spec() openai.Tool {
	return openai.Tool{
		Type: openai.ToolTypeFunction,
		Function: &openai.FunctionDefinition{
			Name: "nft_info",
			Description: "Look up a single NFT by its item address (EQ.../UQ...). Returns the current owner, the collection it belongs to, its index, and its name/description/image. Read-only, on-chain. " +
				"Note: this needs the NFT's own address; there is no way to list all NFTs a wallet owns from on-chain data.",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"address": map[string]any{"type": "string", "description": "The NFT item address (EQ.../UQ...)."},
				},
				"required": []string{"address"},
			},
		},
	}
}

func (t *NFTInfo) Execute(ctx context.Context, args json.RawMessage) (string, error) {
	var p struct {
		Address string `json:"address"`
	}
	if err := json.Unmarshal(args, &p); err != nil {
		return "", fmt.Errorf("nft_info: invalid arguments: %w", err)
	}
	if strings.TrimSpace(p.Address) == "" {
		return "", fmt.Errorf("nft_info: `address` is required")
	}
	info, err := t.p.GetNFTInfo(ctx, p.Address)
	if err != nil {
		return "", fmt.Errorf("nft_info: %w", err)
	}
	res := map[string]any{
		"address":     info.Address,
		"initialized": info.Initialized,
		"owner":       firstNonEmpty(info.Owner, "none"),
		"name":        info.Name,
	}
	if info.Collection != "" {
		res["collection"] = info.Collection
		res["index"] = info.Index
	}
	if info.Description != "" {
		res["description"] = info.Description
	}
	if info.Image != "" {
		res["image"] = info.Image
	}
	if info.MetadataURI != "" {
		res["metadata_uri"] = info.MetadataURI
	}
	out, _ := json.Marshal(res)
	return string(out), nil
}

type NFTCollectionInfo struct{ p NFTProvider }

func NewNFTCollectionInfo(p NFTProvider) *NFTCollectionInfo { return &NFTCollectionInfo{p: p} }

func (NFTCollectionInfo) Name() string   { return "nft_collection_info" }
func (NFTCollectionInfo) Tags() []string { return []string{"ton", "nft", "data"} }

func (NFTCollectionInfo) Spec() openai.Tool {
	return openai.Tool{
		Type: openai.ToolTypeFunction,
		Function: &openai.FunctionDefinition{
			Name:        "nft_collection_info",
			Description: "Look up an NFT collection by its address (EQ.../UQ...). Returns the collection owner, how many items have been minted, and its name/description/image. Read-only, on-chain.",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"address": map[string]any{"type": "string", "description": "The collection contract address (EQ.../UQ...)."},
				},
				"required": []string{"address"},
			},
		},
	}
}

func (t *NFTCollectionInfo) Execute(ctx context.Context, args json.RawMessage) (string, error) {
	var p struct {
		Address string `json:"address"`
	}
	if err := json.Unmarshal(args, &p); err != nil {
		return "", fmt.Errorf("nft_collection_info: invalid arguments: %w", err)
	}
	if strings.TrimSpace(p.Address) == "" {
		return "", fmt.Errorf("nft_collection_info: `address` is required")
	}
	info, err := t.p.GetNFTCollectionInfo(ctx, p.Address)
	if err != nil {
		return "", fmt.Errorf("nft_collection_info: %w", err)
	}
	res := map[string]any{
		"address":    info.Address,
		"owner":      firstNonEmpty(info.Owner, "none"),
		"item_count": info.ItemCount,
		"name":       info.Name,
	}
	if info.Description != "" {
		res["description"] = info.Description
	}
	if info.Image != "" {
		res["image"] = info.Image
	}
	if info.MetadataURI != "" {
		res["metadata_uri"] = info.MetadataURI
	}
	out, _ := json.Marshal(res)
	return string(out), nil
}

type NFTSend struct{ p NFTProvider }

func NewNFTSend(p NFTProvider) *NFTSend { return &NFTSend{p: p} }

func (NFTSend) Name() string   { return "nft_send" }
func (NFTSend) Tags() []string { return []string{"ton", "nft", "wallet", "write"} }

func (NFTSend) Spec() openai.Tool {
	return openai.Tool{
		Type: openai.ToolTypeFunction,
		Function: &openai.FunctionDefinition{
			Name:        "nft_send",
			Description: "Transfer an NFT the agent's wallet OWNS to a new owner. This is IRREVERSIBLE: verify the exact NFT and destination before calling. Pass the NFT item address and the recipient address. Costs ~0.05 GRAM of gas (excess returns).",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"nft_address": map[string]any{"type": "string", "description": "The NFT item address to send (EQ.../UQ...). The wallet must own it."},
					"to":          map[string]any{"type": "string", "description": "The recipient wallet address (EQ.../UQ...)."},
				},
				"required": []string{"nft_address", "to"},
			},
		},
	}
}

func (t *NFTSend) Execute(ctx context.Context, args json.RawMessage) (string, error) {
	var p struct {
		NFTAddress string `json:"nft_address"`
		To         string `json:"to"`
	}
	if err := json.Unmarshal(args, &p); err != nil {
		return "", fmt.Errorf("nft_send: invalid arguments: %w", err)
	}
	if strings.TrimSpace(p.NFTAddress) == "" {
		return "", fmt.Errorf("nft_send: `nft_address` is required")
	}
	if strings.TrimSpace(p.To) == "" {
		return "", fmt.Errorf("nft_send: `to` is required")
	}
	hash, err := t.p.SendNFT(ctx, p.NFTAddress, p.To)
	if err != nil {
		return "", fmt.Errorf("nft_send: %w", err)
	}
	hexHash, url := txExplorer(hash)
	out, _ := json.Marshal(map[string]any{
		"submitted":    true,
		"nft_address":  strings.TrimSpace(p.NFTAddress),
		"to":           strings.TrimSpace(p.To),
		"tx_hash":      hexHash,
		"explorer_url": url,
		"note":         "Transfer broadcast. Report explorer_url verbatim; never build your own link.",
	})
	return string(out), nil
}
