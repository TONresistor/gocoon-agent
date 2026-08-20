package tools

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/TONresistor/gocoon-agent/internal/tools/permissions"
)

func TestEveryDefaultToolHasExplicitProvider(t *testing.T) {
	require.Len(t, toolProviders, len(permissions.Defaults))
	for name := range permissions.Defaults {
		provider, ok := toolProviders[name]
		require.True(t, ok, name)
		require.NotEqual(t, ProviderOther, provider, name)
	}
}

func TestProviderCounts(t *testing.T) {
	counts := map[ProviderID]int{}
	for _, provider := range toolProviders {
		counts[provider]++
	}
	require.Equal(t, 7, counts[ProviderBuiltIn])
	require.Equal(t, 13, counts[ProviderTON])
	require.Equal(t, 4, counts[ProviderStonfi])
	require.Equal(t, 2, counts[ProviderOmniston])
	require.Equal(t, 1, counts[ProviderDedust])
	require.Equal(t, 7, counts[ProviderUranus])
	require.Equal(t, 5, counts[ProviderTelegram])
	require.Equal(t, 9, counts[ProviderTwitter])
	require.Equal(t, 2, counts[ProviderTavily])
	require.Equal(t, 2, counts[ProviderOpenRouter])
	require.Equal(t, 5, counts[ProviderGiftAsset])
	require.Equal(t, 1, counts[ProviderDexScreener])
}
