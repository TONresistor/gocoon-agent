package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/charmbracelet/huh"
	"github.com/spf13/cobra"

	"github.com/TONresistor/gocoon-agent/internal/config"
	"github.com/TONresistor/gocoon-agent/pkg/wallet"
)

func NewWalletCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "wallet",
		Short: "Manage the agent's TON wallet (separate from the COCOON inference wallet)",
	}
	cmd.AddCommand(newWalletInfoCmd())
	cmd.AddCommand(newWalletGenerateCmd())
	cmd.AddCommand(newWalletImportCmd())
	return cmd
}

func newWalletInfoCmd() *cobra.Command {
	var jsonOut bool
	cmd := &cobra.Command{
		Use:   "info",
		Short: "Show the agent wallet address, version, and on-chain balance",
		RunE: func(cmd *cobra.Command, args []string) error {
			return walletInfo(cmd.Context(), jsonOut)
		},
	}
	cmd.Flags().BoolVar(&jsonOut, "json", false, "output JSON instead of human text")
	return cmd
}

func walletInfo(ctx context.Context, jsonOut bool) error {
	stored, err := wallet.Load(wallet.DefaultPath())
	if err != nil {
		return err
	}
	cfg, _ := config.Load(config.DefaultPath())
	cocoonDir := filepath.Join(config.DefaultDir(), "cocoon")
	if cfg != nil {
		if dir, err := config.ExpandHome(cfg.CocoonDataDir); err == nil && dir != "" {
			cocoonDir = dir
		}
	}
	tonConfigPath := filepath.Join(cocoonDir, "ton-config.json")

	if _, err := os.Stat(tonConfigPath); errors.Is(err, os.ErrNotExist) {

		if jsonOut {
			fmt.Println(stored.Redacted())
			return nil
		}
		fmt.Println("address:", stored.Address)
		fmt.Println("version:", stored.Version)
		fmt.Println("created:", stored.CreatedAt)
		fmt.Println(warnStyle.Render("(no TON config at " + tonConfigPath + ", balance unknown)"))
		return nil
	}

	hctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	cli, err := wallet.NewClient(hctx, tonConfigPath, stored)
	if err != nil {
		return fmt.Errorf("wallet client: %w", err)
	}
	bal, err := cli.GetBalance(hctx)
	if err != nil {
		return fmt.Errorf("get balance: %w", err)
	}
	if jsonOut {
		fmt.Printf(`{"address":%q,"version":%q,"created":%q,"balance_nano":%q}`+"\n",
			stored.Address, stored.Version, stored.CreatedAt, bal.String())
		return nil
	}
	fmt.Println("address:", stored.Address)
	fmt.Println("version:", stored.Version)
	fmt.Println("created:", stored.CreatedAt)
	fmt.Println("balance:", formatTONNano(bal), "GRAM")
	return nil
}

func newWalletGenerateCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "generate",
		Short: "Generate a fresh 24-word mnemonic + V5R1 wallet",
		RunE: func(cmd *cobra.Command, args []string) error {
			return walletGenerate()
		},
	}
}

func walletGenerate() error {
	path := wallet.DefaultPath()
	if _, err := os.Stat(path); err == nil {
		return fmt.Errorf("wallet: %s already exists; use `gocoon-agent withdraw` then the safe setup reset before replacing it", path)
	}
	stored, err := wallet.Generate(wallet.MainnetGlobalID)
	if err != nil {
		return err
	}
	if err := wallet.SaveNew(path, stored); err != nil {
		return err
	}
	fmt.Println(okStyle.Render("✓ Wallet generated at " + path))
	fmt.Println("address:", stored.Address)
	fmt.Println()
	fmt.Println(warnStyle.Render("Save these 24 words in a secure place — they cannot be recovered:"))
	fmt.Println()
	fmt.Println(strings.Join(stored.Mnemonic, " "))
	return nil
}

func newWalletImportCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "import",
		Short: "Import an existing 24-word mnemonic and derive the V5R1 wallet",
		RunE: func(cmd *cobra.Command, args []string) error {
			return walletImport()
		},
	}
}

func walletImport() error {
	path := wallet.DefaultPath()
	if _, err := os.Stat(path); err == nil {
		return fmt.Errorf("wallet: %s already exists; use `gocoon-agent withdraw` then the safe setup reset before replacing it", path)
	}
	var raw string
	form := setupForm(
		huh.NewText().
			Title("Paste your 24-word mnemonic").
			Description("Words separated by spaces or newlines.").
			Value(&raw).
			Validate(func(s string) error {
				if len(strings.Fields(s)) != 24 {
					return fmt.Errorf("expected 24 words, got %d", len(strings.Fields(s)))
				}
				return nil
			}),
	)
	if err := form.Run(); err != nil {
		return err
	}
	words := strings.Fields(raw)
	stored, err := wallet.Import(words, wallet.MainnetGlobalID)
	if err != nil {
		return err
	}
	if err := wallet.SaveNew(path, stored); err != nil {
		return err
	}
	fmt.Println(okStyle.Render("✓ Wallet imported to " + path))
	fmt.Println("address:", stored.Address)
	return nil
}

func formatTONNano(nano interface{ String() string }) string {
	s := nano.String()
	if s == "0" {
		return "0"
	}
	if len(s) <= 9 {
		s = strings.Repeat("0", 9-len(s)+1) + s
	}
	whole := s[:len(s)-9]
	frac := strings.TrimRight(s[len(s)-9:], "0")
	if frac == "" {
		return whole
	}
	return whole + "." + frac
}
