package tools

import (
	"context"
	"math/big"
	"strings"
	"testing"

	"github.com/TONresistor/gocoon-agent/pkg/wallet"
)

type jettonSendProbe struct{ calls int }

func (*jettonSendProbe) JettonData(context.Context, string) (*wallet.JettonMeta, error) {
	return nil, nil
}

func (*jettonSendProbe) JettonBalanceOf(context.Context, string) (*wallet.JettonHolding, error) {
	return nil, nil
}

func (p *jettonSendProbe) SendJetton(context.Context, string, string, *big.Int) (*wallet.JettonSendResult, error) {
	p.calls++
	return &wallet.JettonSendResult{}, nil
}

func TestParseUnits(t *testing.T) {
	ok := []struct {
		in       string
		decimals int
		want     string
	}{
		{"1.5", 6, "1500000"},
		{"100", 0, "100"},
		{"0.0001", 9, "100000"},
		{"1", 9, "1000000000"},
		{"0.000001", 6, "1"},
		{"  2.25  ", 2, "225"},
	}
	for _, c := range ok {
		got, err := parseUnits(c.in, c.decimals)
		if err != nil {
			t.Fatalf("parseUnits(%q,%d) unexpected err: %v", c.in, c.decimals, err)
		}
		if got.String() != c.want {
			t.Errorf("parseUnits(%q,%d) = %s, want %s", c.in, c.decimals, got.String(), c.want)
		}
	}

	bad := []struct {
		in       string
		decimals int
	}{
		{"0", 9},
		{"-1", 9},
		{"1.5", 0},
		{"0.0000001", 6},
		{"abc", 9},
		{"", 9},
		{"1.2.3", 9},
	}
	for _, c := range bad {
		if _, err := parseUnits(c.in, c.decimals); err == nil {
			t.Errorf("parseUnits(%q,%d) expected error, got nil", c.in, c.decimals)
		}
	}
}

func TestJettonSendRejectsMissingDecimalsBeforeProviderCall(t *testing.T) {
	provider := &jettonSendProbe{}
	tool := NewJettonSend(provider)
	_, err := tool.Execute(context.Background(), []byte(`{"address":"EQ_master","to":"EQ_dest","amount":"5"}`))
	if err == nil || !strings.Contains(err.Error(), "decimals") {
		t.Fatalf("error = %v, want missing decimals", err)
	}
	if provider.calls != 0 {
		t.Fatalf("provider called %d times", provider.calls)
	}
}

func TestDexPoolHelpers(t *testing.T) {
	if got := trimUSD("6645875.257647247814822087814523587923"); got != "6645875.26" {
		t.Errorf("trimUSD = %s, want 6645875.26", got)
	}
	if got := trimUSD("not-a-number"); got != "not-a-number" {
		t.Errorf("trimUSD passthrough = %s", got)
	}
	if got := lpFeePct("7"); got != "0.07" {
		t.Errorf("lpFeePct(7) = %s, want 0.07", got)
	}
	if got := lpFeePct(""); got != "" {
		t.Errorf("lpFeePct(\"\") = %q, want empty", got)
	}
	if !(tvlFloat("12.5") > tvlFloat("3.1")) {
		t.Errorf("tvlFloat ordering wrong: 12.5 should sort above 3.1")
	}
	if tvlFloat("garbage") != 0 {
		t.Errorf("tvlFloat(garbage) should be 0")
	}
}
