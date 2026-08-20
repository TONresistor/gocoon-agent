package wallet

import (
	"math/big"
	"testing"

	"github.com/xssnick/tonutils-go/address"
)

func uAddr(t *testing.T, s string) *address.Address {
	t.Helper()
	a, err := address.ParseAddr(s)
	if err != nil {
		t.Fatalf("parse addr %q: %v", s, err)
	}
	return a
}

func TestBuildUranusBuyBody(t *testing.T) {
	ex := uAddr(t, uranusMemeFactory)
	amount := big.NewInt(5_000_000_000)
	minOut := big.NewInt(42)
	s := buildUranusBuyBody(ex, amount, minOut).BeginParse()

	if op := mustU(t, s, 32); op != opUranusBuy {
		t.Fatalf("op = %#x, want %#x", op, opUranusBuy)
	}
	if q := mustU(t, s, 64); q != 0 {
		t.Fatalf("queryId = %d, want 0", q)
	}
	if got := mustCoins(t, s); got.Cmp(amount) != 0 {
		t.Fatalf("amount = %s, want %s", got, amount)
	}
	if got := mustCoins(t, s); got.Cmp(minOut) != 0 {
		t.Fatalf("minOut = %s, want %s", got, minOut)
	}
	if a := mustAddr(t, s); a.String() != ex.String() {
		t.Fatalf("excessesTo = %s, want %s", a, ex)
	}
	if mustBit(t, s) || mustBit(t, s) {
		t.Fatalf("partner/referrer config should be absent")
	}
}

func TestBuildUranusSellBody(t *testing.T) {
	ex := uAddr(t, uranusMemeFactory)
	amount := big.NewInt(1_000_000_000)
	minOut := big.NewInt(7)
	s := buildUranusSellBody(ex, amount, minOut).BeginParse()

	if op := mustU(t, s, 32); op != opUranusSellTokens {
		t.Fatalf("op = %#x, want %#x", op, opUranusSellTokens)
	}
	mustU(t, s, 64)
	if got := mustCoins(t, s); got.Cmp(amount) != 0 {
		t.Fatalf("amount = %s, want %s", got, amount)
	}
	if got := mustCoins(t, s); got.Cmp(minOut) != 0 {
		t.Fatalf("minOut = %s, want %s", got, minOut)
	}
	if a := mustAddr(t, s); a.String() != ex.String() {
		t.Fatalf("excessesTo = %s, want %s", a, ex)
	}
	if mustBit(t, s) || mustBit(t, s) {
		t.Fatalf("partner/referrer config should be absent")
	}
}

func TestBuildUranusDeployBody(t *testing.T) {
	const uri = "https://meta.example/example.json"
	initialBuy := big.NewInt(2_000_000_000)
	s := buildUranusDeployBody(7, uri, initialBuy).BeginParse()

	if op := mustU(t, s, 32); op != opUranusDeployMeme {
		t.Fatalf("op = %#x, want %#x", op, opUranusDeployMeme)
	}
	mustU(t, s, 64)
	if preset := mustU(t, s, 4); preset != 7 {
		t.Fatalf("presetId = %d, want 7", preset)
	}
	ref, err := s.LoadRef()
	if err != nil {
		t.Fatalf("load metadata ref: %v", err)
	}
	got, err := ref.LoadStringSnake()
	if err != nil {
		t.Fatalf("load uri: %v", err)
	}
	if got != uri {
		t.Fatalf("uri = %q, want %q", got, uri)
	}
	if c := mustCoins(t, s); c.Cmp(initialBuy) != 0 {
		t.Fatalf("initialBuy = %s, want %s", c, initialBuy)
	}
	if mustBit(t, s) || mustBit(t, s) {
		t.Fatalf("partner/referrer config should be absent")
	}
}

func TestBuildUranusClaimCreatorFeeBody(t *testing.T) {
	to := uAddr(t, uranusMemeFactory)
	s := buildUranusClaimCreatorFeeBody(to, to).BeginParse()

	if op := mustU(t, s, 32); op != opUranusClaimCreatorFee {
		t.Fatalf("op = %#x, want %#x", op, opUranusClaimCreatorFee)
	}
	mustU(t, s, 64)
	if a := mustAddr(t, s); a.String() != to.String() {
		t.Fatalf("to = %s, want %s", a, to)
	}
	if a := mustAddr(t, s); a.String() != to.String() {
		t.Fatalf("excessesTo = %s, want %s", a, to)
	}
}

func TestUranusMemeFactoryAddressParses(t *testing.T) {
	if _, err := address.ParseAddr(uranusMemeFactory); err != nil {
		t.Fatalf("factory v3 address does not parse: %v", err)
	}
}

func mustU(t *testing.T, s interface {
	LoadUInt(uint) (uint64, error)
}, sz uint) uint64 {
	t.Helper()
	v, err := s.LoadUInt(sz)
	if err != nil {
		t.Fatalf("LoadUInt(%d): %v", sz, err)
	}
	return v
}

func mustCoins(t *testing.T, s interface {
	LoadBigCoins() (*big.Int, error)
}) *big.Int {
	t.Helper()
	v, err := s.LoadBigCoins()
	if err != nil {
		t.Fatalf("LoadBigCoins: %v", err)
	}
	return v
}

func mustAddr(t *testing.T, s interface {
	LoadAddr() (*address.Address, error)
}) *address.Address {
	t.Helper()
	a, err := s.LoadAddr()
	if err != nil {
		t.Fatalf("LoadAddr: %v", err)
	}
	return a
}

func mustBit(t *testing.T, s interface {
	LoadBoolBit() (bool, error)
}) bool {
	t.Helper()
	b, err := s.LoadBoolBit()
	if err != nil {
		t.Fatalf("LoadBoolBit: %v", err)
	}
	return b
}

func TestParseAnyAddrAcceptsRaw(t *testing.T) {
	raw := "0:3acc32e778090dbb527823b5b81be3e42ce72c8117ef9f0c5a5e103981343302"
	eq, err := FriendlyAddress(raw)
	if err != nil {
		t.Fatalf("FriendlyAddress(raw): %v", err)
	}
	if eq[:2] != "EQ" {
		t.Fatalf("want EQ form, got %q", eq)
	}

	back, err := RawAddress(eq)
	if err != nil || back != raw {
		t.Fatalf("round-trip: got %q err %v, want %q", back, err, raw)
	}
}
