package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/gofrs/flock"
)

var ErrConfigNotFound = errors.New("config: not found")

type Config struct {
	ConfigVersion int    `json:"config_version,omitempty"`
	CreatedAt     string `json:"created_at,omitempty"`
	UpdatedAt     string `json:"updated_at,omitempty"`

	TelegramBotToken   string `json:"telegram_bot_token"`
	SystemPrompt       string `json:"system_prompt"`
	HistoryMaxMessages int    `json:"history_max_messages"`
	CocoonDataDir      string `json:"cocoon_data_dir"`
	Model              string `json:"model"`
	MaxToolIterations  int    `json:"max_tool_iterations"`
	ToolsEnabled       *bool  `json:"tools_enabled,omitempty"`

	Generation GenerationConfig `json:"generation,omitempty"`
	Providers  ProvidersConfig  `json:"providers,omitempty"`

	EnabledTools []string        `json:"enabled_tools,omitempty"`
	Heartbeat    HeartbeatConfig `json:"heartbeat,omitempty"`

	fileSecrets  map[string]string
	envOverrides map[string]bool
}

func (c Config) Clone() Config {
	cp := c
	if c.ToolsEnabled != nil {
		v := *c.ToolsEnabled
		cp.ToolsEnabled = &v
	}
	cp.EnabledTools = append([]string(nil), c.EnabledTools...)
	if c.fileSecrets != nil {
		cp.fileSecrets = make(map[string]string, len(c.fileSecrets))
		for k, v := range c.fileSecrets {
			cp.fileSecrets[k] = v
		}
	}
	if c.envOverrides != nil {
		cp.envOverrides = make(map[string]bool, len(c.envOverrides))
		for k, v := range c.envOverrides {
			cp.envOverrides[k] = v
		}
	}
	return cp
}

type GenerationConfig struct {
	Temperature float32 `json:"temperature,omitempty"`
}

type ProvidersConfig struct {
	OpenRouter  OpenRouterConfig  `json:"openrouter,omitempty"`
	Tavily      TavilyConfig      `json:"tavily,omitempty"`
	GiftAsset   GiftAssetConfig   `json:"giftasset,omitempty"`
	DexScreener DexScreenerConfig `json:"dexscreener,omitempty"`
	Pinata      PinataConfig      `json:"pinata,omitempty"`
	X           XConfig           `json:"x,omitempty"`
}

type OpenRouterConfig struct {
	BaseURL      string `json:"base_url,omitempty"`
	APIKey       string `json:"api_key,omitempty"`
	FluxModel    string `json:"flux_model,omitempty"`
	NanoModel    string `json:"nano_model,omitempty"`
	STTModel     string `json:"stt_model,omitempty"`
	TTSModel     string `json:"tts_model,omitempty"`
	DefaultVoice string `json:"default_voice,omitempty"`
}

type TavilyConfig struct {
	APIKey string `json:"api_key,omitempty"`
}

type GiftAssetConfig struct {
	BaseURL string `json:"base_url,omitempty"`
	APIKey  string `json:"api_key,omitempty"`
}

type DexScreenerConfig struct {
	BaseURL string `json:"base_url,omitempty"`
}

type PinataConfig struct {
	JWT string `json:"jwt,omitempty"`
}

type XConfig struct {
	APIKey       string `json:"api_key,omitempty"`
	APISecret    string `json:"api_secret,omitempty"`
	AccessToken  string `json:"access_token,omitempty"`
	AccessSecret string `json:"access_secret,omitempty"`
}

type HeartbeatConfig struct {
	Enabled           bool   `json:"enabled"`
	IntervalMs        int    `json:"interval_ms,omitempty"`
	Prompt            string `json:"prompt,omitempty"`
	TimeoutMs         int    `json:"timeout_ms,omitempty"`
	DestinationChatID int64  `json:"destination_chat_id,omitempty"`
}

const (
	HeartbeatDefaultIntervalMs = 3_600_000
	HeartbeatDefaultTimeoutMs  = 300_000
	HeartbeatDefaultPrompt     = "Heartbeat tick. Read HEARTBEAT.md (workspace) and work through the checklist using your tools. If something noteworthy happened (anomaly, completed action, change worth flagging), telegram_send_message to your reporting destination. Update HEARTBEAT.md to reflect what you did. Stay concise."
)

func (c *Config) DefaultToolsEnabled() bool {
	return c.ToolsEnabled == nil || *c.ToolsEnabled
}

func (c *Config) XConfigured() bool {
	x := c.Providers.X
	return x.APIKey != "" && x.APISecret != "" && x.AccessToken != "" && x.AccessSecret != ""
}

func (c *Config) SetTelegramBotToken(v string) { c.setSecret(secretTelegram, v, &c.TelegramBotToken) }
func (c *Config) SetTavilyAPIKey(v string)     { c.setSecret(secretTavily, v, &c.Providers.Tavily.APIKey) }
func (c *Config) SetOpenRouterAPIKey(v string) {
	c.setSecret(secretOpenRouter, v, &c.Providers.OpenRouter.APIKey)
}
func (c *Config) SetGiftAssetAPIKey(v string) {
	c.setSecret(secretGiftAsset, v, &c.Providers.GiftAsset.APIKey)
}
func (c *Config) SetPinataJWT(v string)    { c.setSecret(secretPinata, v, &c.Providers.Pinata.JWT) }
func (c *Config) SetXAPIKey(v string)      { c.setSecret(secretXAPIKey, v, &c.Providers.X.APIKey) }
func (c *Config) SetXAPISecret(v string)   { c.setSecret(secretXAPISecret, v, &c.Providers.X.APISecret) }
func (c *Config) SetXAccessToken(v string) { c.setSecret(secretXToken, v, &c.Providers.X.AccessToken) }
func (c *Config) SetXAccessSecret(v string) {
	c.setSecret(secretXSecret, v, &c.Providers.X.AccessSecret)
}

func (c *Config) setSecret(name, value string, dst *string) {
	if c.envOverrides != nil && c.envOverrides[name] {
		if c.fileSecrets == nil {
			c.fileSecrets = make(map[string]string)
		}
		c.fileSecrets[name] = value
		return
	}
	*dst = value
}

func DefaultDir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ".gocoon-agent"
	}
	return filepath.Join(home, ".gocoon-agent")
}

func DefaultPath() string { return filepath.Join(DefaultDir(), "config.json") }

func ExpandHome(p string) (string, error) {
	if !strings.HasPrefix(p, "~") {
		return p, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, strings.TrimPrefix(p, "~")), nil
}

func Load(path string) (*Config, error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, ErrConfigNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("config: read %s: %w", path, err)
	}
	c, err := decodeConfig(b)
	if err != nil {
		return nil, fmt.Errorf("config: parse %s: %w", path, err)
	}
	c.ApplyDefaults()
	c.applyEnvOverrides()
	if err := c.Validate(); err != nil {
		return nil, fmt.Errorf("config: validate %s: %w", path, err)
	}
	return c, nil
}

func Save(path string, c *Config) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return fmt.Errorf("config: mkdir: %w", err)
	}
	fileLock := flock.New(path + ".lock")
	locked, err := fileLock.TryLock()
	if err != nil {
		return fmt.Errorf("config: lock: %w", err)
	}
	if !locked {
		return errors.New("config: another gocoon-agent process is changing the configuration")
	}
	defer func() { _ = fileLock.Unlock() }()
	return saveAtomic(path, c)
}

func (c *Config) Redacted() string {
	cp := *c
	cp.fileSecrets = nil
	cp.envOverrides = nil
	redact := func(v *string) {
		if *v != "" {
			*v = redactToken(*v)
		}
	}
	redact(&cp.TelegramBotToken)
	redact(&cp.Providers.OpenRouter.APIKey)
	redact(&cp.Providers.Tavily.APIKey)
	redact(&cp.Providers.GiftAsset.APIKey)
	redact(&cp.Providers.Pinata.JWT)
	redact(&cp.Providers.X.APIKey)
	redact(&cp.Providers.X.APISecret)
	redact(&cp.Providers.X.AccessToken)
	redact(&cp.Providers.X.AccessSecret)
	b, _ := json.Marshal(cp)
	return string(b)
}

func redactToken(t string) string {
	if len(t) < 8 {
		return "…"
	}
	return t[:3] + "…" + t[len(t)-3:]
}

func decodeConfig(b []byte) (*Config, error) {
	var header struct {
		ConfigVersion int `json:"config_version"`
	}
	if err := json.Unmarshal(b, &header); err != nil {
		return nil, err
	}
	switch header.ConfigVersion {
	case ConfigVersion:

	case 1:

		var raw map[string]json.RawMessage
		if err := json.Unmarshal(b, &raw); err != nil {
			return nil, err
		}
		raw["config_version"] = json.RawMessage(strconv.Itoa(ConfigVersion))
		var err error
		b, err = json.Marshal(raw)
		if err != nil {
			return nil, fmt.Errorf("migrate config v1 to v%d: %w", ConfigVersion, err)
		}
	default:
		return nil, fmt.Errorf("unsupported config_version %d (supported: 1 and %d)", header.ConfigVersion, ConfigVersion)
	}
	var c Config
	dec := json.NewDecoder(strings.NewReader(string(b)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&c); err != nil {
		return nil, err
	}
	return &c, nil
}
