package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math/big"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/spf13/cobra"

	"github.com/TONresistor/gocoon-agent/internal/config"
	appruntime "github.com/TONresistor/gocoon-agent/internal/runtime"
)

type RunOptions struct {
	Debug bool
}

func NewStartCmd() *cobra.Command {
	var opts RunOptions
	cmd := &cobra.Command{
		Use:   "start",
		Short: "Run the bot in the foreground (Ctrl-C to stop)",
		RunE: func(cmd *cobra.Command, args []string) error {
			return RunWithOptions(cmd.Context(), opts)
		},
	}
	cmd.Flags().BoolVar(&opts.Debug, "debug", false, "print raw structured logs to the terminal")
	return cmd
}

func Run(parent context.Context) error {
	return RunWithOptions(parent, RunOptions{})
}

func RunWithOptions(parent context.Context, opts RunOptions) error {
	cfg, err := config.Load(config.DefaultPath())
	if errors.Is(err, config.ErrConfigNotFound) {
		return fmt.Errorf("config not found at %s; run `gocoon-agent init` first", config.DefaultPath())
	}
	if err != nil {
		return err
	}

	dataDir := config.DefaultDir()
	logFile, logWriter, logPath, err := openRunLog(dataDir, opts.Debug)
	if err != nil {
		return err
	}
	defer func() { _ = logFile.Close() }()

	ui := newRunUI(opts.Debug)
	ui.Header(logPath)
	level := slog.LevelInfo
	if opts.Debug {
		level = slog.LevelDebug
	}
	logger := slog.New(slog.NewTextHandler(logWriter, &slog.HandlerOptions{Level: level}))

	childWriter := io.Writer(logWriter)
	if !opts.Debug {
		childWriter = newCocoonLogFilter(logWriter, ui)
	}

	br := NewBotRuntime(cfg, opts, ui, logger, childWriter)
	svc := appruntime.New(appruntime.Config{Runtime: br})
	owned := appruntime.NewOwnedService(svc, filepath.Join(dataDir, "runtime.lock"))
	defer func() { _ = owned.Close() }()

	ctx, cancel := signal.NotifyContext(parent, os.Interrupt, syscall.SIGTERM)
	defer cancel()

	if err := owned.Start(ctx); err != nil {
		return err
	}

	select {
	case <-ctx.Done():
	case <-br.PollerDone():
	}

	stopCtx, stopCancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer stopCancel()
	if err := owned.Stop(stopCtx); err != nil {
		return err
	}
	return nil
}

const minCocoonRegisterBalanceNano = uint64(2_000_000_000)

func preflightCocoonWalletBalance(ctx context.Context, walletPath, clientCfgPath, gocoonBin string, ui *runUI, logger *slog.Logger) error {
	checkCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	balance, err := readCocoonBalanceNano(checkCtx, walletPath, clientCfgPath, gocoonBin)
	if err != nil {
		logger.Warn("cocoon wallet preflight failed; continuing", "err", err)
		ui.Warn("could not read COCOON wallet balance — continuing")
		return nil
	}
	if balance >= minCocoonRegisterBalanceNano {
		return nil
	}
	ton := formatTONNano(new(big.Int).SetUint64(balance))
	return fmt.Errorf("COCOON wallet balance is %s GRAM; `gocoon-agent start` needs at least 2 GRAM free for the on-chain register transaction. Top up the COCOON wallet, or run `gocoon-agent withdraw <wallet>` to close and withdraw the channel", ton)
}
