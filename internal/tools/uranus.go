package tools

import (
	"context"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math/big"
	"path"
	"strings"

	"github.com/sashabaranov/go-openai"

	"github.com/TONresistor/gocoon-agent/pkg/dedust"
	"github.com/TONresistor/gocoon-agent/pkg/wallet"
)

func txExplorer(b64 string) (hexHash, url string) {
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(b64))
	if err != nil || len(raw) == 0 {
		return b64, ""
	}
	h := hex.EncodeToString(raw)
	return h, "https://tonviewer.com/transaction/" + h
}

type UranusProvider interface {
	UranusMemeInfo(ctx context.Context, meme string) (*wallet.UranusMemeInfo, error)
	UranusBuy(ctx context.Context, meme string, amountNano, minOutUnits *big.Int) (string, error)
	UranusSell(ctx context.Context, meme string, amountUnits, minOutNano *big.Int) (string, error)
	UranusDeploy(ctx context.Context, presetID uint64, metadataURI string, initialBuyNano *big.Int) (string, error)
	UranusClaimCreatorFee(ctx context.Context, meme string) (string, error)
	MemeBalanceRaw(ctx context.Context, meme string) (*big.Int, error)
	WaitMemeBalanceChange(ctx context.Context, meme string, before *big.Int, wantIncrease bool) (bool, *big.Int)
}

func graduatedGuard(ctx context.Context, up UranusProvider, addr string) error {
	if info, err := up.UranusMemeInfo(ctx, addr); err == nil && info != nil && (info.Graduated || info.Migrated) {
		return fmt.Errorf("%s", wallet.UranusErrorMessage(29))
	}
	return nil
}

const defaultMemeDecimals = 9

type UranusInfo struct {
	up UranusProvider
	r  MemeResolver
}

func NewUranusInfo(up UranusProvider, r MemeResolver) *UranusInfo {
	return &UranusInfo{up: up, r: r}
}

func (UranusInfo) Name() string   { return "uranus_info" }
func (UranusInfo) Tags() []string { return []string{"ton", "uranus", "data"} }

func (UranusInfo) Spec() openai.Tool {
	return openai.Tool{
		Type: openai.ToolTypeFunction,
		Function: &openai.FunctionDefinition{
			Name: "uranus_info",
			Description: "Get the state of a DeDust Uranus memecoin by its ticker/name OR its address. Returns the live bonding-curve state (graduated or not, funds raised vs the graduation target with progress %, trading fee, supply, creator fee claimable) PLUS market context (price, market cap, holders, liquidity, 24h change, age). " +
				"Pass `token` as a ticker (e.g. \"MEME\") or an address. If a ticker matches several tokens it picks the most liquid and notes the others; use uranus_token_search to compare. Read-only.",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"token": map[string]any{"type": "string", "description": "Ticker/name (e.g. \"MEME\") or the meme address (EQ.../UQ...)."},
				},
				"required": []string{"token"},
			},
		},
	}
}

func (t *UranusInfo) Execute(ctx context.Context, args json.RawMessage) (string, error) {
	var p struct {
		Token   string `json:"token"`
		Address string `json:"address"`
	}
	if err := json.Unmarshal(args, &p); err != nil {
		return "", fmt.Errorf("uranus_info: invalid arguments: %w", err)
	}
	token := strings.TrimSpace(p.Token)
	if token == "" {
		token = strings.TrimSpace(p.Address)
	}
	if token == "" {
		return "", fmt.Errorf("uranus_info: `token` (ticker or address) is required")
	}

	address := token
	var market *dedust.Coin
	var alternatives int

	if looksLikeAddress(token) {
		if t.r != nil {
			if raw, err := wallet.RawAddress(token); err == nil {
				market, _ = t.r.ByAddress(ctx, raw)
			}
		}
	} else {

		if t.r == nil {
			return "", fmt.Errorf("uranus_info: %q is not an address and token search is unavailable; pass the meme address", token)
		}
		coins, err := t.r.Search(ctx, token, 10, true)
		if err != nil {
			return "", fmt.Errorf("uranus_info: search %q: %w", token, err)
		}
		if len(coins) == 0 {
			return "", fmt.Errorf("uranus_info: no Uranus token found for %q (try uranus_token_search)", token)
		}
		best := coins[0]
		for _, c := range coins[1:] {
			if c.LiquidityFloat() > best.LiquidityFloat() {
				best = c
			}
		}
		market = &best
		alternatives = len(coins) - 1
		address = best.AddressRaw
	}

	info, err := t.up.UranusMemeInfo(ctx, address)
	if err != nil {
		return "", fmt.Errorf("uranus_info: %w", err)
	}

	res := map[string]any{
		"meme":                      friendlyOrRaw(info.Meme),
		"initialized":               info.Initialized,
		"graduated":                 info.Graduated || info.Migrated,
		"migrated":                  info.Migrated,
		"trade_fee_pct":             pctFromBps(info.TradeFeeBps),
		"creator_fee_claimable_ton": formatUnits(info.CreatorFeeNano, 9),
		"raised_ton":                formatUnits(info.RaisedFundsNano, 9),
		"target_ton":                formatUnits(info.TargetFundsNano, 9),
		"progress_pct":              ratioPct(info.RaisedFundsNano, info.TargetFundsNano),
		"migration_fee_ton":         formatUnits(info.MigrationFeeNano, 9),
		"current_supply":            formatUnits(info.CurrentSupplyRaw, defaultMemeDecimals),
		"max_supply":                formatUnits(info.MaxSupplyRaw, defaultMemeDecimals),
	}
	if market != nil {
		res["ticker"] = market.Ticker
		res["name"] = market.Name
		res["price_usd"] = market.PriceUSD
		res["price_ton"] = market.PriceTON
		res["market_cap_usd"] = market.MarketCapUSD
		res["liquidity_ton"] = market.LiquidityTON
		res["holders"] = market.Holders
		res["change_24h_pct"] = pct1(market.Change24h * 100)
		res["created_at"] = market.CreatedAt
	}
	if alternatives > 0 {
		res["other_matches"] = alternatives
		res["note"] = "Other tokens share this ticker; picked the most liquid. Use uranus_token_search to compare."
	}
	out, _ := json.Marshal(res)
	return string(out), nil
}

func looksLikeAddress(s string) bool {
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, "0:") || strings.HasPrefix(s, "-1:") {
		return true
	}
	return (strings.HasPrefix(s, "EQ") || strings.HasPrefix(s, "UQ")) && len(s) >= 48
}

func friendlyOrRaw(s string) string {
	if eq, err := wallet.FriendlyAddress(s); err == nil {
		return eq
	}
	return s
}

func resolveMeme(ctx context.Context, r MemeResolver, token string) (string, error) {
	token = strings.TrimSpace(token)
	if token == "" {
		return "", fmt.Errorf("token (ticker or address) is required")
	}
	if looksLikeAddress(token) {
		return token, nil
	}
	if r == nil {
		return "", fmt.Errorf("%q is not an address and token search is unavailable; pass the meme address", token)
	}
	coins, err := r.Search(ctx, token, 10, true)
	if err != nil {
		return "", fmt.Errorf("search %q: %w", token, err)
	}
	if len(coins) == 0 {
		return "", fmt.Errorf("no Uranus token found for %q", token)
	}
	best := coins[0]
	for _, c := range coins[1:] {
		if c.LiquidityFloat() > best.LiquidityFloat() {
			best = c
		}
	}
	return best.AddressRaw, nil
}

type UranusBuy struct {
	up UranusProvider
	r  MemeResolver
}

func NewUranusBuy(up UranusProvider, r MemeResolver) *UranusBuy { return &UranusBuy{up: up, r: r} }

func (UranusBuy) Name() string   { return "uranus_buy" }
func (UranusBuy) Tags() []string { return []string{"ton", "uranus", "wallet", "write"} }

func (UranusBuy) Spec() openai.Tool {
	return openai.Tool{
		Type: openai.ToolTypeFunction,
		Function: &openai.FunctionDefinition{
			Name: "uranus_buy",
			Description: "Buy a DeDust Uranus memecoin from its bonding curve at market price, spending GRAM from the agent wallet. " +
				"`token` is the ticker (e.g. \"MEME\") or the address. `amount` is GRAM to spend (human units, e.g. \"5\"). About 0.25 GRAM of gas is added on top; excess returns to the agent.",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"token":  map[string]any{"type": "string", "description": "Ticker (e.g. \"MEME\") or meme address (EQ.../UQ...)."},
					"amount": map[string]any{"type": "string", "description": "GRAM to spend, human units (e.g. \"5\", \"0.5\")."},
				},
				"required": []string{"token", "amount"},
			},
		},
	}
}

func (t *UranusBuy) Execute(ctx context.Context, args json.RawMessage) (string, error) {
	var p struct {
		Token    string `json:"token"`
		Address  string `json:"address"`
		Amount   string `json:"amount"`
		MinOut   string `json:"min_out"`
		Decimals *int   `json:"decimals"`
	}
	if err := json.Unmarshal(args, &p); err != nil {
		return "", fmt.Errorf("uranus_buy: invalid arguments: %w", err)
	}
	token := firstNonEmpty(p.Token, p.Address)
	addr, err := resolveMeme(ctx, t.r, token)
	if err != nil {
		return "", fmt.Errorf("uranus_buy: %w", err)
	}
	amountNano, err := parseUnits(p.Amount, 9)
	if err != nil {
		return "", fmt.Errorf("uranus_buy: amount: %w", err)
	}
	dec := defaultMemeDecimals
	if p.Decimals != nil {
		dec = *p.Decimals
	}
	minOut := big.NewInt(0)
	if s := strings.TrimSpace(p.MinOut); s != "" {
		minOut, err = parseUnits(s, dec)
		if err != nil {
			return "", fmt.Errorf("uranus_buy: min_out: %w", err)
		}
	}
	if gErr := graduatedGuard(ctx, t.up, addr); gErr != nil {
		return "", fmt.Errorf("uranus_buy: %w", gErr)
	}
	before, balErr := t.up.MemeBalanceRaw(ctx, addr)
	hash, err := t.up.UranusBuy(ctx, addr, amountNano, minOut)
	if err != nil {
		return "", fmt.Errorf("uranus_buy: %w", err)
	}
	hexHash, url := txExplorer(hash)
	res := map[string]any{
		"submitted":    true,
		"action":       "buy",
		"meme":         friendlyOrRaw(addr),
		"spent_ton":    p.Amount,
		"tx_hash":      hexHash,
		"explorer_url": url,
	}
	applyFillCheck(ctx, t.up, addr, before, balErr, true, dec, res)
	out, _ := json.Marshal(res)
	return string(out), nil
}

func applyFillCheck(ctx context.Context, up UranusProvider, addr string, before *big.Int, beforeErr error, wantIncrease bool, dec int, res map[string]any) {
	if beforeErr != nil || before == nil {
		res["note"] = txSubmittedNote
		return
	}
	filled, after := up.WaitMemeBalanceChange(ctx, addr, before, wantIncrease)
	if filled {
		delta := new(big.Int).Sub(after, before)
		delta.Abs(delta)
		res["filled"] = true
		if wantIncrease {
			res["received_tokens"] = formatUnits(delta.String(), dec)
		} else {
			res["sold_tokens_confirmed"] = formatUnits(delta.String(), dec)
		}
		res["note"] = "Confirmed filled on-chain. Report explorer_url verbatim; never invent a URL."
		return
	}
	res["filled"] = false
	res["note"] = "Broadcast but NOT confirmed filled within ~12s. It may still land, or it reverted (common causes: price moved / slippage, or the token graduated). Tell the user it's unconfirmed and to check explorer_url; do NOT claim it succeeded."
}

const txSubmittedNote = "Transaction broadcast (sent, not a guarantee the on-chain trade filled: a downstream revert from slippage / already-graduated / low balance is possible and won't show here). Tell the user it was sent and share explorer_url so they can confirm. Report explorer_url verbatim; never invent a URL."

func firstNonEmpty(a, b string) string {
	if strings.TrimSpace(a) != "" {
		return a
	}
	return b
}

type UranusSell struct {
	up UranusProvider
	r  MemeResolver
}

func NewUranusSell(up UranusProvider, r MemeResolver) *UranusSell { return &UranusSell{up: up, r: r} }

func (UranusSell) Name() string   { return "uranus_sell" }
func (UranusSell) Tags() []string { return []string{"ton", "uranus", "wallet", "write"} }

func (UranusSell) Spec() openai.Tool {
	return openai.Tool{
		Type: openai.ToolTypeFunction,
		Function: &openai.FunctionDefinition{
			Name: "uranus_sell",
			Description: "Sell a DeDust Uranus memecoin back to its bonding curve at market price, returning GRAM to the agent wallet. " +
				"`token` is the ticker (e.g. \"MEME\") or address; use uranus_my_tokens to see what you hold and your balance. `amount` is the number of tokens to sell (human units). About 0.3 GRAM of gas is spent; excess returns to the agent.",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"token":  map[string]any{"type": "string", "description": "Ticker (e.g. \"MEME\") or meme address (EQ.../UQ...)."},
					"amount": map[string]any{"type": "string", "description": "Tokens to sell, human units (e.g. \"1434977\")."},
				},
				"required": []string{"token", "amount"},
			},
		},
	}
}

func (t *UranusSell) Execute(ctx context.Context, args json.RawMessage) (string, error) {
	var p struct {
		Token    string `json:"token"`
		Address  string `json:"address"`
		Amount   string `json:"amount"`
		MinOut   string `json:"min_out"`
		Decimals *int   `json:"decimals"`
	}
	if err := json.Unmarshal(args, &p); err != nil {
		return "", fmt.Errorf("uranus_sell: invalid arguments: %w", err)
	}
	addr, err := resolveMeme(ctx, t.r, firstNonEmpty(p.Token, p.Address))
	if err != nil {
		return "", fmt.Errorf("uranus_sell: %w", err)
	}
	dec := defaultMemeDecimals
	if p.Decimals != nil {
		dec = *p.Decimals
	}
	amountUnits, err := parseUnits(p.Amount, dec)
	if err != nil {
		return "", fmt.Errorf("uranus_sell: amount: %w", err)
	}
	minOutNano := big.NewInt(0)
	if s := strings.TrimSpace(p.MinOut); s != "" {
		minOutNano, err = parseUnits(s, 9)
		if err != nil {
			return "", fmt.Errorf("uranus_sell: min_out: %w", err)
		}
	}
	if gErr := graduatedGuard(ctx, t.up, addr); gErr != nil {
		return "", fmt.Errorf("uranus_sell: %w", gErr)
	}
	before, balErr := t.up.MemeBalanceRaw(ctx, addr)
	hash, err := t.up.UranusSell(ctx, addr, amountUnits, minOutNano)
	if err != nil {
		return "", fmt.Errorf("uranus_sell: %w", err)
	}
	hexHash, url := txExplorer(hash)
	res := map[string]any{
		"submitted":    true,
		"action":       "sell",
		"meme":         friendlyOrRaw(addr),
		"sold_tokens":  p.Amount,
		"tx_hash":      hexHash,
		"explorer_url": url,
	}
	applyFillCheck(ctx, t.up, addr, before, balErr, false, dec, res)
	out, _ := json.Marshal(res)
	return string(out), nil
}

type Pinner interface {
	Configured() bool
	PinFile(ctx context.Context, name string, data []byte) (string, error)
	PinJSON(ctx context.Context, name string, v any) (string, error)
}

type MediaReader interface {
	ReadMedia(path string) ([]byte, error)
}

type UranusDeploy struct {
	up    UranusProvider
	pin   Pinner
	media MediaReader
	dl    MediaDownloader
}

func NewUranusDeploy(up UranusProvider, pin Pinner, media MediaReader, dl MediaDownloader) *UranusDeploy {
	return &UranusDeploy{up: up, pin: pin, media: media, dl: dl}
}

func (UranusDeploy) Name() string   { return "uranus_deploy" }
func (UranusDeploy) Tags() []string { return []string{"ton", "uranus", "wallet", "write"} }

func (UranusDeploy) Spec() openai.Tool {
	return openai.Tool{
		Type: openai.ToolTypeFunction,
		Function: &openai.FunctionDefinition{
			Name: "uranus_deploy",
			Description: "Launch a NEW DeDust Uranus memecoin from the agent wallet (spends GRAM). " +
				"Give `name`, `symbol`, `description`, and an image: either `image` (a workspace path like \"media/example.png\" the user saved earlier via save_media) or `image_file_id` (a freshly attached photo). The tool hosts the logo + metadata on IPFS automatically. " +
				"`preset_id` picks the launch economics (3-9: e.g. 3 = raise 1000 GRAM at 1% fee, 8 = raise 2500 GRAM). `initial_buy` (optional) is GRAM spent buying your own token at launch. About 1 GRAM of gas is added on top. " +
				"(Advanced: pass a ready `metadata_uri` instead of name/symbol/image to skip hosting.)",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"preset_id":     map[string]any{"type": "integer", "description": "Launch preset id (3-9). 3/4/5 raise 1000 GRAM at 1/3/5% fee; 6/7 raise 1500; 8/9 raise 2500."},
					"name":          map[string]any{"type": "string", "description": "Token name, e.g. \"Example Coin\"."},
					"symbol":        map[string]any{"type": "string", "description": "Ticker symbol, e.g. \"SAMPLE\"."},
					"description":   map[string]any{"type": "string", "description": "Short token description."},
					"image":         map[string]any{"type": "string", "description": "Workspace path of a saved logo, e.g. \"media/example.png\" (from save_media)."},
					"image_file_id": map[string]any{"type": "string", "description": "Alternatively, the file_id of a freshly attached image to use as the logo."},
					"metadata_uri":  map[string]any{"type": "string", "description": "Advanced: a ready metadata JSON URI; skips automatic hosting."},
					"initial_buy":   map[string]any{"type": "string", "description": "Optional GRAM to spend on a creator initial buy at launch, human units. Omit or \"0\" for none."},
				},
				"required": []string{"preset_id"},
			},
		},
	}
}

type memeMetadata struct {
	Name        string `json:"name"`
	Symbol      string `json:"symbol"`
	Description string `json:"description,omitempty"`
	Image       string `json:"image"`
	Decimals    string `json:"decimals"`
}

func (t *UranusDeploy) Execute(ctx context.Context, args json.RawMessage) (string, error) {
	var p struct {
		PresetID    *int   `json:"preset_id"`
		Name        string `json:"name"`
		Symbol      string `json:"symbol"`
		Description string `json:"description"`
		Image       string `json:"image"`
		ImageFileID string `json:"image_file_id"`
		MetadataURI string `json:"metadata_uri"`
		InitialBuy  string `json:"initial_buy"`
	}
	if err := json.Unmarshal(args, &p); err != nil {
		return "", fmt.Errorf("uranus_deploy: invalid arguments: %w", err)
	}
	if p.PresetID == nil {
		return "", fmt.Errorf("uranus_deploy: `preset_id` is required")
	}
	if *p.PresetID < 0 || *p.PresetID > 15 {
		return "", fmt.Errorf("uranus_deploy: preset_id out of range (use 3-9)")
	}
	initialBuy := big.NewInt(0)
	if s := strings.TrimSpace(p.InitialBuy); s != "" && s != "0" {
		v, err := parseUnits(s, 9)
		if err != nil {
			return "", fmt.Errorf("uranus_deploy: initial_buy: %w", err)
		}
		initialBuy = v
	}

	uri := strings.TrimSpace(p.MetadataURI)
	if uri == "" {

		built, err := t.hostMetadata(ctx, p.Name, p.Symbol, p.Description, p.Image, p.ImageFileID)
		if err != nil {
			return "", err
		}
		uri = built
	}

	hash, err := t.up.UranusDeploy(ctx, uint64(*p.PresetID), uri, initialBuy)
	if err != nil {
		return "", fmt.Errorf("uranus_deploy: %w", err)
	}
	hexHash, url := txExplorer(hash)
	out, _ := json.Marshal(map[string]any{
		"submitted":    true,
		"action":       "deploy",
		"preset_id":    *p.PresetID,
		"metadata_uri": uri,
		"initial_buy":  p.InitialBuy,
		"tx_hash":      hexHash,
		"explorer_url": url,
		"note":         "Launch transaction broadcast (sent, not yet confirmed). Report explorer_url verbatim (never invent a URL). The token address is indexed by DeDust in ~2 min: call uranus_my_tokens (it appears there, created_by_you=true) or uranus_token_search with the ticker to get the address.",
	})
	return string(out), nil
}

func (t *UranusDeploy) hostMetadata(ctx context.Context, name, symbol, desc, imagePath, imageFileID string) (string, error) {
	if t.pin == nil || !t.pin.Configured() {
		return "", fmt.Errorf("uranus_deploy: image hosting is not configured; ask the owner to set the IPFS (Pinata) key, or pass a ready metadata_uri")
	}
	if strings.TrimSpace(name) == "" || strings.TrimSpace(symbol) == "" {
		return "", fmt.Errorf("uranus_deploy: `name` and `symbol` are required to launch a token")
	}

	imgBytes, imgName, err := t.loadImage(ctx, imagePath, imageFileID)
	if err != nil {
		return "", err
	}
	imageCID, err := t.pin.PinFile(ctx, imgName, imgBytes)
	if err != nil {
		return "", fmt.Errorf("uranus_deploy: pin logo: %w", err)
	}
	meta := memeMetadata{
		Name:        strings.TrimSpace(name),
		Symbol:      strings.TrimSpace(symbol),
		Description: strings.TrimSpace(desc),
		Image:       "ipfs://" + imageCID,
		Decimals:    "9",
	}
	metaCID, err := t.pin.PinJSON(ctx, "metadata.json", meta)
	if err != nil {
		return "", fmt.Errorf("uranus_deploy: pin metadata: %w", err)
	}
	return "ipfs://" + metaCID, nil
}

func (t *UranusDeploy) loadImage(ctx context.Context, imagePath, imageFileID string) ([]byte, string, error) {
	switch {
	case strings.TrimSpace(imagePath) != "":
		if t.media == nil {
			return nil, "", fmt.Errorf("uranus_deploy: workspace media unavailable")
		}
		b, err := t.media.ReadMedia(strings.TrimSpace(imagePath))
		if err != nil {
			return nil, "", fmt.Errorf("uranus_deploy: read image %q: %w", imagePath, err)
		}
		return b, path.Base(imagePath), nil
	case strings.TrimSpace(imageFileID) != "":
		if t.dl == nil {
			return nil, "", fmt.Errorf("uranus_deploy: cannot download the attached image")
		}
		b, err := t.dl.DownloadFile(ctx, strings.TrimSpace(imageFileID))
		if err != nil {
			return nil, "", fmt.Errorf("uranus_deploy: download image: %w", err)
		}
		return b, "logo.jpg", nil
	default:
		return nil, "", fmt.Errorf("uranus_deploy: provide an `image` (workspace path) or `image_file_id`")
	}
}

type UranusClaimFees struct {
	up UranusProvider
	r  MemeResolver
}

func NewUranusClaimFees(up UranusProvider, r MemeResolver) *UranusClaimFees {
	return &UranusClaimFees{up: up, r: r}
}

func (UranusClaimFees) Name() string   { return "uranus_claim_fees" }
func (UranusClaimFees) Tags() []string { return []string{"ton", "uranus", "wallet", "write"} }

func (UranusClaimFees) Spec() openai.Tool {
	return openai.Tool{
		Type: openai.ToolTypeFunction,
		Function: &openai.FunctionDefinition{
			Name:        "uranus_claim_fees",
			Description: "Claim the creator fees accrued on a DeDust Uranus memecoin that the agent created (fees paid to the agent wallet). `token` is the ticker or address; use uranus_my_tokens to find tokens where created_by_you is true. Works only on a token the agent itself launched.",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"token": map[string]any{"type": "string", "description": "Ticker (e.g. \"MEME\") or meme address the agent created."},
				},
				"required": []string{"token"},
			},
		},
	}
}

func (t *UranusClaimFees) Execute(ctx context.Context, args json.RawMessage) (string, error) {
	var p struct {
		Token   string `json:"token"`
		Address string `json:"address"`
	}
	if err := json.Unmarshal(args, &p); err != nil {
		return "", fmt.Errorf("uranus_claim_fees: invalid arguments: %w", err)
	}
	addr, err := resolveMeme(ctx, t.r, firstNonEmpty(p.Token, p.Address))
	if err != nil {
		return "", fmt.Errorf("uranus_claim_fees: %w", err)
	}
	hash, err := t.up.UranusClaimCreatorFee(ctx, addr)
	if err != nil {
		return "", fmt.Errorf("uranus_claim_fees: %w", err)
	}
	hexHash, url := txExplorer(hash)
	out, _ := json.Marshal(map[string]any{
		"submitted":    true,
		"action":       "claim_fees",
		"meme":         friendlyOrRaw(addr),
		"tx_hash":      hexHash,
		"explorer_url": url,
		"note":         txSubmittedNote,
	})
	return string(out), nil
}

func pctFromBps(bps string) string {
	b, ok := new(big.Int).SetString(strings.TrimSpace(bps), 10)
	if !ok {
		return "0"
	}
	p := new(big.Float).Quo(new(big.Float).SetInt(b), big.NewFloat(100))
	return strings.TrimRight(strings.TrimRight(p.Text('f', 2), "0"), ".")
}

func pct1(v float64) string {
	return fmt.Sprintf("%.1f", v)
}

func ratioPct(part, whole string) string {
	p, ok1 := new(big.Int).SetString(strings.TrimSpace(part), 10)
	w, ok2 := new(big.Int).SetString(strings.TrimSpace(whole), 10)
	if !ok1 || !ok2 || w.Sign() <= 0 {
		return "0"
	}
	r := new(big.Float).Quo(new(big.Float).SetInt(p), new(big.Float).SetInt(w))
	r.Mul(r, big.NewFloat(100))
	return r.Text('f', 1)
}
