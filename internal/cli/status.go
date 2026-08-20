package cli

import (
	"fmt"

	"github.com/spf13/cobra"
)

func NewStatusCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "status",
		Short: "Show channel + runner state (requires `gocoon-agent start` to be active)",
		RunE: func(cmd *cobra.Command, args []string) error {
			gocoonBin, err := ensureGocoonExtracted()
			if err != nil {
				return err
			}
			if err := runForeground(cmd.Context(), gocoonBin, "status"); err != nil {
				return fmt.Errorf("status: %w (is `gocoon-agent start` active?)", err)
			}
			return nil
		},
	}
}
