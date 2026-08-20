package wallet

import (
	"context"
	"fmt"

	"github.com/xssnick/tonutils-go/address"
	"github.com/xssnick/tonutils-go/tlb"
	"github.com/xssnick/tonutils-go/ton"
	tonwallet "github.com/xssnick/tonutils-go/ton/wallet"
)

// TransferAccountReader is the minimum on-chain account API needed to choose
// the bounce flag for a native transfer.
type TransferAccountReader interface {
	GetAccount(context.Context, *ton.BlockIDExt, *address.Address) (*tlb.Account, error)
}

// BuildTransferMessage applies TON's destination-state and user-friendly
// address rules before building a native transfer message.
func BuildTransferMessage(
	ctx context.Context,
	api TransferAccountReader,
	block *ton.BlockIDExt,
	w *tonwallet.Wallet,
	dest *address.Address,
	amount tlb.Coins,
	comment string,
) (*tonwallet.Message, error) {
	if block == nil {
		return nil, fmt.Errorf("wallet: transfer: missing reference block")
	}
	if w == nil {
		return nil, fmt.Errorf("wallet: transfer: missing sender wallet")
	}
	if dest == nil {
		return nil, fmt.Errorf("wallet: transfer: missing destination")
	}
	if dest.IsTestnetOnly() {
		return nil, fmt.Errorf("wallet: transfer: testnet destination is not valid on mainnet")
	}

	acc, err := api.GetAccount(ctx, block, dest)
	if err != nil {
		return nil, fmt.Errorf("wallet: transfer: destination state: %w", err)
	}
	if acc == nil {
		return nil, fmt.Errorf("wallet: transfer: destination state is missing")
	}

	bounce := false
	switch {
	case !acc.IsActive && acc.State == nil:
		// tonutils-go represents a non-existing account this way.
	case acc.State == nil:
		return nil, fmt.Errorf("wallet: transfer: destination account state is missing")
	case acc.State.Status == tlb.AccountStatusNonExist,
		acc.State.Status == tlb.AccountStatusUninit:
	case acc.State.Status == tlb.AccountStatusActive,
		acc.State.Status == tlb.AccountStatusFrozen:
		bounce = dest.IsBounceable()
	default:
		return nil, fmt.Errorf("wallet: transfer: unsupported destination status %q", acc.State.Status)
	}

	msg, err := w.BuildTransfer(dest, amount, bounce, comment)
	if err != nil {
		return nil, fmt.Errorf("wallet: transfer: build message: %w", err)
	}
	return msg, nil
}
