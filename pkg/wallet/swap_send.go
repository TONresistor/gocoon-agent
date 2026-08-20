package wallet

import (
	"context"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"math/big"
	"strings"

	"github.com/xssnick/tonutils-go/address"
	"github.com/xssnick/tonutils-go/tlb"
	tonwallet "github.com/xssnick/tonutils-go/ton/wallet"
	"github.com/xssnick/tonutils-go/tvm/cell"
)

type OutMessage struct {
	To           string
	AmountNano   string
	PayloadHex   string
	StateInitHex string
}

func (c *Client) SendRaw(ctx context.Context, msgs []OutMessage) (string, error) {
	if len(msgs) == 0 {
		return "", fmt.Errorf("wallet: SendRaw: no messages")
	}

	c.sendMu.Lock()
	defer c.sendMu.Unlock()

	out := make([]*tonwallet.Message, 0, len(msgs))
	for i, m := range msgs {
		to, err := address.ParseAddr(strings.TrimSpace(m.To))
		if err != nil {
			return "", fmt.Errorf("wallet: SendRaw: msg %d bad address %q: %w", i, m.To, err)
		}
		nano, ok := new(big.Int).SetString(strings.TrimSpace(m.AmountNano), 10)
		if !ok || nano.Sign() < 0 {
			return "", fmt.Errorf("wallet: SendRaw: msg %d bad amount %q", i, m.AmountNano)
		}
		coins, err := tlb.FromNano(nano, 9)
		if err != nil {
			return "", fmt.Errorf("wallet: SendRaw: msg %d amount: %w", i, err)
		}

		var body *cell.Cell
		if m.PayloadHex != "" {
			body, err = bocFromHex(m.PayloadHex)
			if err != nil {
				return "", fmt.Errorf("wallet: SendRaw: msg %d payload: %w", i, err)
			}
		}

		var si *tlb.StateInit
		if m.StateInitHex != "" {
			sc, err := bocFromHex(m.StateInitHex)
			if err != nil {
				return "", fmt.Errorf("wallet: SendRaw: msg %d stateinit: %w", i, err)
			}
			si = &tlb.StateInit{}
			if err := tlb.LoadFromCell(si, sc.BeginParse()); err != nil {
				return "", fmt.Errorf("wallet: SendRaw: msg %d stateinit parse: %w", i, err)
			}
		}

		out = append(out, &tonwallet.Message{

			Mode: tonwallet.PayGasSeparately + tonwallet.IgnoreErrors,
			InternalMessage: &tlb.InternalMessage{
				IHRDisabled: true,
				Bounce:      true,
				DstAddr:     to,
				Amount:      coins,
				Body:        body,
				StateInit:   si,
			},
		})
	}

	hash, err := c.wallet.SendManyWaitTxHash(ctx, out)
	if err != nil {
		return "", fmt.Errorf("wallet: SendRaw: send: %w", err)
	}
	return base64.StdEncoding.EncodeToString(hash), nil
}

func bocFromHex(s string) (*cell.Cell, error) {
	raw, err := hex.DecodeString(s)
	if err != nil {
		return nil, fmt.Errorf("hex: %w", err)
	}
	c, err := cell.FromBOC(raw)
	if err != nil {
		return nil, fmt.Errorf("boc: %w", err)
	}
	return c, nil
}
