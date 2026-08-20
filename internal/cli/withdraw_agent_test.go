package cli

import (
	"bytes"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestTonLogFilterDropsOnlyTrustedBlockWarning(t *testing.T) {
	var output bytes.Buffer
	filter := tonLogFilter{destination: &output}

	warning := []byte("trusted block was not set on initialization")
	written, err := filter.Write(warning)
	require.NoError(t, err)
	require.Len(t, warning, written)
	require.Empty(t, output.String())

	_, err = filter.Write([]byte("another diagnostic"))
	require.NoError(t, err)
	require.Equal(t, "another diagnostic", output.String())
}
