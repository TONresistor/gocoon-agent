package cli

import (
	"fmt"
	"math/big"
	"strings"

	"github.com/spf13/cobra"
)

func NewTopupCmd() *cobra.Command {
	var amountTON string
	c := &cobra.Command{
		Use:   "topup",
		Short: "Add GRAM to the payment channel (requires `gocoon-agent start` active)",
		RunE: func(cmd *cobra.Command, args []string) error {
			if strings.TrimSpace(amountTON) == "" {
				return fmt.Errorf("--amount is required (in GRAM, e.g. 5)")
			}
			nano, err := tonToNano(amountTON)
			if err != nil {
				return fmt.Errorf("invalid amount: %w", err)
			}
			gocoonBin, err := ensureGocoonExtracted()
			if err != nil {
				return err
			}
			clientSC, err := fetchClientSC(cmd.Context(), runnerBaseURL)
			if err != nil {
				return err
			}
			fmt.Printf("Topping up channel with %s GRAM (%s nanoGRAM)…\n", amountTON, nano)
			return runForeground(cmd.Context(), gocoonBin,
				"channel", "topup", "--amount", nano, "--client-sc", clientSC)
		},
	}
	c.Flags().StringVar(&amountTON, "amount", "", "GRAM amount to add to the channel (decimal, e.g. \"5\")")
	return c
}

func tonToNano(s string) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", fmt.Errorf("empty amount")
	}
	intPart, fracPart, hasFrac := strings.Cut(s, ".")
	if hasFrac && len(fracPart) > 9 {
		return "", fmt.Errorf("at most 9 decimal places (1 nanoGRAM precision)")
	}

	for len(fracPart) < 9 {
		fracPart += "0"
	}
	combined := strings.TrimLeft(intPart+fracPart, "0")
	if combined == "" {
		combined = "0"
	}

	n, ok := new(big.Int).SetString(combined, 10)
	if !ok || n.Sign() < 0 {
		return "", fmt.Errorf("not a valid amount")
	}
	return n.String(), nil
}
