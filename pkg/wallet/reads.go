package wallet

import (
	"context"
	"encoding/hex"
	"fmt"
	"math/big"
	"strings"

	"github.com/xssnick/tonutils-go/address"
	"github.com/xssnick/tonutils-go/tlb"
	"github.com/xssnick/tonutils-go/ton/jetton"
)

type JettonMeta struct {
	TotalSupplyRaw string
	Mintable       bool
	AdminAddress   string
}

type JettonHolding struct {
	JettonWallet string
	BalanceRaw   string
}

type JettonSendResult struct {
	JettonWallet string
	To           string
	TxHash       string
}

type TxRecord struct {
	Hash         string
	LT           uint64
	Time         int64
	Direction    string
	Counterparty string
	ValueNano    string
	Comment      string
}

func (c *Client) JettonData(ctx context.Context, master string) (*JettonMeta, error) {
	mAddr, err := address.ParseAddr(strings.TrimSpace(master))
	if err != nil {
		return nil, fmt.Errorf("bad master address %q: %w", master, err)
	}
	d, err := jetton.NewJettonMasterClient(c.api, mAddr).GetJettonData(ctx)
	if err != nil {
		return nil, fmt.Errorf("get_jetton_data: %w", err)
	}
	admin := ""
	if d.AdminAddr != nil && !d.AdminAddr.IsAddrNone() {
		admin = d.AdminAddr.String()
	}
	return &JettonMeta{
		TotalSupplyRaw: d.TotalSupply.String(),
		Mintable:       d.Mintable,
		AdminAddress:   admin,
	}, nil
}

func (c *Client) JettonBalanceOf(ctx context.Context, master string) (*JettonHolding, error) {
	mAddr, err := address.ParseAddr(strings.TrimSpace(master))
	if err != nil {
		return nil, fmt.Errorf("bad master address %q: %w", master, err)
	}
	jw, err := jetton.NewJettonMasterClient(c.api, mAddr).GetJettonWallet(ctx, c.address)
	if err != nil {
		return nil, fmt.Errorf("resolve jetton wallet: %w", err)
	}
	holding := &JettonHolding{JettonWallet: jw.Address().String(), BalanceRaw: "0"}
	bal, err := jw.GetBalance(ctx)
	if err != nil {

		return holding, nil
	}
	holding.BalanceRaw = bal.String()
	return holding, nil
}

func (c *Client) SendJetton(ctx context.Context, master, to string, rawUnits *big.Int) (*JettonSendResult, error) {
	if rawUnits == nil || rawUnits.Sign() <= 0 {
		return nil, fmt.Errorf("amount must be > 0")
	}
	mAddr, err := address.ParseAddr(strings.TrimSpace(master))
	if err != nil {
		return nil, fmt.Errorf("bad master address %q: %w", master, err)
	}
	tAddr, err := address.ParseAddr(strings.TrimSpace(to))
	if err != nil {
		return nil, fmt.Errorf("bad destination address %q: %w", to, err)
	}

	jw, err := jetton.NewJettonMasterClient(c.api, mAddr).GetJettonWallet(ctx, c.address)
	if err != nil {
		return nil, fmt.Errorf("resolve jetton wallet: %w", err)
	}

	amountCoins, err := tlb.FromNano(rawUnits, 0)
	if err != nil {
		return nil, fmt.Errorf("amount: %w", err)
	}

	payload, err := jetton.BuildTransferPayload(tAddr, c.address, amountCoins, tlb.MustFromTON("0"), nil, nil)
	if err != nil {
		return nil, fmt.Errorf("build transfer: %w", err)
	}

	hash, err := c.SendRaw(ctx, []OutMessage{{
		To:         jw.Address().String(),
		AmountNano: "50000000",
		PayloadHex: hex.EncodeToString(payload.ToBOC()),
	}})
	if err != nil {
		return nil, err
	}
	return &JettonSendResult{
		JettonWallet: jw.Address().String(),
		To:           tAddr.String(),
		TxHash:       hash,
	}, nil
}

func (c *Client) ListRecentTransactions(ctx context.Context, limit uint32) ([]TxRecord, error) {
	if limit == 0 || limit > 50 {
		limit = 10
	}
	mc, err := c.api.CurrentMasterchainInfo(ctx)
	if err != nil {
		return nil, fmt.Errorf("masterchain: %w", err)
	}
	acc, err := c.api.GetAccount(ctx, mc, c.address)
	if err != nil {
		return nil, fmt.Errorf("get account: %w", err)
	}
	if acc == nil || acc.LastTxLT == 0 {
		return nil, nil
	}
	txs, err := c.api.ListTransactions(ctx, c.address, limit, acc.LastTxLT, acc.LastTxHash)
	if err != nil {
		return nil, fmt.Errorf("list transactions: %w", err)
	}

	recs := make([]TxRecord, 0, len(txs))
	for i := len(txs) - 1; i >= 0; i-- {
		t := txs[i]
		rec := TxRecord{Hash: hex.EncodeToString(t.Hash), LT: t.LT, Time: int64(t.Now)}

		var inVal *big.Int
		if t.IO.In != nil && t.IO.In.MsgType == tlb.MsgTypeInternal {
			im := t.IO.In.AsInternal()
			inVal = im.Amount.Nano()
			rec.Comment = im.Comment()
			if im.SrcAddr != nil && !im.SrcAddr.IsAddrNone() {
				rec.Counterparty = im.SrcAddr.String()
			}
		}

		outVal := big.NewInt(0)
		if t.IO.Out != nil {
			outs, _ := t.IO.Out.ToSlice()
			for j := range outs {
				if outs[j].MsgType != tlb.MsgTypeInternal {
					continue
				}
				m := outs[j].AsInternal()
				outVal.Add(outVal, m.Amount.Nano())
				if m.DstAddr != nil && !m.DstAddr.IsAddrNone() {
					rec.Counterparty = m.DstAddr.String()
				}
				if rec.Comment == "" {
					rec.Comment = m.Comment()
				}
			}
		}

		switch {
		case outVal.Sign() > 0:
			rec.Direction, rec.ValueNano = "out", outVal.String()
		case inVal != nil && inVal.Sign() > 0:
			rec.Direction, rec.ValueNano = "in", inVal.String()
		default:
			rec.Direction, rec.ValueNano = "other", "0"
		}
		recs = append(recs, rec)
	}
	return recs, nil
}
