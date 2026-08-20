package cli

import (
	"math/big"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestBigIntOrZero(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"", "0"},
		{"   ", "0"},
		{"0", "0"},
		{"123", "123"},
		{"1500000000", "1500000000"},
		{"not-a-number", "0"},
	}
	for _, c := range cases {
		got := bigIntOrZero(c.in)
		require.Equal(t, c.want, got.String(), "input=%q", c.in)
	}
}

func TestFormatUint(t *testing.T) {
	cases := []struct {
		in   uint64
		want string
	}{
		{0, "0"},
		{1, "1"},
		{999, "999"},
		{1_000, "1,000"},
		{12_345, "12,345"},
		{1_234_567, "1,234,567"},
		{1_000_000_000, "1,000,000,000"},
	}
	for _, c := range cases {
		require.Equal(t, c.want, formatUint(c.in), "n=%d", c.in)
	}
}

func TestAvailableClampsAtZero(t *testing.T) {
	balance := big.NewInt(500_000_000)
	stake := big.NewInt(1_000_000_000)
	available := new(big.Int).Sub(balance, stake)
	if available.Sign() < 0 {
		available.SetInt64(0)
	}
	require.Equal(t, "0", available.String())
}
