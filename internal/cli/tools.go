package cli

import (
	"fmt"
	"io"
	"path/filepath"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/TONresistor/gocoon-agent/internal/config"
	"github.com/TONresistor/gocoon-agent/internal/tools/permissions"
)

func NewToolsCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "tools",
		Short: "Show the effective per-tool permissions (Defaults ⊕ ~/.gocoon-agent/tools.json)",
		RunE: func(cmd *cobra.Command, args []string) error {
			path := toolsJSONPath()
			r, err := permissions.Load(path)
			if err != nil {
				return fmt.Errorf("tools: %w", err)
			}
			for _, w := range r.Warnings() {
				fmt.Fprintln(cmd.ErrOrStderr(), "warning:", w)
			}
			renderTable(cmd.OutOrStdout(), r)
			fmt.Fprintf(cmd.OutOrStdout(), "\noverrides file: %s\n", path)
			fmt.Fprintln(cmd.OutOrStdout(), "edit overrides from the interactive Tools menu (`gocoon-agent`) or directly in the JSON file.")
			fmt.Fprintln(cmd.OutOrStdout(), "delete the file to reset everything to defaults.")
			return nil
		},
	}
}

func toolsJSONPath() string {
	return filepath.Join(config.DefaultDir(), "tools.json")
}

func renderTable(w io.Writer, r *permissions.Registry) {
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "TOOL\tENABLED\tADMIN\tANYONE")
	fmt.Fprintln(tw, "----\t-------\t-----\t------")
	for _, row := range r.All() {
		name := row.Name
		base := permissions.Defaults[name]
		if row.Perm != base {
			name += " *"
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n",
			name,
			boolMark(row.Perm.Enabled),
			row.Perm.Admin.String(),
			row.Perm.Anyone.String(),
		)
	}
	_ = tw.Flush()
}

func boolMark(b bool) string {
	if b {
		return "yes"
	}
	return "no"
}
