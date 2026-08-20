package dedust

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"
)

func TestLiveSearch(t *testing.T) {
	if os.Getenv("GOCOON_AGENT_LIVE") != "1" {
		t.Skip("set GOCOON_AGENT_LIVE=1 to run the live DeDust API test")
	}
	query := strings.TrimSpace(os.Getenv("GOCOON_AGENT_LIVE_TOKEN_QUERY"))
	if query == "" {
		t.Skip("set GOCOON_AGENT_LIVE_TOKEN_QUERY to a ticker or token name")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	coins, err := NewClient().Search(ctx, query, 10, true)
	if err != nil {
		t.Fatalf("search: %v", err)
	}
	if len(coins) == 0 {
		t.Fatalf("expected at least one match for %q", query)
	}
	for _, c := range coins {
		if !c.IsUranus {
			t.Errorf("onlyUranus filter leaked a non-uranus coin: %s", c.Ticker)
		}
		if c.AddressRaw == "" {
			t.Errorf("coin %s has empty address", c.Ticker)
		}
		t.Logf("candidate: ticker=%s name=%q addr=%s mcap=%s liq=%s holders=%d",
			c.Ticker, c.Name, c.AddressRaw, c.MarketCapUSD, c.LiquidityTON, c.Holders)
	}

	got, err := NewClient().ByAddress(ctx, coins[0].AddressRaw)
	if err != nil {
		t.Fatalf("by-address: %v", err)
	}
	if got == nil || got.AddressRaw != coins[0].AddressRaw {
		t.Fatalf("by-address round-trip mismatch: %+v", got)
	}
}

func TestLiveHoldings(t *testing.T) {
	if os.Getenv("GOCOON_AGENT_LIVE") != "1" {
		t.Skip("set GOCOON_AGENT_LIVE=1 to run the live DeDust API test")
	}
	walletAddress := strings.TrimSpace(os.Getenv("GOCOON_AGENT_LIVE_WALLET"))
	if walletAddress == "" {
		t.Skip("set GOCOON_AGENT_LIVE_WALLET to the wallet address to inspect")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	hs, err := NewClient().Holdings(ctx, walletAddress)
	if err != nil {
		t.Fatalf("holdings: %v", err)
	}
	if len(hs) == 0 {
		t.Fatal("expected at least one Uranus holding")
	}
	for _, h := range hs {
		t.Logf("holding: ticker=%s addr=%s balance=%s value_ton=%s author=%s curve=%s/%s",
			h.Ticker, h.AddressRaw, h.BalanceFormatted, h.ValueTON, h.AuthorRaw, h.CurveCollected, h.CurveMax)
		if h.AddressRaw == "" || h.Ticker == "" {
			t.Errorf("holding missing address/ticker: %+v", h)
		}
	}
}
