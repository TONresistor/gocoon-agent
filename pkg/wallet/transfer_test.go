package wallet

import (
	"context"
	"errors"
	"testing"

	"github.com/xssnick/tonutils-go/address"
	"github.com/xssnick/tonutils-go/tlb"
	"github.com/xssnick/tonutils-go/ton"
	tonwallet "github.com/xssnick/tonutils-go/ton/wallet"
)

type fakeTransferAccountReader struct {
	account *tlb.Account
	err     error
	calls   int
}

func (f *fakeTransferAccountReader) GetAccount(
	context.Context,
	*ton.BlockIDExt,
	*address.Address,
) (*tlb.Account, error) {
	f.calls++
	return f.account, f.err
}

func transferAccount(status tlb.AccountStatus) *tlb.Account {
	return &tlb.Account{
		IsActive: true,
		State: &tlb.AccountState{
			AccountStorage: tlb.AccountStorage{Status: status},
		},
	}
}

func TestBuildTransferMessageSelectsBounceFromAddressAndAccountState(t *testing.T) {
	eq := address.MustParseAddr("EQDrjaLahLkMB-hMCmkzOyBuHJ139ZUYmPHu6RRBKnbdLIYI")
	uq := eq.Bounce(false)
	block := &ton.BlockIDExt{SeqNo: 1}

	tests := []struct {
		name       string
		dest       *address.Address
		account    *tlb.Account
		wantBounce bool
	}{
		{name: "active EQ", dest: eq, account: transferAccount(tlb.AccountStatusActive), wantBounce: true},
		{name: "active UQ", dest: uq, account: transferAccount(tlb.AccountStatusActive), wantBounce: false},
		{name: "frozen EQ", dest: eq, account: transferAccount(tlb.AccountStatusFrozen), wantBounce: true},
		{name: "frozen UQ", dest: uq, account: transferAccount(tlb.AccountStatusFrozen), wantBounce: false},
		{name: "uninit EQ", dest: eq, account: transferAccount(tlb.AccountStatusUninit), wantBounce: false},
		{name: "uninit UQ", dest: uq, account: transferAccount(tlb.AccountStatusUninit), wantBounce: false},
		{name: "nonexist EQ", dest: eq, account: &tlb.Account{IsActive: false}, wantBounce: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			reader := &fakeTransferAccountReader{account: tt.account}
			msg, err := BuildTransferMessage(
				context.Background(),
				reader,
				block,
				new(tonwallet.Wallet),
				tt.dest,
				tlb.MustFromTON("1"),
				"test",
			)
			if err != nil {
				t.Fatalf("BuildTransferMessage: %v", err)
			}
			if msg.InternalMessage.Bounce != tt.wantBounce {
				t.Fatalf("bounce = %v, want %v", msg.InternalMessage.Bounce, tt.wantBounce)
			}
			if reader.calls != 1 {
				t.Fatalf("GetAccount calls = %d, want 1", reader.calls)
			}
		})
	}
}

func TestBuildTransferMessageRejectsTestnetBeforeAccountLookup(t *testing.T) {
	dest := address.MustParseAddr("EQDrjaLahLkMB-hMCmkzOyBuHJ139ZUYmPHu6RRBKnbdLIYI").Testnet(true)
	reader := &fakeTransferAccountReader{account: transferAccount(tlb.AccountStatusActive)}

	_, err := BuildTransferMessage(
		context.Background(),
		reader,
		&ton.BlockIDExt{SeqNo: 1},
		new(tonwallet.Wallet),
		dest,
		tlb.MustFromTON("1"),
		"",
	)
	if err == nil {
		t.Fatal("expected testnet address error")
	}
	if reader.calls != 0 {
		t.Fatalf("GetAccount calls = %d, want 0", reader.calls)
	}
}

func TestBuildTransferMessageFailsClosedWhenStateIsUnavailable(t *testing.T) {
	dest := address.MustParseAddr("EQDrjaLahLkMB-hMCmkzOyBuHJ139ZUYmPHu6RRBKnbdLIYI")
	tests := []struct {
		name   string
		reader *fakeTransferAccountReader
	}{
		{name: "rpc error", reader: &fakeTransferAccountReader{err: errors.New("boom")}},
		{name: "nil account", reader: &fakeTransferAccountReader{}},
		{name: "missing state", reader: &fakeTransferAccountReader{account: &tlb.Account{IsActive: true}}},
		{name: "unknown status", reader: &fakeTransferAccountReader{account: transferAccount(tlb.AccountStatus("UNKNOWN"))}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := BuildTransferMessage(
				context.Background(),
				tt.reader,
				&ton.BlockIDExt{SeqNo: 1},
				new(tonwallet.Wallet),
				dest,
				tlb.MustFromTON("1"),
				"",
			)
			if err == nil {
				t.Fatal("expected error")
			}
		})
	}
}
