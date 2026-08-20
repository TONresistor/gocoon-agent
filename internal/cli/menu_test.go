package cli

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/TONresistor/gocoon-agent/internal/tools/permissions"
)

func TestToolMenuDoesNotPreselectBack(t *testing.T) {
	options := toolMenuOptions(permissions.NewFromDefaults(), "")
	require.NotEmpty(t, options)
	require.NotEqual(t, toolMenuBack, options[0].Value)
	require.Equal(t, toolMenuBack, options[len(options)-1].Value)
	for _, option := range options {
		require.NotEmpty(t, option.Value)
	}
}

func TestToolProviderMenuGroupsTools(t *testing.T) {
	registry := permissions.NewFromDefaults()
	providers := toolProviderMenuOptions(registry)
	require.Equal(t, "built_in", providers[0].Value)
	require.Equal(t, toolMenuAll, providers[len(providers)-2].Value)
	require.Equal(t, toolMenuBack, providers[len(providers)-1].Value)

	twitter := toolMenuOptions(registry, "twitter")
	require.Len(t, twitter, 10)
	for _, option := range twitter[:len(twitter)-1] {
		require.Contains(t, option.Value, "twitter_")
	}
}
