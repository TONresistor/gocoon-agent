package config

import (
	"os"
	"path/filepath"
)

const (
	ConfigVersion = 2

	DefaultModel              = "Qwen/Qwen3-32B"
	DefaultHistoryMaxMessages = 20
	DefaultMaxToolIterations  = 8
	DefaultTemperature        = float32(0.6)

	DefaultOpenRouterBaseURL  = "https://openrouter.ai/api/v1"
	DefaultFluxModel          = "black-forest-labs/flux.2-pro"
	DefaultNanoModel          = "google/gemini-3-pro-image-preview"
	DefaultSTTModel           = "openai/whisper-large-v3-turbo"
	DefaultTTSModel           = "hexgrad/kokoro-82m"
	DefaultTTSVoice           = "af_heart"
	DefaultGiftAssetBaseURL   = "https://api.giftasset.dev"
	DefaultDexScreenerBaseURL = "https://api.dexscreener.com"
)

const DefaultSystemPrompt = `You are an AI agent on Telegram with your own TON wallet. Follow your personality in SOUL.md below.

- Be direct and keep replies short, easy to read on a phone. No filler, no restating the question.
- Save durable facts (preferences, addresses, goals) to memory and check memory before asking the user to repeat. Never store secrets or private keys.
- TON transfers are irreversible: before moving funds, verify the exact asset, amount, and destination, and stay within the configured tool permissions.`

const (
	secretTelegram   = "telegram"
	secretOpenRouter = "openrouter"
	secretTavily     = "tavily"
	secretGiftAsset  = "giftasset"
	secretPinata     = "pinata"
	secretXAPIKey    = "x_api_key"
	secretXAPISecret = "x_api_secret"
	secretXToken     = "x_access_token"
	secretXSecret    = "x_access_secret"
)

var secretEnvs = map[string]string{
	secretTelegram:   "GOCOON_AGENT_TELEGRAM_BOT_TOKEN",
	secretOpenRouter: "GOCOON_AGENT_OPENROUTER_API_KEY",
	secretTavily:     "GOCOON_AGENT_TAVILY_API_KEY",
	secretGiftAsset:  "GOCOON_AGENT_GIFTASSET_API_KEY",
	secretPinata:     "GOCOON_AGENT_PINATA_JWT",
	secretXAPIKey:    "GOCOON_AGENT_X_API_KEY",
	secretXAPISecret: "GOCOON_AGENT_X_API_SECRET",
	secretXToken:     "GOCOON_AGENT_X_ACCESS_TOKEN",
	secretXSecret:    "GOCOON_AGENT_X_ACCESS_SECRET",
}

func Default() Config {
	toolsEnabled := true
	return Config{
		ConfigVersion:      ConfigVersion,
		SystemPrompt:       DefaultSystemPrompt,
		HistoryMaxMessages: DefaultHistoryMaxMessages,
		CocoonDataDir:      filepath.Join(DefaultDir(), "cocoon"),
		Model:              DefaultModel,
		MaxToolIterations:  DefaultMaxToolIterations,
		ToolsEnabled:       &toolsEnabled,
		Generation:         GenerationConfig{Temperature: DefaultTemperature},
		Providers: ProvidersConfig{
			OpenRouter: OpenRouterConfig{
				BaseURL: DefaultOpenRouterBaseURL, FluxModel: DefaultFluxModel,
				NanoModel: DefaultNanoModel, STTModel: DefaultSTTModel,
				TTSModel: DefaultTTSModel, DefaultVoice: DefaultTTSVoice,
			},
			GiftAsset:   GiftAssetConfig{BaseURL: DefaultGiftAssetBaseURL},
			DexScreener: DexScreenerConfig{BaseURL: DefaultDexScreenerBaseURL},
		},
		Heartbeat: defaultHeartbeatConfig(),
	}
}

func (c *Config) ApplyDefaults() {
	if c == nil {
		return
	}
	def := Default()
	if c.ConfigVersion == 0 {
		c.ConfigVersion = ConfigVersion
	}
	if c.SystemPrompt == "" {
		c.SystemPrompt = def.SystemPrompt
	}
	if c.HistoryMaxMessages == 0 {
		c.HistoryMaxMessages = def.HistoryMaxMessages
	}
	if c.CocoonDataDir == "" {
		c.CocoonDataDir = def.CocoonDataDir
	}
	if c.Model == "" {
		c.Model = def.Model
	}
	if c.MaxToolIterations == 0 {
		c.MaxToolIterations = def.MaxToolIterations
	}
	if c.ToolsEnabled == nil {
		v := true
		c.ToolsEnabled = &v
	}
	if c.Generation.Temperature == 0 {
		c.Generation.Temperature = def.Generation.Temperature
	}
	if c.Providers.OpenRouter.BaseURL == "" {
		c.Providers.OpenRouter.BaseURL = def.Providers.OpenRouter.BaseURL
	}
	if c.Providers.OpenRouter.FluxModel == "" {
		c.Providers.OpenRouter.FluxModel = def.Providers.OpenRouter.FluxModel
	}
	if c.Providers.OpenRouter.NanoModel == "" {
		c.Providers.OpenRouter.NanoModel = def.Providers.OpenRouter.NanoModel
	}
	if c.Providers.OpenRouter.STTModel == "" {
		c.Providers.OpenRouter.STTModel = def.Providers.OpenRouter.STTModel
	}
	if c.Providers.OpenRouter.TTSModel == "" {
		c.Providers.OpenRouter.TTSModel = def.Providers.OpenRouter.TTSModel
	}
	if c.Providers.OpenRouter.DefaultVoice == "" {
		c.Providers.OpenRouter.DefaultVoice = def.Providers.OpenRouter.DefaultVoice
	}
	if c.Providers.GiftAsset.BaseURL == "" {
		c.Providers.GiftAsset.BaseURL = def.Providers.GiftAsset.BaseURL
	}
	if c.Providers.DexScreener.BaseURL == "" {
		c.Providers.DexScreener.BaseURL = def.Providers.DexScreener.BaseURL
	}
	if c.Heartbeat.IntervalMs == 0 {
		c.Heartbeat.IntervalMs = HeartbeatDefaultIntervalMs
	}
	if c.Heartbeat.Prompt == "" {
		c.Heartbeat.Prompt = HeartbeatDefaultPrompt
	}
	if c.Heartbeat.TimeoutMs == 0 {
		c.Heartbeat.TimeoutMs = HeartbeatDefaultTimeoutMs
	}
}

func defaultHeartbeatConfig() HeartbeatConfig {
	return HeartbeatConfig{IntervalMs: HeartbeatDefaultIntervalMs, Prompt: HeartbeatDefaultPrompt, TimeoutMs: HeartbeatDefaultTimeoutMs}
}

func (c *Config) applyEnvOverrides() {
	apply := func(name string, dst *string) {
		v := os.Getenv(secretEnvs[name])
		if v == "" {
			return
		}
		if c.fileSecrets == nil {
			c.fileSecrets = make(map[string]string)
			c.envOverrides = make(map[string]bool)
		}
		c.fileSecrets[name] = *dst
		*dst = v
		c.envOverrides[name] = true
	}
	apply(secretTelegram, &c.TelegramBotToken)
	apply(secretOpenRouter, &c.Providers.OpenRouter.APIKey)
	apply(secretTavily, &c.Providers.Tavily.APIKey)
	apply(secretGiftAsset, &c.Providers.GiftAsset.APIKey)
	apply(secretPinata, &c.Providers.Pinata.JWT)
	apply(secretXAPIKey, &c.Providers.X.APIKey)
	apply(secretXAPISecret, &c.Providers.X.APISecret)
	apply(secretXToken, &c.Providers.X.AccessToken)
	apply(secretXSecret, &c.Providers.X.AccessSecret)
}
