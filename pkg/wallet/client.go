package wallet

import (
	"context"
	"fmt"
	"math/big"
	"strings"
	"sync"
	"time"

	"github.com/xssnick/tonutils-go/address"
	"github.com/xssnick/tonutils-go/liteclient"
	"github.com/xssnick/tonutils-go/tlb"
	"github.com/xssnick/tonutils-go/ton"
	tonwallet "github.com/xssnick/tonutils-go/ton/wallet"
)

const MainnetGlobalID int32 = -239

type Client struct {
	api     ton.APIClientWrapped
	wallet  *tonwallet.Wallet
	address *address.Address

	sendMu sync.Mutex
}

func NewClient(ctx context.Context, configPath string, stored *Stored) (*Client, error) {
	pool := liteclient.NewConnectionPool()
	if err := pool.AddConnectionsFromConfigFile(configPath); err != nil {
		return nil, fmt.Errorf("wallet: liteclient config %s: %w", configPath, err)
	}

	api := ton.NewAPIClient(pool, ton.ProofCheckPolicyFast).WithRetry()
	w, err := tonwallet.FromSeedWithOptions(api, stored.Mnemonic, tonwallet.ConfigV5R1Final{NetworkGlobalID: MainnetGlobalID})
	if err != nil {
		return nil, fmt.Errorf("wallet: derive V5R1 from stored seed: %w", err)
	}
	return &Client{
		api:     api,
		wallet:  w,
		address: w.WalletAddress(),
	}, nil
}

func (c *Client) Address() *address.Address { return c.address }

func (c *Client) AddressString() string { return c.address.Bounce(true).String() }

func (c *Client) AddressStringNonBounceable() string { return c.address.Bounce(false).String() }

func (c *Client) GetBalance(ctx context.Context) (*big.Int, error) {
	mc, err := c.api.CurrentMasterchainInfo(ctx)
	if err != nil {
		return nil, fmt.Errorf("wallet: masterchain: %w", err)
	}
	acc, err := c.api.GetAccount(ctx, mc, c.address)
	if err != nil {
		return nil, fmt.Errorf("wallet: get account: %w", err)
	}
	if acc == nil || acc.State == nil {
		return big.NewInt(0), nil
	}
	return acc.State.Balance.Nano(), nil
}

type SendResult struct {
	To     string
	Amount string
}

func (c *Client) Send(ctx context.Context, to *address.Address, amount *big.Int, comment string) (*SendResult, error) {
	c.sendMu.Lock()
	defer c.sendMu.Unlock()

	coins, err := tlb.FromNano(amount, 9)
	if err != nil {
		return nil, fmt.Errorf("wallet: amount: %w", err)
	}

	mc, err := c.api.CurrentMasterchainInfo(ctx)
	if err != nil {
		return nil, fmt.Errorf("wallet: transfer: masterchain: %w", err)
	}
	msg, err := BuildTransferMessage(
		ctx,
		c.api.WaitForBlock(mc.SeqNo),
		mc,
		c.wallet,
		to,
		coins,
		comment,
	)
	if err != nil {
		return nil, err
	}
	if _, _, err := c.wallet.SendWaitTransaction(ctx, msg); err != nil {
		return nil, fmt.Errorf("wallet: transfer: %w", err)
	}

	humanAmount := strings.TrimRight(strings.TrimRight(coins.String(), "0"), ".")
	if humanAmount == "" {
		humanAmount = "0"
	}
	return &SendResult{
		To:     to.String(),
		Amount: humanAmount,
	}, nil
}

func (c *Client) Healthcheck(ctx context.Context) error {
	hctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	_, err := c.api.CurrentMasterchainInfo(hctx)
	return err
}
