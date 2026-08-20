package wallet

import (
	"context"
	"fmt"
	"strings"

	"github.com/xssnick/tonutils-go/address"
)

type AddressInfo struct {
	Bounceable    string
	NonBounceable string
	BalanceNano   string
	Status        string
	IsActive      bool
	HasCode       bool
}

func (c *Client) AddressInfo(ctx context.Context, addr string) (*AddressInfo, error) {
	a, err := address.ParseAddr(strings.TrimSpace(addr))
	if err != nil {
		return nil, fmt.Errorf("bad address %q: %w", addr, err)
	}
	mc, err := c.api.CurrentMasterchainInfo(ctx)
	if err != nil {
		return nil, fmt.Errorf("masterchain: %w", err)
	}
	acc, err := c.api.GetAccount(ctx, mc, a)
	if err != nil {
		return nil, fmt.Errorf("get account: %w", err)
	}

	info := &AddressInfo{
		Bounceable:    a.Bounce(true).String(),
		NonBounceable: a.Bounce(false).String(),
		BalanceNano:   "0",
		Status:        "nonexist",
	}
	if acc == nil {
		return info, nil
	}
	info.IsActive = acc.IsActive
	info.HasCode = acc.Code != nil
	if acc.State != nil {
		info.BalanceNano = acc.State.Balance.Nano().String()
		if s := string(acc.State.Status); s != "" {

			info.Status = strings.ReplaceAll(strings.ToLower(s), "_", "")
		}
	}
	return info, nil
}
