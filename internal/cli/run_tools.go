package cli

import (
	"context"
	"fmt"
	"log/slog"
	"path/filepath"
	"time"

	"github.com/TONresistor/gocoon-agent/internal/bot"
	"github.com/TONresistor/gocoon-agent/internal/config"
	"github.com/TONresistor/gocoon-agent/internal/memory"
	"github.com/TONresistor/gocoon-agent/internal/tools"
	"github.com/TONresistor/gocoon-agent/internal/workspace"
	"github.com/TONresistor/gocoon-agent/pkg/dedust"
	"github.com/TONresistor/gocoon-agent/pkg/ipfs"
	"github.com/TONresistor/gocoon-agent/pkg/twitter"
	"github.com/TONresistor/gocoon-agent/pkg/wallet"
)

func buildToolRegistry(
	ctx context.Context,
	cfg *config.Config,
	mem *memory.Store,
	ws *workspace.Store,
	cocoonDir string,
	logger *slog.Logger,
	ui *runUI,
	fwd *senderForwarder,
) (*tools.Registry, bot.WalletViewer, error) {
	registry := tools.NewRegistry()
	var walletViewer bot.WalletViewer

	if cfg.DefaultToolsEnabled() && cfg.Providers.Tavily.APIKey != "" {
		registry.Register(tools.NewWebSearch(cfg.Providers.Tavily.APIKey))
		registry.Register(tools.NewWebFetch(cfg.Providers.Tavily.APIKey))
	}
	if cfg.DefaultToolsEnabled() && cfg.Providers.OpenRouter.APIKey != "" {
		or := cfg.Providers.OpenRouter
		registry.Register(tools.NewGenerateImageFlux(or.BaseURL, or.APIKey, or.FluxModel, fwd))
		registry.Register(tools.NewGenerateImageNano(or.BaseURL, or.APIKey, or.NanoModel, fwd))
	}
	if cfg.DefaultToolsEnabled() && cfg.Providers.GiftAsset.APIKey != "" {
		gift := cfg.Providers.GiftAsset
		registry.Register(tools.NewGiftFloor(gift.BaseURL, gift.APIKey))
		registry.Register(tools.NewGiftCollectionStats(gift.BaseURL, gift.APIKey))
		registry.Register(tools.NewGiftRecentSales(gift.BaseURL, gift.APIKey))
		registry.Register(tools.NewGiftMarketVolume(gift.BaseURL, gift.APIKey))
		registry.Register(tools.NewGiftUserValue(gift.BaseURL, gift.APIKey))
	}
	if cfg.DefaultToolsEnabled() {
		registry.Register(tools.NewTokenMarket(cfg.Providers.DexScreener.BaseURL))
	}
	if cfg.DefaultToolsEnabled() {
		stored, werr := wallet.Load(wallet.DefaultPath())
		if werr != nil {
			return nil, nil, fmt.Errorf("agent TON wallet is required: %w", werr)
		}
		tonConfigPath := filepath.Join(cocoonDir, "ton-config.json")
		wctx, wcancel := context.WithTimeout(ctx, 15*time.Second)
		wcli, err := wallet.NewClient(wctx, tonConfigPath, stored)
		wcancel()
		if err != nil {
			return nil, nil, fmt.Errorf("initialize mandatory agent TON wallet: %w", err)
		}
		registry.Register(tools.NewTONGetAddress(wcli))
		registry.Register(tools.NewTONGetBalance(wcli))
		registry.Register(tools.NewTONSend(wcli))

		registerSwapTools(registry, wcli, "", "", 0)

		registry.Register(tools.NewJettonInfo(wcli))
		registry.Register(tools.NewJettonBalance(wcli))
		registry.Register(tools.NewJettonSend(wcli))
		registry.Register(tools.NewTONTxHistory(wcli))

		registry.Register(tools.NewTONDNSResolve(wcli))

		registry.Register(tools.NewTONDNSInfo(wcli))

		registry.Register(tools.NewTONAddressInfo(wcli))

		registry.Register(tools.NewNFTInfo(wcli))
		registry.Register(tools.NewNFTCollectionInfo(wcli))
		registry.Register(tools.NewNFTSend(wcli))

		memeAPI := dedust.NewClient()
		registry.Register(tools.NewUranusTokenSearch(memeAPI))
		registry.Register(tools.NewUranusMyTokens(memeAPI, wcli.AddressString()))

		registry.Register(tools.NewJettonPortfolio(memeAPI, wcli.AddressString()))
		registry.Register(tools.NewUranusInfo(wcli, memeAPI))
		registry.Register(tools.NewUranusBuy(wcli, memeAPI))
		registry.Register(tools.NewUranusSell(wcli, memeAPI))

		var mediaReader tools.MediaReader
		if ws != nil {
			mediaReader = ws
		}
		registry.Register(tools.NewUranusDeploy(wcli, ipfs.NewPinner(cfg.Providers.Pinata.JWT), mediaReader, fwd))
		registry.Register(tools.NewUranusClaimFees(wcli, memeAPI))
		walletViewer = walletAdapter{cli: wcli}
		logger.Info("wallet: agent wallet loaded", "address", stored.Address)
		ui.OK("agent wallet loaded " + setupShortValue(stored.Address))
	}
	if cfg.DefaultToolsEnabled() {
		if ws != nil {
			registry.Register(tools.NewWorkspaceList(ws))
			registry.Register(tools.NewWorkspaceRead(ws))
			registry.Register(tools.NewWorkspaceWrite(ws))

			registry.Register(tools.NewSaveMedia(fwd, ws))
			logger.Info("workspace: ready", "root", ws.Root())
			ui.OK("workspace ready")
		}
		registry.Register(tools.NewMemorySet(mem))
		registry.Register(tools.NewMemoryGet(mem))
		registry.Register(tools.NewMemorySearch(mem))

		registry.Register(tools.NewTONTokenSearch())

		registry.Register(tools.NewTONPrice())
		registry.Register(tools.NewJettonPrice())
		registry.Register(tools.NewTONDexPools())
	}
	if cfg.DefaultToolsEnabled() {
		registry.Register(tools.NewTelegramSendMessage(fwd, mem))
		registry.Register(tools.NewTelegramChatAutomation(mem, fwd))
		registry.Register(tools.NewTelegramAdmin(fwd))

		registry.Register(tools.NewTelegramGifts(fwd))
		registry.Register(tools.NewRequestStarPayment(fwd))
	}

	if cfg.DefaultToolsEnabled() && cfg.XConfigured() {
		x := cfg.Providers.X
		xc := twitter.NewClient(twitter.Credentials{
			APIKey:       x.APIKey,
			APISecret:    x.APISecret,
			AccessToken:  x.AccessToken,
			AccessSecret: x.AccessSecret,
		})
		registry.Register(tools.NewTwitterPost(xc))
		registry.Register(tools.NewTwitterReply(xc))
		registry.Register(tools.NewTwitterSearch(xc))
		registry.Register(tools.NewTwitterMentions(xc))
		registry.Register(tools.NewTwitterUserPosts(xc))
		registry.Register(tools.NewTwitterGetPost(xc))
		registry.Register(tools.NewTwitterLike(xc))
		registry.Register(tools.NewTwitterRepost(xc))
		registry.Register(tools.NewTwitterDelete(xc))
		logger.Info("tools: X (Twitter) tools registered")
		ui.OK("X (Twitter) tools registered")
	}

	if len(cfg.EnabledTools) > 0 {
		before := registry.Names()
		registry.FilterByNames(cfg.EnabledTools)
		logger.Info("tools: allowlist applied",
			"before", before, "after", registry.Names(), "allow", cfg.EnabledTools)
	}
	logger.Info("tools: registry built", "count", registry.Len(), "names", registry.Names())
	ui.OK(fmt.Sprintf("%d tools registered", registry.Len()))

	return registry, walletViewer, nil
}
