package cli

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"log"
	"math/big"
	"sync"
	"time"

	"github.com/xssnick/tonutils-go/address"
	"github.com/xssnick/tonutils-go/liteclient"
	"github.com/xssnick/tonutils-go/tlb"
	"github.com/xssnick/tonutils-go/ton"
	tonwallet "github.com/xssnick/tonutils-go/ton/wallet"

	agentwallet "github.com/TONresistor/gocoon-agent/pkg/wallet"
)

func withdrawAgentWallet(ctx context.Context, dest *address.Address, tonConfig string, prog withdrawProgress) error {
	if prog == nil {
		prog = func(withdrawEvent) {}
	}
	emit := func(status, msg string) {
		prog(withdrawEvent{
			Stage:   withdrawStageAgent,
			Status:  status,
			Message: msg,
			At:      time.Now().UTC(),
		})
	}

	stored, err := agentwallet.Load(agentwallet.DefaultPath())
	if err != nil {
		if err == agentwallet.ErrNotFound {
			emit(withdrawEventStatusSkipped, "Agent wallet absent — skipped")
			return nil
		}
		return err
	}

	pool, api, err := newTONAPI(ctx, tonConfig)
	if err != nil {
		return err
	}
	defer pool.Stop()
	w, err := tonwallet.FromSeedWithOptions(api, stored.Mnemonic,
		tonwallet.ConfigV5R1Final{NetworkGlobalID: agentwallet.MainnetGlobalID})
	if err != nil {
		return fmt.Errorf("derive wallet: %w", err)
	}
	restoreLog := suppressTrustedBlockWarning()
	defer restoreLog()
	mc, err := api.CurrentMasterchainInfo(ctx)
	if err != nil {
		return fmt.Errorf("masterchain: %w", err)
	}
	acc, err := api.GetAccount(ctx, mc, w.WalletAddress())
	if err != nil {
		return fmt.Errorf("get account: %w", err)
	}
	if acc == nil || acc.State == nil {
		emit(withdrawEventStatusSkipped, "Agent wallet empty — skipped")
		return nil
	}
	balance := acc.State.Balance.Nano()
	const buffer = uint64(10_000_000)
	send := new(big.Int).Sub(balance, big.NewInt(int64(buffer)))
	if send.Sign() <= 0 {
		emit(withdrawEventStatusSkipped, "Agent wallet empty — skipped")
		return nil
	}
	coins, err := tlb.FromNano(send, 9)
	if err != nil {
		return fmt.Errorf("coins: %w", err)
	}
	wctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	msg, err := agentwallet.BuildTransferMessage(
		wctx,
		api.WaitForBlock(mc.SeqNo),
		mc,
		w,
		dest,
		coins,
		"withdraw",
	)
	if err != nil {
		return fmt.Errorf("transfer: %w", err)
	}
	if _, _, err := w.SendWaitTransaction(wctx, msg); err != nil {
		return fmt.Errorf("transfer: %w", err)
	}
	emit(withdrawEventStatusOK, "Agent wallet withdrawn")
	return nil
}

func newTONAPI(ctx context.Context, configPath string) (*liteclient.ConnectionPool, ton.APIClientWrapped, error) {
	globalConfig, err := liteclient.GetConfigFromFile(configPath)
	if err != nil {
		return nil, nil, fmt.Errorf("liteclient config: %w", err)
	}
	pool := liteclient.NewConnectionPool()
	if err := pool.AddConnectionsFromConfig(ctx, globalConfig); err != nil {
		pool.Stop()
		return nil, nil, fmt.Errorf("liteclient connect: %w", err)
	}
	baseAPI := ton.NewAPIClient(pool, ton.ProofCheckPolicySecure)
	return pool, baseAPI.WithRetry(), nil
}

var tonLogMu sync.Mutex

type tonLogFilter struct {
	destination io.Writer
}

func (f tonLogFilter) Write(p []byte) (int, error) {
	if bytes.Contains(p, []byte("trusted block was not set on initialization")) {
		return len(p), nil
	}
	return f.destination.Write(p)
}

func suppressTrustedBlockWarning() func() {
	tonLogMu.Lock()
	previous := log.Writer()
	log.SetOutput(tonLogFilter{destination: previous})
	return func() {
		log.SetOutput(previous)
		tonLogMu.Unlock()
	}
}
