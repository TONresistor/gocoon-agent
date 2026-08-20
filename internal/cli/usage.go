package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"math/big"
	"strings"

	"github.com/spf13/cobra"
)

func NewUsageCmd() *cobra.Command {
	var jsonOut bool
	c := &cobra.Command{
		Use:   "usage",
		Short: "Show channel usage — spent / remaining / stake (requires `gocoon-agent start` to be active)",
		RunE: func(cmd *cobra.Command, args []string) error {
			u, err := collectUsage(cmd.Context())
			if err != nil {
				return err
			}
			if jsonOut {
				enc := json.NewEncoder(cmd.OutOrStdout())
				enc.SetIndent("", "  ")
				return enc.Encode(u)
			}
			printUsage(cmd.OutOrStdout(), u)
			return nil
		},
	}
	c.Flags().BoolVar(&jsonOut, "json", false, "print JSON")
	return c
}

type channelUsage struct {
	ClientSC          string `json:"client_sc"`
	State             string `json:"state"`
	BalanceNano       string `json:"balance_nano"`
	BalanceTON        string `json:"balance_ton"`
	StakeNano         string `json:"stake_nano"`
	StakeTON          string `json:"stake_ton"`
	TokensUsed        uint64 `json:"tokens_used"`
	UnlockTs          uint32 `json:"unlock_ts"`
	WalletBalanceNano string `json:"cocoon_wallet_balance_nano"`
	WalletBalanceTON  string `json:"cocoon_wallet_balance_ton"`

	AvailableNano string `json:"available_nano"`
	AvailableTON  string `json:"available_ton"`

	TotalRemainingNano string `json:"total_remaining_nano"`
	TotalRemainingTON  string `json:"total_remaining_ton"`
}

func collectUsage(ctx context.Context) (*channelUsage, error) {
	gocoonBin, err := ensureGocoonExtracted()
	if err != nil {
		return nil, err
	}
	walletPath, clientCfgPath, _, err := cocoonPaths()
	if err != nil {
		return nil, err
	}
	clientSC, err := fetchClientSC(ctx, runnerBaseURL)
	if err != nil {
		return nil, err
	}

	out, err := runShell(ctx, gocoonBin,
		"channel", "info", "--json",
		"--client-sc", clientSC,
		"--config", clientCfgPath,
	)
	if err != nil {
		return nil, fmt.Errorf("gocoon channel info: %w: %s", err, strings.TrimSpace(out))
	}
	var info struct {
		Address     string `json:"address"`
		StateName   string `json:"state_name"`
		BalanceNano string `json:"balance_nano"`
		BalanceTON  string `json:"balance_ton"`
		StakeNano   string `json:"stake_nano"`
		StakeTON    string `json:"stake_ton"`
		TokensUsed  uint64 `json:"tokens_used"`
		UnlockTs    uint32 `json:"unlock_ts"`
	}
	if err := json.Unmarshal([]byte(out), &info); err != nil {
		return nil, fmt.Errorf("decode gocoon channel info: %w", err)
	}

	balance := bigIntOrZero(info.BalanceNano)
	stake := bigIntOrZero(info.StakeNano)
	available := new(big.Int).Sub(balance, stake)
	if available.Sign() < 0 {
		available.SetInt64(0)
	}

	walletNano, walletErr := readCocoonBalanceNano(ctx, walletPath, clientCfgPath, gocoonBin)
	walletBig := new(big.Int).SetUint64(walletNano)
	if walletErr != nil {

		walletBig.SetInt64(0)
	}

	totalRemaining := new(big.Int).Add(available, walletBig)

	return &channelUsage{
		ClientSC:           info.Address,
		State:              info.StateName,
		BalanceNano:        balance.String(),
		BalanceTON:         info.BalanceTON,
		StakeNano:          stake.String(),
		StakeTON:           info.StakeTON,
		TokensUsed:         info.TokensUsed,
		UnlockTs:           info.UnlockTs,
		WalletBalanceNano:  walletBig.String(),
		WalletBalanceTON:   formatTONNano(walletBig),
		AvailableNano:      available.String(),
		AvailableTON:       formatTONNano(available),
		TotalRemainingNano: totalRemaining.String(),
		TotalRemainingTON:  formatTONNano(totalRemaining),
	}, nil
}

func bigIntOrZero(s string) *big.Int {
	s = strings.TrimSpace(s)
	if s == "" {
		return new(big.Int)
	}
	n, ok := new(big.Int).SetString(s, 10)
	if !ok {
		return new(big.Int)
	}
	return n
}

func printUsage(w interface{ Write([]byte) (int, error) }, u *channelUsage) {
	fmt.Fprintln(w, "── Payment channel ─────────────────────")
	fmt.Fprintln(w, "client_sc      ", u.ClientSC)
	fmt.Fprintln(w, "state          ", u.State)
	fmt.Fprintln(w, "tokens used    ", formatUint(u.TokensUsed))
	fmt.Fprintln(w, "balance        ", u.BalanceTON, "GRAM")
	fmt.Fprintln(w, "  available    ", u.AvailableTON, "GRAM   (spendable on inference)")
	fmt.Fprintln(w, "  stake        ", u.StakeTON, "GRAM   (locked until close)")
	if u.UnlockTs != 0 {
		fmt.Fprintln(w, "unlock_ts      ", u.UnlockTs)
	}
	fmt.Fprintln(w)
	fmt.Fprintln(w, "── COCOON wallet (off-channel) ─────────")
	fmt.Fprintln(w, "balance        ", u.WalletBalanceTON, "GRAM")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "── Total remaining ─────────────────────")
	fmt.Fprintln(w, "available + wallet =", u.TotalRemainingTON, "GRAM")
}

func formatUint(n uint64) string {
	s := fmt.Sprintf("%d", n)
	if len(s) <= 3 {
		return s
	}
	var b strings.Builder
	pre := len(s) % 3
	if pre > 0 {
		b.WriteString(s[:pre])
		if len(s) > pre {
			b.WriteByte(',')
		}
	}
	for i := pre; i < len(s); i += 3 {
		b.WriteString(s[i : i+3])
		if i+3 < len(s) {
			b.WriteByte(',')
		}
	}
	return b.String()
}
