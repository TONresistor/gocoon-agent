package tools

import (
	"context"
	"encoding/json"
	"errors"
	"math/big"
	"strings"
	"testing"

	"github.com/xssnick/tonutils-go/address"

	"github.com/TONresistor/gocoon-agent/pkg/wallet"
)

type fakeWallet struct {
	addr    string
	balance *big.Int
	balErr  error
	send    func(to *address.Address, amount *big.Int, comment string) (*wallet.SendResult, error)
}

func (f *fakeWallet) AddressString() string              { return f.addr }
func (f *fakeWallet) AddressStringNonBounceable() string { return f.addr }
func (f *fakeWallet) GetBalance(ctx context.Context) (*big.Int, error) {
	return f.balance, f.balErr
}
func (f *fakeWallet) Send(ctx context.Context, to *address.Address, amount *big.Int, comment string) (*wallet.SendResult, error) {
	return f.send(to, amount, comment)
}

func TestTONGetAddress(t *testing.T) {
	w := &fakeWallet{addr: "EQTest"}
	got, err := NewTONGetAddress(w).Execute(context.Background(), nil)
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	if !strings.Contains(got, `"bounceable_address":"EQTest"`) ||
		!strings.Contains(got, `"non_bounceable_address":"EQTest"`) {
		t.Errorf("unexpected: %s", got)
	}
}

func TestTONGetBalance(t *testing.T) {
	w := &fakeWallet{addr: "EQTest", balance: big.NewInt(1_500_000_000)}
	got, err := NewTONGetBalance(w).Execute(context.Background(), nil)
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	if !strings.Contains(got, `"balance_ton":"1.5"`) {
		t.Errorf("balance_ton missing/wrong: %s", got)
	}
	if !strings.Contains(got, `"balance_nano":"1500000000"`) {
		t.Errorf("balance_nano wrong: %s", got)
	}
}

func TestTONGetBalance_Error(t *testing.T) {
	w := &fakeWallet{balErr: errors.New("boom")}
	_, err := NewTONGetBalance(w).Execute(context.Background(), nil)
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestTONSend_HappyPath(t *testing.T) {
	var captured *big.Int
	w := &fakeWallet{
		send: func(to *address.Address, amount *big.Int, comment string) (*wallet.SendResult, error) {
			captured = amount
			return &wallet.SendResult{To: to.String(), Amount: "1.5"}, nil
		},
	}
	args := json.RawMessage(`{"to":"EQDesM0pXQsYnptZ3qiDBcawAWoXMKK0qF7EJ0ZMEd3iCzVp","amount":"1.5","comment":"hi"}`)
	got, err := NewTONSend(w).Execute(context.Background(), args)
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	if !strings.Contains(got, `"sent":true`) {
		t.Errorf("missing sent=true: %s", got)
	}
	if captured.String() != "1500000000" {
		t.Errorf("amount nano mismatch: %s", captured.String())
	}
}

func TestTONSend_RejectsBadAddress(t *testing.T) {
	w := &fakeWallet{send: func(*address.Address, *big.Int, string) (*wallet.SendResult, error) {
		t.Fatal("send must not be called when address is invalid")
		return nil, nil
	}}
	args := json.RawMessage(`{"to":"not-a-ton-address","amount":"1"}`)
	_, err := NewTONSend(w).Execute(context.Background(), args)
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestTONSend_RejectsZeroAndNegative(t *testing.T) {
	w := &fakeWallet{send: func(*address.Address, *big.Int, string) (*wallet.SendResult, error) {
		t.Fatal("send must not be called")
		return nil, nil
	}}
	for _, amt := range []string{"0", "0.0", "-1", "  "} {
		args := json.RawMessage(`{"to":"EQDesM0pXQsYnptZ3qiDBcawAWoXMKK0qF7EJ0ZMEd3iCzVp","amount":"` + amt + `"}`)
		if _, err := NewTONSend(w).Execute(context.Background(), args); err == nil {
			t.Errorf("expected error for amount %q", amt)
		}
	}
}

func TestParseTONAmount(t *testing.T) {
	cases := []struct {
		in      string
		wantNan string
		wantErr bool
	}{
		{"1", "1000000000", false},
		{"1.5", "1500000000", false},
		{"0.000000001", "1", false},
		{"0.0000000001", "", true},
		{"abc", "", true},
		{"", "", true},
	}
	for _, c := range cases {
		got, err := parseTONAmount(c.in)
		if c.wantErr {
			if err == nil {
				t.Errorf("%q: expected error, got %s", c.in, got.String())
			}
			continue
		}
		if err != nil {
			t.Errorf("%q: unexpected error: %v", c.in, err)
			continue
		}
		if got.String() != c.wantNan {
			t.Errorf("%q: got %s, want %s", c.in, got.String(), c.wantNan)
		}
	}
}

func TestFormatNanoTON(t *testing.T) {
	cases := map[string]string{
		"0":           "0",
		"1":           "0.000000001",
		"1500000000":  "1.5",
		"1234567890":  "1.23456789",
		"21000000000": "21",
	}
	for nano, want := range cases {
		n, _ := new(big.Int).SetString(nano, 10)
		if got := formatNanoTON(n); got != want {
			t.Errorf("formatNanoTON(%s) = %q, want %q", nano, got, want)
		}
	}
}
