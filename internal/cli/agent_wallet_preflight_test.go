package cli

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/TONresistor/gocoon-agent/pkg/wallet"
)

func TestPreflightAgentWalletIsMandatoryAndSelfConsistent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "wallet.json")

	err := preflightAgentWallet(path)
	require.ErrorContains(t, err, "required")

	stored, err := wallet.Generate(wallet.MainnetGlobalID)
	require.NoError(t, err)
	require.NoError(t, wallet.Save(path, stored))
	require.NoError(t, preflightAgentWallet(path))

	stored.Address = "EQ_not_the_derived_address"
	require.NoError(t, wallet.Save(path, stored))
	err = preflightAgentWallet(path)
	require.ErrorContains(t, err, "does not match")
}
