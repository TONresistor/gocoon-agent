package wallet

import (
	"context"
	"encoding/hex"
	"fmt"
	"math/big"
	"strings"
	"time"

	"github.com/xssnick/tonutils-go/address"
	"github.com/xssnick/tonutils-go/ton"
	"github.com/xssnick/tonutils-go/ton/jetton"
	"github.com/xssnick/tonutils-go/tvm/cell"
)

const (
	uranusMemeFactory = "EQAmkd4Pd_xgUW4b9MLrygf0SOfR2EUVa_iCtVWGnYB2hItG"

	opUranusDeployMeme      = 0x6ff416dc
	opUranusBuy             = 0x94826557
	opUranusSellTokens      = 0xb7459e2c
	opUranusClaimCreatorFee = 0xad7269a8
)

const (
	uranusBuyGasNano    int64 = 150_000_000
	uranusSellGasNano   int64 = 200_000_000
	uranusDeployGasNano int64 = 400_000_000
	uranusClaimGasNano  int64 = 100_000_000
)

func UranusErrorMessage(code int64) string {
	switch code {
	case 20:
		return "bonding curve parameters malformed"
	case 21:
		return "slippage exceeded (price moved; the trade would give less than the minimum)"
	case 22:
		return "that launch preset does not exist"
	case 23:
		return "not enough TON attached for the operation"
	case 24:
		return "token already initialized"
	case 25:
		return "not authorized (only the creator can do this)"
	case 26:
		return "initial buy exceeds the allowed limit"
	case 27:
		return "balance exceeded (you don't hold that many tokens)"
	case 28:
		return "token not initialized yet"
	case 29:
		return "token has already graduated: trade it on the DeDust pool, not the bonding curve"
	case 30:
		return "cross-workchain transfers are not supported"
	case 31:
		return "invalid address"
	case 34:
		return "that fee preset does not exist"
	case 35:
		return "that total-supply preset does not exist"
	case 36:
		return "raising-funds amount is out of the allowed range (800 - 1,000,000 TON)"
	case 37:
		return "partner fee out of range"
	case 38:
		return "on-sell supply percent out of range (60-80%)"
	case 39:
		return "pool partner fee out of range"
	default:
		return ""
	}
}

func (c *Client) MemeBalanceRaw(ctx context.Context, meme string) (*big.Int, error) {
	m, err := parseAnyAddr(meme)
	if err != nil {
		return nil, fmt.Errorf("bad meme address %q: %w", meme, err)
	}
	jw, err := jetton.NewJettonMasterClient(c.api, m).GetJettonWallet(ctx, c.address)
	if err != nil {
		return nil, fmt.Errorf("resolve meme wallet: %w", err)
	}
	bal, err := jw.GetBalance(ctx)
	if err != nil {
		return big.NewInt(0), nil
	}
	return bal, nil
}

func (c *Client) WaitMemeBalanceChange(ctx context.Context, meme string, before *big.Int, wantIncrease bool) (bool, *big.Int) {
	latest := before
	for i := 0; i < 4; i++ {
		select {
		case <-ctx.Done():
			return directionMet(before, latest, wantIncrease), latest
		case <-time.After(3 * time.Second):
		}
		cur, err := c.MemeBalanceRaw(ctx, meme)
		if err != nil {
			continue
		}
		latest = cur

		if wantIncrease && cur.Cmp(before) > 0 {
			return true, cur
		}
	}
	return directionMet(before, latest, wantIncrease), latest
}

func directionMet(before, latest *big.Int, wantIncrease bool) bool {
	if wantIncrease {
		return latest.Cmp(before) > 0
	}
	return latest.Cmp(before) < 0
}

type UranusMemeInfo struct {
	Meme             string
	Initialized      bool
	Migrated         bool
	Graduated        bool
	TradeFeeBps      string
	CreatorFeeNano   string
	RaisedFundsNano  string
	TargetFundsNano  string
	MigrationFeeNano string
	MaxSupplyRaw     string
	CurrentSupplyRaw string
}

func (c *Client) UranusMemeInfo(ctx context.Context, meme string) (*UranusMemeInfo, error) {
	mAddr, err := parseAnyAddr(meme)
	if err != nil {
		return nil, fmt.Errorf("bad meme address %q: %w", meme, err)
	}
	mc, err := c.api.CurrentMasterchainInfo(ctx)
	if err != nil {
		return nil, fmt.Errorf("masterchain: %w", err)
	}

	md, err := c.api.RunGetMethod(ctx, mc, mAddr, "get_meme_data")
	if err != nil {
		return nil, fmt.Errorf("get_meme_data: %w", err)
	}

	initialized, err := resInt(md, 0)
	if err != nil {
		return nil, err
	}
	migrated, err := resInt(md, 1)
	if err != nil {
		return nil, err
	}
	creatorFee, err := resInt(md, 4)
	if err != nil {
		return nil, err
	}
	graduated, err := resInt(md, 6)
	if err != nil {
		return nil, err
	}
	tradeFeeBps, err := resInt(md, 10)
	if err != nil {
		return nil, err
	}
	raised, err := resInt(md, 11)
	if err != nil {
		return nil, err
	}
	curSupply, err := resInt(md, 12)
	if err != nil {
		return nil, err
	}

	bc, err := c.api.RunGetMethod(ctx, mc, mAddr, "get_bonding_curve_data")
	if err != nil {
		return nil, fmt.Errorf("get_bonding_curve_data: %w", err)
	}

	maxSupply, err := resInt(bc, 1)
	if err != nil {
		return nil, err
	}
	target, err := resInt(bc, 5)
	if err != nil {
		return nil, err
	}
	migrationFee, err := resInt(bc, 6)
	if err != nil {
		return nil, err
	}

	return &UranusMemeInfo{
		Meme:             mAddr.String(),
		Initialized:      initialized.Sign() != 0,
		Migrated:         migrated.Sign() != 0,
		Graduated:        graduated.Sign() != 0,
		TradeFeeBps:      tradeFeeBps.String(),
		CreatorFeeNano:   creatorFee.String(),
		RaisedFundsNano:  raised.String(),
		TargetFundsNano:  target.String(),
		MigrationFeeNano: migrationFee.String(),
		MaxSupplyRaw:     maxSupply.String(),
		CurrentSupplyRaw: curSupply.String(),
	}, nil
}

func (c *Client) UranusBuy(ctx context.Context, meme string, amountNano, minOutUnits *big.Int) (string, error) {
	if amountNano == nil || amountNano.Sign() <= 0 {
		return "", fmt.Errorf("amount must be > 0")
	}
	if minOutUnits == nil || minOutUnits.Sign() < 0 {
		return "", fmt.Errorf("min_out must be >= 0")
	}
	mAddr, err := parseAnyAddr(meme)
	if err != nil {
		return "", fmt.Errorf("bad meme address %q: %w", meme, err)
	}
	body := buildUranusBuyBody(c.address, amountNano, minOutUnits)

	value := new(big.Int).Add(amountNano, big.NewInt(uranusBuyGasNano))
	return c.SendRaw(ctx, []OutMessage{{
		To:         mAddr.String(),
		AmountNano: value.String(),
		PayloadHex: hex.EncodeToString(body.ToBOC()),
	}})
}

func (c *Client) UranusSell(ctx context.Context, meme string, amountUnits, minOutNano *big.Int) (string, error) {
	if amountUnits == nil || amountUnits.Sign() <= 0 {
		return "", fmt.Errorf("amount must be > 0")
	}
	if minOutNano == nil || minOutNano.Sign() < 0 {
		return "", fmt.Errorf("min_out must be >= 0")
	}
	mAddr, err := parseAnyAddr(meme)
	if err != nil {
		return "", fmt.Errorf("bad meme address %q: %w", meme, err)
	}
	jw, err := jetton.NewJettonMasterClient(c.api, mAddr).GetJettonWallet(ctx, c.address)
	if err != nil {
		return "", fmt.Errorf("resolve meme wallet: %w", err)
	}
	body := buildUranusSellBody(c.address, amountUnits, minOutNano)

	return c.SendRaw(ctx, []OutMessage{{
		To:         jw.Address().String(),
		AmountNano: big.NewInt(uranusSellGasNano).String(),
		PayloadHex: hex.EncodeToString(body.ToBOC()),
	}})
}

func (c *Client) UranusDeploy(ctx context.Context, presetID uint64, metadataURI string, initialBuyNano *big.Int) (string, error) {
	if strings.TrimSpace(metadataURI) == "" {
		return "", fmt.Errorf("metadata_uri is required")
	}
	if initialBuyNano == nil {
		initialBuyNano = big.NewInt(0)
	}
	if initialBuyNano.Sign() < 0 {
		return "", fmt.Errorf("initial_buy must be >= 0")
	}
	factory, err := address.ParseAddr(uranusMemeFactory)
	if err != nil {
		return "", fmt.Errorf("factory address: %w", err)
	}
	body := buildUranusDeployBody(presetID, strings.TrimSpace(metadataURI), initialBuyNano)

	value := new(big.Int).Add(initialBuyNano, big.NewInt(uranusDeployGasNano))
	return c.SendRaw(ctx, []OutMessage{{
		To:         factory.String(),
		AmountNano: value.String(),
		PayloadHex: hex.EncodeToString(body.ToBOC()),
	}})
}

func (c *Client) UranusClaimCreatorFee(ctx context.Context, meme string) (string, error) {
	mAddr, err := parseAnyAddr(meme)
	if err != nil {
		return "", fmt.Errorf("bad meme address %q: %w", meme, err)
	}
	body := buildUranusClaimCreatorFeeBody(c.address, c.address)

	return c.SendRaw(ctx, []OutMessage{{
		To:         mAddr.String(),
		AmountNano: big.NewInt(uranusClaimGasNano).String(),
		PayloadHex: hex.EncodeToString(body.ToBOC()),
	}})
}

func buildUranusBuyBody(excessesTo *address.Address, amountNano, minOut *big.Int) *cell.Cell {
	return cell.BeginCell().
		MustStoreUInt(opUranusBuy, 32).
		MustStoreUInt(0, 64).
		MustStoreBigCoins(amountNano).
		MustStoreBigCoins(minOut).
		MustStoreAddr(excessesTo).
		MustStoreBoolBit(false).
		MustStoreBoolBit(false).
		EndCell()
}

func buildUranusSellBody(excessesTo *address.Address, amountUnits, minOutNano *big.Int) *cell.Cell {
	return cell.BeginCell().
		MustStoreUInt(opUranusSellTokens, 32).
		MustStoreUInt(0, 64).
		MustStoreBigCoins(amountUnits).
		MustStoreBigCoins(minOutNano).
		MustStoreAddr(excessesTo).
		MustStoreBoolBit(false).
		MustStoreBoolBit(false).
		EndCell()
}

func buildUranusDeployBody(presetID uint64, metadataURI string, initialBuy *big.Int) *cell.Cell {
	return cell.BeginCell().
		MustStoreUInt(opUranusDeployMeme, 32).
		MustStoreUInt(0, 64).
		MustStoreUInt(presetID, 4).
		MustStoreRef(cell.BeginCell().MustStoreStringSnake(metadataURI).EndCell()).
		MustStoreBigCoins(initialBuy).
		MustStoreBoolBit(false).
		MustStoreBoolBit(false).
		EndCell()
}

func buildUranusClaimCreatorFeeBody(to, excessesTo *address.Address) *cell.Cell {
	return cell.BeginCell().
		MustStoreUInt(opUranusClaimCreatorFee, 32).
		MustStoreUInt(0, 64).
		MustStoreAddr(to).
		MustStoreAddr(excessesTo).
		EndCell()
}

func parseAnyAddr(s string) (*address.Address, error) {
	s = strings.TrimSpace(s)
	if a, err := address.ParseAddr(s); err == nil {
		return a, nil
	}
	if a, err := address.ParseRawAddr(s); err == nil {
		return a, nil
	}
	return nil, fmt.Errorf("bad address %q (want EQ.../UQ... or 0:hex)", s)
}

func FriendlyAddress(s string) (string, error) {
	a, err := parseAnyAddr(s)
	if err != nil {
		return "", err
	}
	return a.Bounce(true).String(), nil
}

func RawAddress(s string) (string, error) {
	a, err := parseAnyAddr(s)
	if err != nil {
		return "", err
	}
	return a.StringRaw(), nil
}

func resInt(res *ton.ExecutionResult, i uint) (*big.Int, error) {
	v, err := res.Int(i)
	if err != nil {
		return nil, fmt.Errorf("get-method result[%d]: %w", i, err)
	}
	return v, nil
}
