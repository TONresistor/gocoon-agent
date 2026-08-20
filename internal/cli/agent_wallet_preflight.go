package cli

import (
	"errors"
	"fmt"

	"github.com/TONresistor/gocoon-agent/pkg/wallet"
)

func preflightAgentWallet(path string) error {
	stored, err := wallet.Load(path)
	if err != nil {
		if errors.Is(err, wallet.ErrNotFound) {
			return fmt.Errorf("agent TON wallet is required; run `gocoon-agent init`")
		}
		return fmt.Errorf("agent TON wallet is invalid: %w", err)
	}
	derived, err := wallet.Import(stored.Mnemonic, wallet.MainnetGlobalID)
	if err != nil {
		return fmt.Errorf("agent TON wallet seed is invalid: %w", err)
	}
	if stored.Version != derived.Version || stored.Address != derived.Address || stored.PublicKey != derived.PublicKey {
		return fmt.Errorf("agent TON wallet metadata does not match its mnemonic; restore the correct wallet backup")
	}
	return nil
}
