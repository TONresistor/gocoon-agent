package cli

import (
	"fmt"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/TONresistor/gocoon-agent/internal/config"
	"github.com/TONresistor/gocoon-agent/internal/memory"
)

func NewAdminCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "admin",
		Short: "Manage the Telegram admin user",
	}
	cmd.AddCommand(
		newAdminStatusCmd(),
		newAdminSetCmd(),
		newAdminResetCmd(),
	)
	return cmd
}

func newAdminStatusCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "status",
		Short: "Show the configured Telegram admin user ID",
		RunE: func(cmd *cobra.Command, args []string) error {
			mem, err := openDefaultMemory()
			if err != nil {
				return err
			}
			defer func() { _ = mem.Close() }()

			id, ok, err := mem.GetAdminChatID(cmd.Context())
			if err != nil {
				return err
			}
			if !ok {
				fmt.Println(warnStyle.Render("admin: not set"))
				fmt.Println(infoStyle.Render("Set one with `gocoon-agent admin set <telegram_user_id>`."))
				return nil
			}
			fmt.Println(okStyle.Render(fmt.Sprintf("admin: %d", id)))
			if bcID, ok, err := mem.GetBusinessConnectionID(cmd.Context()); err != nil {
				return err
			} else if ok {
				fmt.Println(okStyle.Render("chat automation: connected " + setupShortValue(bcID)))
			} else {
				fmt.Println(infoStyle.Render("chat automation: not connected"))
			}
			return nil
		},
	}
}

func newAdminSetCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "set <telegram_user_id>",
		Short: "Set the Telegram user ID allowed to control the bot",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := parseAdminChatID(args[0])
			if err != nil {
				return err
			}
			mem, err := openDefaultMemory()
			if err != nil {
				return err
			}
			defer func() { _ = mem.Close() }()

			if err := mem.SetAdminChatID(cmd.Context(), id); err != nil {
				return err
			}
			if _, err := mem.DeleteBusinessConnection(cmd.Context()); err != nil {
				return err
			}
			fmt.Println(okStyle.Render(fmt.Sprintf("admin set: %d", id)))
			return nil
		},
	}
}

func newAdminResetCmd() *cobra.Command {
	var yes bool
	cmd := &cobra.Command{
		Use:   "reset",
		Short: "Remove the configured admin user ID",
		RunE: func(cmd *cobra.Command, args []string) error {
			if !yes {
				ok, err := confirm(
					"Remove Telegram admin?",
					"Without an admin, the bot will reject all Telegram messages until you set one again. This is useful for recovery, but not recommended for normal operation.",
					"Remove admin",
				)
				if err != nil {
					return err
				}
				if !ok {
					return fmt.Errorf("admin reset canceled")
				}
			}

			mem, err := openDefaultMemory()
			if err != nil {
				return err
			}
			defer func() { _ = mem.Close() }()

			deleted, err := mem.DeleteAdminChatID(cmd.Context())
			if err != nil {
				return err
			}
			if _, err := mem.DeleteBusinessConnection(cmd.Context()); err != nil {
				return err
			}
			if deleted {
				fmt.Println(okStyle.Render("admin reset"))
			} else {
				fmt.Println(warnStyle.Render("admin was not set"))
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&yes, "yes", false, "skip confirmation")
	return cmd
}

func openDefaultMemory() (*memory.Store, error) {
	return memory.Open(filepath.Join(config.DefaultDir(), "history.db"))
}
