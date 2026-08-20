package cli

import (
	"context"
	"errors"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"time"

	tonwallet "github.com/xssnick/tonutils-go/ton/wallet"

	"github.com/TONresistor/gocoon-agent/internal/config"
	"github.com/TONresistor/gocoon-agent/internal/runner"
	"github.com/TONresistor/gocoon-agent/pkg/wallet"
)

type setupDriver struct {
	dataDir            string
	initialCocoonDir   string
	configPath         string
	agentBalanceProbe  func(context.Context) (cocoonBalanceResult, error)
	cocoonBalanceProbe func(context.Context) (cocoonBalanceResult, error)
	activeChannelProbe func(context.Context) (bool, error)
	runnerUpProbe      func(string) bool
}

func newSetupDriver(dataDir string, cfg *config.Config) setupDriver {
	initialCocoonDir := ""
	if cfg != nil {

		initialCocoonDir = cfg.CocoonDataDir
	}
	return setupDriver{dataDir: dataDir, initialCocoonDir: initialCocoonDir, configPath: config.DefaultPath()}
}

func (d setupDriver) CocoonBalance(ctx context.Context) (cocoonBalanceResult, error) {
	cocoonDir, err := d.cocoonDir()
	if err != nil {
		return cocoonBalanceResult{}, err
	}
	walletPath := filepath.Join(cocoonDir, "wallet.json")
	clientCfgPath := filepath.Join(cocoonDir, "client-config.json")
	if _, err := os.Stat(walletPath); err != nil {
		return cocoonBalanceResult{}, errors.New("cocoon wallet not initialized — run `gocoon-agent init` first")
	}
	if _, err := runner.Extract(d.dataDir); err != nil {
		return cocoonBalanceResult{}, fmt.Errorf("extract gocoon: %w", err)
	}
	gocoonBin := runner.GocoonPath(d.dataDir)
	bctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	nano, err := readCocoonBalanceNano(bctx, walletPath, clientCfgPath, gocoonBin)
	if err != nil {
		return cocoonBalanceResult{}, fmt.Errorf("read balance: %w", err)
	}
	return cocoonBalanceResult{
		BalanceTON:  formatTONNano(new(big.Int).SetUint64(nano)),
		BalanceNano: nano,
	}, nil
}

func (d setupDriver) cocoonDir() (string, error) {
	p := d.initialCocoonDir
	if d.configPath != "" {
		fresh, err := config.Load(d.configPath)
		switch {
		case err == nil:
			p = fresh.CocoonDataDir
		case errors.Is(err, config.ErrConfigNotFound):

		default:
			return "", fmt.Errorf("load config for cocoon_data_dir: %w", err)
		}
	}
	if strings.TrimSpace(p) == "" {
		p = filepath.Join(d.dataDir, "cocoon")
	}
	expanded, err := config.ExpandHome(p)
	if err != nil {
		return "", fmt.Errorf("expand cocoon_data_dir: %w", err)
	}
	return expanded, nil
}

func (d setupDriver) AgentBalance(ctx context.Context) (cocoonBalanceResult, error) {
	stored, err := wallet.Load(filepath.Join(d.dataDir, "wallet.json"))
	if err != nil {
		if errors.Is(err, wallet.ErrNotFound) {
			return cocoonBalanceResult{BalanceTON: "0", BalanceNano: 0}, nil
		}
		return cocoonBalanceResult{}, fmt.Errorf("load agent wallet: %w", err)
	}

	bctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	w, err := tonwallet.FromSeedWithOptions(nil, stored.Mnemonic,
		tonwallet.ConfigV5R1Final{NetworkGlobalID: wallet.MainnetGlobalID})
	if err != nil {
		return cocoonBalanceResult{}, fmt.Errorf("derive wallet: %w", err)
	}
	balance, err := tonapiAccountBalance(bctx, w.WalletAddress().Bounce(true).String())
	if err != nil {
		return cocoonBalanceResult{}, fmt.Errorf("agent balance: %w", err)
	}
	return cocoonBalanceResult{
		BalanceTON:  formatTONNano(new(big.Int).SetUint64(balance)),
		BalanceNano: balance,
	}, nil
}

func (d setupDriver) Wipe(ctx context.Context) (wipeResult, error) {
	if d.isRunnerUp() {
		return wipeResult{}, fmt.Errorf("%w: runtime is running; stop it before wiping", errUnsafeWipe)
	}
	if err := d.ensureWipeSafe(ctx); err != nil {
		return wipeResult{}, err
	}
	cocoonDir, err := d.cocoonDir()
	if err != nil {
		return wipeResult{}, fmt.Errorf("%w: locate COCOON state for recovery: %v", errUnsafeWipe, err)
	}
	recoveryDir, err := wipeInstall(d.dataDir, cocoonDir)
	if err != nil {
		return wipeResult{RecoveryDir: recoveryDir}, err
	}

	if err := os.MkdirAll(d.dataDir, 0o700); err != nil {
		return wipeResult{RecoveryDir: recoveryDir}, fmt.Errorf("recreate data dir: %w", err)
	}

	if d.configPath != "" {
		_ = os.Remove(d.configPath)
	}
	return wipeResult{RecoveryDir: recoveryDir}, nil
}

func (d setupDriver) isRunnerUp() bool {
	probe := d.runnerUpProbe
	if probe == nil {
		probe = isRunnerUp
	}
	return probe(runnerBaseURL)
}

func (d setupDriver) ensureWipeSafe(ctx context.Context) error {
	agentWallet := filepath.Join(d.dataDir, "wallet.json")
	if exists, err := regularPathExists(agentWallet); err != nil {
		return fmt.Errorf("%w: inspect agent wallet: %v", errUnsafeWipe, err)
	} else if exists {
		probe := d.agentBalanceProbe
		if probe == nil {
			probe = d.AgentBalance
		}
		balance, err := probe(ctx)
		if err != nil {
			return fmt.Errorf("%w: cannot verify agent wallet balance: %v", errUnsafeWipe, err)
		}
		if balance.BalanceNano != 0 {
			return fmt.Errorf("%w: agent wallet still holds %s TON (%d nano); withdraw it before reset",
				errUnsafeWipe, balance.BalanceTON, balance.BalanceNano)
		}
	}

	cocoonDir, err := d.cocoonDir()
	if err != nil {
		return fmt.Errorf("%w: locate COCOON wallet: %v", errUnsafeWipe, err)
	}
	cocoonWallet := filepath.Join(cocoonDir, "wallet.json")
	if exists, statErr := regularPathExists(cocoonWallet); statErr != nil {
		return fmt.Errorf("%w: inspect COCOON wallet: %v", errUnsafeWipe, statErr)
	} else if exists {
		balanceProbe := d.cocoonBalanceProbe
		if balanceProbe == nil {
			balanceProbe = d.CocoonBalance
		}
		balance, probeErr := balanceProbe(ctx)
		if probeErr != nil {
			return fmt.Errorf("%w: cannot verify COCOON wallet balance: %v", errUnsafeWipe, probeErr)
		}
		if balance.BalanceNano != 0 {
			return fmt.Errorf("%w: COCOON wallet still holds %s TON (%d nano); withdraw it before reset",
				errUnsafeWipe, balance.BalanceTON, balance.BalanceNano)
		}
		channelProbe := d.activeChannelProbe
		if channelProbe == nil {
			channelProbe = d.hasActiveCocoonChannel
		}
		active, probeErr := channelProbe(ctx)
		if probeErr != nil {
			return fmt.Errorf("%w: cannot verify COCOON channel state: %v", errUnsafeWipe, probeErr)
		}
		if active {
			return fmt.Errorf("%w: an active COCOON channel still references this wallet; close and withdraw it before reset", errUnsafeWipe)
		}
	}
	return nil
}

func (d setupDriver) hasActiveCocoonChannel(ctx context.Context) (bool, error) {
	cocoonDir, err := d.cocoonDir()
	if err != nil {
		return false, err
	}
	walletPath := filepath.Join(cocoonDir, "wallet.json")
	clientCfgPath := filepath.Join(cocoonDir, "client-config.json")
	address, err := readCocoonWalletAddress(walletPath, clientCfgPath)
	if err != nil {
		return false, err
	}
	clientSC, err := findClientSCFromChain(ctx, address)
	if errors.Is(err, errNoActiveCocoonChannel) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	gocoonBin, err := ensureGocoonExtracted()
	if err != nil {
		return false, err
	}
	info, err := readCocoonChannelInfo(ctx, gocoonBin, clientCfgPath, clientSC)
	if err != nil {
		return false, err
	}
	return info.active(), nil
}

func regularPathExists(path string) (bool, error) {
	_, err := os.Stat(path)
	if err == nil {
		return true, nil
	}
	if os.IsNotExist(err) {
		return false, nil
	}
	return false, err
}
