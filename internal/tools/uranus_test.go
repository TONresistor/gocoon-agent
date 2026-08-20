package tools

import (
	"context"
	"encoding/json"
	"math/big"
	"testing"

	"github.com/TONresistor/gocoon-agent/pkg/wallet"
)

type fakeUranus struct {
	info *wallet.UranusMemeInfo

	buyMeme             string
	buyAmount, buyMin   *big.Int
	sellMeme            string
	sellAmount, sellMin *big.Int
	deployPreset        uint64
	deployURI           string
	deployInitial       *big.Int
	claimMeme           string
}

func (f *fakeUranus) UranusMemeInfo(_ context.Context, _ string) (*wallet.UranusMemeInfo, error) {
	return f.info, nil
}
func (f *fakeUranus) UranusBuy(_ context.Context, meme string, amount, min *big.Int) (string, error) {
	f.buyMeme, f.buyAmount, f.buyMin = meme, amount, min
	return "TXBUY", nil
}
func (f *fakeUranus) UranusSell(_ context.Context, meme string, amount, min *big.Int) (string, error) {
	f.sellMeme, f.sellAmount, f.sellMin = meme, amount, min
	return "TXSELL", nil
}
func (f *fakeUranus) UranusDeploy(_ context.Context, preset uint64, uri string, initial *big.Int) (string, error) {
	f.deployPreset, f.deployURI, f.deployInitial = preset, uri, initial
	return "TXDEPLOY", nil
}
func (f *fakeUranus) UranusClaimCreatorFee(_ context.Context, meme string) (string, error) {
	f.claimMeme = meme
	return "TXCLAIM", nil
}
func (f *fakeUranus) MemeBalanceRaw(_ context.Context, _ string) (*big.Int, error) {
	return big.NewInt(0), nil
}
func (f *fakeUranus) WaitMemeBalanceChange(_ context.Context, _ string, before *big.Int, _ bool) (bool, *big.Int) {
	return false, before
}

func runTool(t *testing.T, tool interface {
	Execute(context.Context, json.RawMessage) (string, error)
}, args string) map[string]any {
	t.Helper()
	out, err := tool.Execute(context.Background(), json.RawMessage(args))
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	var m map[string]any
	if err := json.Unmarshal([]byte(out), &m); err != nil {
		t.Fatalf("unmarshal result %q: %v", out, err)
	}
	return m
}

const testMemeAddr = "EQA6ivhIOBQJvqO1SY3IvutmluM1d817gZDeEjiaVNBLePd3"

func TestUranusBuyScalesAmounts(t *testing.T) {
	f := &fakeUranus{}
	runTool(t, NewUranusBuy(f, nil), `{"token":"`+testMemeAddr+`","amount":"5","min_out":"100"}`)
	if f.buyAmount.Cmp(big.NewInt(5_000_000_000)) != 0 {
		t.Fatalf("buy amount = %s, want 5e9", f.buyAmount)
	}
	if f.buyMin.Cmp(big.NewInt(100_000_000_000)) != 0 {
		t.Fatalf("buy min = %s, want 100e9", f.buyMin)
	}
}

func TestUranusBuyMinOutOptional(t *testing.T) {
	f := &fakeUranus{}
	runTool(t, NewUranusBuy(f, nil), `{"token":"`+testMemeAddr+`","amount":"1"}`)
	if f.buyMin.Sign() != 0 {
		t.Fatalf("buy min = %s, want 0 (market)", f.buyMin)
	}
}

func TestUranusBuyDecimalsOverride(t *testing.T) {
	f := &fakeUranus{}
	runTool(t, NewUranusBuy(f, nil), `{"token":"`+testMemeAddr+`","amount":"1","min_out":"1","decimals":6}`)
	if f.buyMin.Cmp(big.NewInt(1_000_000)) != 0 {
		t.Fatalf("buy min = %s, want 1e6", f.buyMin)
	}
}

func TestUranusBuyRequiresFields(t *testing.T) {
	f := &fakeUranus{}
	if _, err := NewUranusBuy(f, nil).Execute(context.Background(), json.RawMessage(`{"amount":"5"}`)); err == nil {
		t.Fatal("expected error when token missing")
	}
	if _, err := NewUranusBuy(f, nil).Execute(context.Background(), json.RawMessage(`{"token":"`+testMemeAddr+`"}`)); err == nil {
		t.Fatal("expected error when amount missing")
	}
}

func TestUranusSellScalesAmounts(t *testing.T) {
	f := &fakeUranus{}
	runTool(t, NewUranusSell(f, nil), `{"token":"`+testMemeAddr+`","amount":"100","min_out":"3"}`)
	if f.sellAmount.Cmp(big.NewInt(100_000_000_000)) != 0 {
		t.Fatalf("sell amount = %s, want 100e9", f.sellAmount)
	}
	if f.sellMin.Cmp(big.NewInt(3_000_000_000)) != 0 {
		t.Fatalf("sell min = %s, want 3e9", f.sellMin)
	}
}

func TestUranusDeployInitialBuyOptional(t *testing.T) {
	f := &fakeUranus{}
	runTool(t, NewUranusDeploy(f, nil, nil, nil), `{"preset_id":3,"metadata_uri":"https://m/x.json"}`)
	if f.deployPreset != 3 {
		t.Fatalf("preset = %d, want 3", f.deployPreset)
	}
	if f.deployInitial.Sign() != 0 {
		t.Fatalf("initial buy = %s, want 0", f.deployInitial)
	}

	f2 := &fakeUranus{}
	runTool(t, NewUranusDeploy(f2, nil, nil, nil), `{"preset_id":8,"metadata_uri":"https://m/x.json","initial_buy":"2"}`)
	if f2.deployInitial.Cmp(big.NewInt(2_000_000_000)) != 0 {
		t.Fatalf("initial buy = %s, want 2e9", f2.deployInitial)
	}
}

func TestUranusDeployValidatesPreset(t *testing.T) {
	f := &fakeUranus{}
	if _, err := NewUranusDeploy(f, nil, nil, nil).Execute(context.Background(), json.RawMessage(`{"preset_id":99,"metadata_uri":"x"}`)); err == nil {
		t.Fatal("expected error for out-of-range preset")
	}

	if _, err := NewUranusDeploy(f, nil, nil, nil).Execute(context.Background(), json.RawMessage(`{"preset_id":3}`)); err == nil {
		t.Fatal("expected error when neither metadata_uri nor hosting is available")
	}
}

type fakePinner struct {
	files    int
	lastJSON any
}

func (p *fakePinner) Configured() bool { return true }
func (p *fakePinner) PinFile(_ context.Context, _ string, _ []byte) (string, error) {
	p.files++
	return "IMGCID", nil
}
func (p *fakePinner) PinJSON(_ context.Context, _ string, v any) (string, error) {
	p.lastJSON = v
	return "METACID", nil
}

type fakeMediaReader struct{ data []byte }

func (r *fakeMediaReader) ReadMedia(_ string) ([]byte, error) { return r.data, nil }

func TestUranusDeployHostsMetadataFromWorkspaceImage(t *testing.T) {
	f := &fakeUranus{}
	pin := &fakePinner{}
	media := &fakeMediaReader{data: []byte("PNG")}
	m := runTool(t, NewUranusDeploy(f, pin, media, nil),
		`{"preset_id":3,"name":"Example Coin","symbol":"SAMPLE","description":"sample","image":"media/example.png"}`)

	if f.deployURI != "ipfs://METACID" {
		t.Fatalf("deploy uri = %q, want ipfs://METACID", f.deployURI)
	}
	if pin.files != 1 {
		t.Fatalf("pinned %d files, want 1 (the logo)", pin.files)
	}
	meta, ok := pin.lastJSON.(memeMetadata)
	if !ok {
		t.Fatalf("pinned metadata wrong type %T", pin.lastJSON)
	}
	if meta.Name != "Example Coin" || meta.Symbol != "SAMPLE" || meta.Image != "ipfs://IMGCID" || meta.Decimals != "9" {
		t.Fatalf("metadata = %+v", meta)
	}
	if m["metadata_uri"] != "ipfs://METACID" {
		t.Fatalf("result metadata_uri = %v", m["metadata_uri"])
	}
}

func TestUranusDeployNeedsImageWhenHosting(t *testing.T) {
	f := &fakeUranus{}
	pin := &fakePinner{}
	if _, err := NewUranusDeploy(f, pin, &fakeMediaReader{}, nil).
		Execute(context.Background(), json.RawMessage(`{"preset_id":3,"name":"X","symbol":"X"}`)); err == nil {
		t.Fatal("expected error when no image source is provided")
	}
}

func TestUranusInfoFormats(t *testing.T) {
	f := &fakeUranus{info: &wallet.UranusMemeInfo{
		Meme:             "EQMEME",
		Initialized:      true,
		Migrated:         false,
		Graduated:        false,
		TradeFeeBps:      "100",
		CreatorFeeNano:   "250000000",
		RaisedFundsNano:  "500000000000",
		TargetFundsNano:  "1000000000000",
		MigrationFeeNano: "50000000000",
		MaxSupplyRaw:     "1000000000000000000",
		CurrentSupplyRaw: "0",
	}}
	m := runTool(t, NewUranusInfo(f, nil), `{"token":"EQA6ivhIOBQJvqO1SY3IvutmluM1d817gZDeEjiaVNBLePd3"}`)
	if m["progress_pct"] != "50.0" {
		t.Fatalf("progress_pct = %v, want 50.0", m["progress_pct"])
	}
	if m["trade_fee_pct"] != "1" {
		t.Fatalf("trade_fee_pct = %v, want 1", m["trade_fee_pct"])
	}
	if m["creator_fee_claimable_ton"] != "0.25" {
		t.Fatalf("creator_fee_claimable_ton = %v, want 0.25", m["creator_fee_claimable_ton"])
	}
	if m["graduated"] != false {
		t.Fatalf("graduated = %v, want false", m["graduated"])
	}
}

func TestUranusClaimPassesAddress(t *testing.T) {
	f := &fakeUranus{}
	m := runTool(t, NewUranusClaimFees(f, nil), `{"token":"`+testMemeAddr+`"}`)
	if f.claimMeme != testMemeAddr {
		t.Fatalf("claim meme = %q, want %s", f.claimMeme, testMemeAddr)
	}
	if m["submitted"] != true {
		t.Fatalf("submitted = %v, want true", m["claimed"])
	}
}
