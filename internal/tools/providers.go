package tools

type ProviderID string

const (
	ProviderBuiltIn     ProviderID = "built_in"
	ProviderTON         ProviderID = "ton"
	ProviderStonfi      ProviderID = "stonfi"
	ProviderOmniston    ProviderID = "omniston"
	ProviderDedust      ProviderID = "dedust"
	ProviderUranus      ProviderID = "uranus"
	ProviderTelegram    ProviderID = "telegram"
	ProviderTwitter     ProviderID = "twitter"
	ProviderTavily      ProviderID = "tavily"
	ProviderOpenRouter  ProviderID = "openrouter"
	ProviderGiftAsset   ProviderID = "giftasset"
	ProviderDexScreener ProviderID = "dexscreener"
	ProviderOther       ProviderID = "other"
)

type Provider struct {
	ID    ProviderID
	Label string
}

var providers = []Provider{
	{ID: ProviderBuiltIn, Label: "Built-in"},
	{ID: ProviderTON, Label: "TON"},
	{ID: ProviderStonfi, Label: "STON.fi"},
	{ID: ProviderOmniston, Label: "Omniston"},
	{ID: ProviderDedust, Label: "DeDust"},
	{ID: ProviderUranus, Label: "Uranus"},
	{ID: ProviderTelegram, Label: "Telegram"},
	{ID: ProviderTwitter, Label: "Twitter / X"},
	{ID: ProviderTavily, Label: "Tavily"},
	{ID: ProviderOpenRouter, Label: "OpenRouter"},
	{ID: ProviderGiftAsset, Label: "GiftAsset"},
	{ID: ProviderDexScreener, Label: "DexScreener"},
	{ID: ProviderOther, Label: "Other"},
}

var toolProviders = map[string]ProviderID{
	"memory_set":               ProviderBuiltIn,
	"memory_get":               ProviderBuiltIn,
	"memory_search":            ProviderBuiltIn,
	"workspace_list":           ProviderBuiltIn,
	"workspace_read":           ProviderBuiltIn,
	"workspace_write":          ProviderBuiltIn,
	"save_media":               ProviderBuiltIn,
	"ton_get_address":          ProviderTON,
	"ton_get_balance":          ProviderTON,
	"ton_send":                 ProviderTON,
	"jetton_info":              ProviderTON,
	"jetton_balance":           ProviderTON,
	"jetton_send":              ProviderTON,
	"ton_tx_history":           ProviderTON,
	"ton_dns_resolve":          ProviderTON,
	"ton_dns_info":             ProviderTON,
	"ton_address_info":         ProviderTON,
	"nft_info":                 ProviderTON,
	"nft_collection_info":      ProviderTON,
	"nft_send":                 ProviderTON,
	"ton_token_search":         ProviderStonfi,
	"ton_price":                ProviderStonfi,
	"jetton_price":             ProviderStonfi,
	"dex_pools":                ProviderStonfi,
	"ton_swap_quote":           ProviderOmniston,
	"ton_swap":                 ProviderOmniston,
	"jetton_portfolio":         ProviderDedust,
	"uranus_token_search":      ProviderUranus,
	"uranus_my_tokens":         ProviderUranus,
	"uranus_info":              ProviderUranus,
	"uranus_buy":               ProviderUranus,
	"uranus_sell":              ProviderUranus,
	"uranus_deploy":            ProviderUranus,
	"uranus_claim_fees":        ProviderUranus,
	"telegram_send_message":    ProviderTelegram,
	"telegram_chat_automation": ProviderTelegram,
	"telegram_admin":           ProviderTelegram,
	"telegram_gifts":           ProviderTelegram,
	"request_star_payment":     ProviderTelegram,
	"twitter_search":           ProviderTwitter,
	"twitter_mentions":         ProviderTwitter,
	"twitter_user_posts":       ProviderTwitter,
	"twitter_get_post":         ProviderTwitter,
	"twitter_post":             ProviderTwitter,
	"twitter_reply":            ProviderTwitter,
	"twitter_like":             ProviderTwitter,
	"twitter_repost":           ProviderTwitter,
	"twitter_delete":           ProviderTwitter,
	"web_search":               ProviderTavily,
	"web_fetch":                ProviderTavily,
	"generate_image_flux":      ProviderOpenRouter,
	"generate_image_nano":      ProviderOpenRouter,
	"gift_floor":               ProviderGiftAsset,
	"gift_collection_stats":    ProviderGiftAsset,
	"gift_recent_sales":        ProviderGiftAsset,
	"gift_market_volume":       ProviderGiftAsset,
	"gift_user_value":          ProviderGiftAsset,
	"token_market":             ProviderDexScreener,
}

func Providers() []Provider {
	out := make([]Provider, len(providers))
	copy(out, providers)
	return out
}

func ProviderForTool(name string) ProviderID {
	provider, ok := toolProviders[name]
	if !ok {
		return ProviderOther
	}
	return provider
}
