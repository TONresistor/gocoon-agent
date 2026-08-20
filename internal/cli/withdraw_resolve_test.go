package cli

import (
	"context"
	"strings"
	"testing"

	"github.com/xssnick/tonutils-go/address"
)

func TestShortAddr(t *testing.T) {
	cases := []struct {
		in, want string
	}{
		{"UQAaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", "UQAaaaaa…aaaaaa"},
		{"short", "short"},
		{"exactly_18_chars__", "exactly_18_chars__"},
	}
	for _, c := range cases {
		t.Run(c.in, func(t *testing.T) {
			got := shortAddr(c.in)
			if got != c.want {
				t.Errorf("shortAddr(%q) = %q, want %q", c.in, got, c.want)
			}
		})
	}
}

func TestNormalizeRawAddr_AlreadyRaw(t *testing.T) {

	in := "0:DEADBEEFDEADBEEFDEADBEEFDEADBEEFDEADBEEFDEADBEEFDEADBEEFDEADBEEF"
	got := normalizeRawAddr(in)
	if got != strings.ToLower(in) {
		t.Errorf("got %q, want %q", got, strings.ToLower(in))
	}
}

func TestNormalizeRawAddr_BounceableRoundtripsToRaw(t *testing.T) {

	eq := "EQDrjaLahLkMB-hMCmkzOyBuHJ139ZUYmPHu6RRBKnbdLIYI"
	got := normalizeRawAddr(eq)
	if !strings.HasPrefix(got, "0:") {
		t.Errorf("expected 0:hex prefix, got %q", got)
	}
	if got != strings.ToLower(got) {
		t.Errorf("must be lowercase, got %q", got)
	}
}

func TestNormalizeRawAddr_RoundtripWithRawForm(t *testing.T) {

	eq := "EQDrjaLahLkMB-hMCmkzOyBuHJ139ZUYmPHu6RRBKnbdLIYI"
	raw := normalizeRawAddr(eq)

	if normalizeRawAddr(raw) != raw {
		t.Errorf("raw form should round-trip:\n  raw          → %q\n  re-normalize → %q",
			raw, normalizeRawAddr(raw))
	}
}

func TestNormalizeRawAddr_GarbageFallsBackToLower(t *testing.T) {

	got := normalizeRawAddr("NOT-AN-ADDRESS-AT-ALL")
	if got != "not-an-address-at-all" {
		t.Errorf("garbage should lowercase-fallback, got %q", got)
	}
}

func TestResolveTONDest_BounceableAddress(t *testing.T) {
	addr, label, err := resolveTONDest(context.Background(),
		"EQDrjaLahLkMB-hMCmkzOyBuHJ139ZUYmPHu6RRBKnbdLIYI")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if addr == nil {
		t.Fatal("addr should be non-nil")
	}
	if label != "EQDrjaLahLkMB-hMCmkzOyBuHJ139ZUYmPHu6RRBKnbdLIYI" {
		t.Errorf("label mismatch: %q", label)
	}
}

func TestResolveTONDest_EmptyIsError(t *testing.T) {
	_, _, err := resolveTONDest(context.Background(), "   ")
	if err == nil {
		t.Fatal("empty destination should error")
	}
	if !strings.Contains(err.Error(), "empty destination") {
		t.Errorf("error mismatch: %v", err)
	}
}

func TestResolveTONDest_GarbageRejected(t *testing.T) {
	_, _, err := resolveTONDest(context.Background(), "not-an-address")
	if err == nil {
		t.Fatal("garbage destination should error")
	}
	if !strings.Contains(err.Error(), "not a TON address") {
		t.Errorf("error mismatch: %v", err)
	}
}

func TestResolveTONDestRejectsTestnetAddress(t *testing.T) {
	testnet := address.MustParseAddr(
		"EQDrjaLahLkMB-hMCmkzOyBuHJ139ZUYmPHu6RRBKnbdLIYI",
	).Testnet(true).String()

	_, _, err := resolveTONDest(context.Background(), testnet)
	if err == nil {
		t.Fatal("expected testnet address error")
	}
	if !strings.Contains(err.Error(), "testnet") {
		t.Fatalf("error = %v, want testnet rejection", err)
	}
}
