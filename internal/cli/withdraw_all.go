package cli

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/spf13/cobra"
)

func NewWithdrawAllCmd() *cobra.Command {
	var force bool
	c := &cobra.Command{
		Use:   "withdraw <wallet>",
		Short: "Close channel + withdraw COCOON wallet + withdraw agent wallet to <wallet>",
		Long: "Withdraw everything to <wallet>. <wallet> can be a TON address (EQ.../UQ...)\n" +
			"or a .ton domain (resolved automatically).\n\n" +
			"`gocoon-agent start` must be stopped first (Ctrl-C in its terminal).",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runWithdrawAll(cmd.Context(), args[0], force, cliWithdrawProgress)
		},
	}
	c.Flags().BoolVar(&force, "yes", false, "skip the confirmation prompt")
	return c
}

func cliWithdrawProgress(e withdrawEvent) {
	message, show := withdrawProgressLabel(e)
	if !show {
		return
	}
	switch e.Status {
	case withdrawEventStatusOK:
		fmt.Println(okStyle.Render(message))
	case withdrawEventStatusWarn, withdrawEventStatusError:
		fmt.Println(warnStyle.Render(message))
	default:
		fmt.Println(infoStyle.Render(message))
	}
}

func withdrawProgressLabel(e withdrawEvent) (string, bool) {
	if e.Status == withdrawEventStatusStarted {
		if e.Stage == withdrawStageWaitRefund {
			return "… " + e.Message, true
		}
		return "", false
	}
	switch e.Status {
	case withdrawEventStatusOK:
		return "✓ " + e.Message, true
	case withdrawEventStatusSkipped:
		return "– " + e.Message, true
	case withdrawEventStatusWarn:
		return "! " + e.Message, true
	case withdrawEventStatusError:
		return "✗ " + e.Message, true
	default:
		return e.Message, true
	}
}

func runWithdrawAll(ctx context.Context, walletArg string, force bool, prog withdrawProgress) error {
	if prog == nil {
		prog = func(withdrawEvent) {}
	}
	emit := func(stage, status, msg string) {
		prog(withdrawEvent{
			Stage:   stage,
			Status:  status,
			Message: msg,
			At:      time.Now().UTC(),
		})
	}

	emit(withdrawStageResolve, withdrawEventStatusStarted, "Resolving destination…")
	dest, prettyDest, err := resolveTONDest(ctx, walletArg)
	if err != nil {
		emit(withdrawStageResolve, withdrawEventStatusError, "Destination resolution failed: "+err.Error())
		return fmt.Errorf("resolve destination: %w", err)
	}
	emit(withdrawStageResolve, withdrawEventStatusOK, "Destination: "+prettyDest)

	if isRunnerUp(runnerBaseURL) {
		return fmt.Errorf("`gocoon-agent start` is running — stop it (Ctrl-C in its terminal) and re-run this command")
	}

	if !force {
		ok, err := confirm(
			"Withdraw everything to "+prettyDest+"?",
			"This closes the COCOON channel, withdraws the COCOON wallet, and withdraws the agent wallet.\n"+
				"Irreversible. Make sure "+prettyDest+" is YOUR address.",
			"Yes, withdraw everything",
		)
		if err != nil {
			return err
		}
		if !ok {
			return fmt.Errorf("withdraw canceled by user")
		}
	}

	walletPath, clientCfgPath, tonConfigPath, err := cocoonPaths()
	if err != nil {
		return err
	}
	cocoonWalletAddr, err := readCocoonWalletAddress(walletPath, clientCfgPath)
	if err != nil {
		return fmt.Errorf("read COCOON wallet address: %w", err)
	}
	gocoonBin, err := ensureGocoonExtracted()
	if err != nil {
		return err
	}

	emit(withdrawStageFindClientSC, withdrawEventStatusStarted,
		"Looking for an active channel via "+shortAddr(cocoonWalletAddr)+"…")
	clientSC, scErr := findClientSCFromChain(ctx, cocoonWalletAddr)
	switch {
	case errors.Is(scErr, errNoActiveCocoonChannel):
		emit(withdrawStageFindClientSC, withdrawEventStatusSkipped,
			"No active COCOON channel — skipped")
	case scErr != nil:
		emit(withdrawStageFindClientSC, withdrawEventStatusError,
			"Could not verify active channel state: "+scErr.Error())
		return fmt.Errorf("verify active COCOON channel: %w", scErr)
	default:
		channelInfo, err := readCocoonChannelInfo(ctx, gocoonBin, clientCfgPath, clientSC)
		if err != nil {
			return fmt.Errorf("verify COCOON channel state: %w", err)
		}
		switch channelInfo.State {
		case cocoonChannelClosed:
			emit(withdrawStageCloseChannel, withdrawEventStatusSkipped, "COCOON channel already closed")
		case cocoonChannelClosing:
			if err := waitForClosedChannel(ctx, gocoonBin, clientCfgPath, clientSC, emit); err != nil {
				return err
			}
		case cocoonChannelActive:
			if err := closeAndWaitForChannel(ctx, gocoonBin, clientCfgPath, clientSC, emit); err != nil {
				return err
			}
		default:
			return fmt.Errorf("unknown COCOON channel state %d", channelInfo.State)
		}
	}

	cocoonBalance, _ := readCocoonBalanceNano(ctx, walletPath, clientCfgPath, gocoonBin)
	const minWithdrawNano = uint64(50_000_000)
	if cocoonBalance > minWithdrawNano {
		emit(withdrawStageCocoon, withdrawEventStatusStarted, "Withdrawing COCOON wallet…")
		if _, err := runShell(ctx, gocoonBin,
			"wallet", "withdraw",
			"--wallet", walletPath,
			"--config", clientCfgPath,
			"--to", dest.String(),
		); err != nil {
			emit(withdrawStageCocoon, withdrawEventStatusError, "COCOON withdrawal failed: "+err.Error())
			return fmt.Errorf("cocoon withdraw: %w", err)
		}
		emit(withdrawStageCocoon, withdrawEventStatusOK, "COCOON wallet withdrawn")
	} else {
		emit(withdrawStageCocoon, withdrawEventStatusSkipped, "COCOON wallet empty — skipped")
	}

	emit(withdrawStageAgent, withdrawEventStatusStarted, "Withdrawing agent wallet…")
	if err := withdrawAgentWallet(ctx, dest, tonConfigPath, prog); err != nil {
		emit(withdrawStageAgent, withdrawEventStatusError,
			"Agent wallet withdrawal failed: "+err.Error()+" (COCOON withdrawal succeeded — agent withdrawal can be retried)")
		return err
	}

	emit(withdrawStageComplete, withdrawEventStatusOK, "Complete → "+prettyDest)
	return nil
}

func closeAndWaitForChannel(ctx context.Context, gocoonBin, clientCfgPath, clientSC string, emit func(string, string, string)) error {
	emit(withdrawStageSpawnRunner, withdrawEventStatusStarted, "Starting gocoon-runner…")
	runnerProc, err := spawnTransientRunner(ctx, clientCfgPath)
	if err != nil {
		emit(withdrawStageSpawnRunner, withdrawEventStatusError, "Failed to start runner: "+err.Error())
		return fmt.Errorf("spawn runner: %w", err)
	}
	defer killRunner(runnerProc)
	if err := waitRunnerControlPlaneReady(ctx, runnerBaseURL, 30*time.Second); err != nil {
		emit(withdrawStageSpawnRunner, withdrawEventStatusError, "Runner unavailable: "+err.Error())
		return fmt.Errorf("runner control plane: %w", err)
	}
	emit(withdrawStageCloseChannel, withdrawEventStatusStarted, "Closing COCOON channel…")
	if _, err := runShell(ctx, gocoonBin,
		"channel", "close",
		"--client-sc", clientSC,
		"--url", runnerBaseURL,
	); err != nil {
		emit(withdrawStageCloseChannel, withdrawEventStatusError, "Channel close failed: "+err.Error())
		return fmt.Errorf("channel close: %w", err)
	}
	channelInfo, err := readCocoonChannelInfo(ctx, gocoonBin, clientCfgPath, clientSC)
	if err != nil {
		return fmt.Errorf("verify channel close: %w", err)
	}
	if channelInfo.State == cocoonChannelActive {
		return errors.New("channel close was not accepted on chain")
	}
	emit(withdrawStageCloseChannel, withdrawEventStatusOK, "COCOON channel close accepted")
	return waitForClosedChannel(ctx, gocoonBin, clientCfgPath, clientSC, emit)
}

func waitForClosedChannel(ctx context.Context, gocoonBin, clientCfgPath, clientSC string, emit func(string, string, string)) error {
	emit(withdrawStageWaitRefund, withdrawEventStatusStarted, "Waiting for stake return (up to 3 min)…")
	if err := waitForCocoonChannelClosed(ctx, gocoonBin, clientCfgPath, clientSC, 3*time.Minute); err != nil {
		emit(withdrawStageWaitRefund, withdrawEventStatusError, "Stake return not confirmed — retry safely")
		return fmt.Errorf("wait for closed channel: %w", err)
	}
	emit(withdrawStageWaitRefund, withdrawEventStatusOK, "Stake returned to COCOON wallet")
	return nil
}
