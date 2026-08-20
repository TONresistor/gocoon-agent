package main

import (
	"fmt"
	"os"

	"github.com/mattn/go-isatty"
	"github.com/spf13/cobra"

	"github.com/TONresistor/gocoon-agent/internal/cli"
	"github.com/TONresistor/gocoon-agent/internal/runner"
)

var version = "0.0.0-dev"

func main() {
	runner.GocoonAgentVersion = version

	root := &cobra.Command{
		Use:           "gocoon-agent",
		Short:         "Telegram bot agent backed by gocoon (COCOON over TON)",
		Version:       version,
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			fd := os.Stdin.Fd()
			if !isatty.IsTerminal(fd) && !isatty.IsCygwinTerminal(fd) {
				return cmd.Help()
			}
			return cli.RunInteractive(cmd.Context())
		},
	}
	root.AddCommand(
		cli.NewInitCmd(),
		cli.NewStartCmd(),
		cli.NewWithdrawAllCmd(),
		cli.NewStatusCmd(),
		cli.NewUsageCmd(),
		cli.NewTopupCmd(),
		cli.NewWalletCmd(),
		cli.NewAdminCmd(),
		cli.NewDoctorCmd(),
		cli.NewToolsCmd(),
	)
	if err := root.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}
