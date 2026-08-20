package config

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gofrs/flock"
	"github.com/stretchr/testify/require"
)

func TestSaveLoadRoundTrip(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	in := &Config{
		TelegramBotToken:   "123:ABC",
		SystemPrompt:       "you are a example",
		HistoryMaxMessages: 20,
		CocoonDataDir:      "/tmp/cocoon",
		Model:              "Qwen/Qwen3-32B",
	}
	require.NoError(t, Save(path, in))

	info, err := os.Stat(path)
	require.NoError(t, err)
	require.Equal(t, fs.FileMode(0o600), info.Mode().Perm(), "config must be 0600")

	out, err := Load(path)
	require.NoError(t, err)
	require.Equal(t, ConfigVersion, out.ConfigVersion)
	require.NotEmpty(t, out.CreatedAt)
	require.NotEmpty(t, out.UpdatedAt)
	requireTimeRFC3339(t, out.CreatedAt)
	requireTimeRFC3339(t, out.UpdatedAt)
	require.Equal(t, in, out)
}

func TestSaveRejectsConcurrentWriter(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	fileLock := flock.New(path + ".lock")
	locked, err := fileLock.TryLock()
	require.NoError(t, err)
	require.True(t, locked)
	t.Cleanup(func() { _ = fileLock.Unlock() })

	cfg := Default()
	err = Save(path, &cfg)
	require.ErrorContains(t, err, "another gocoon-agent process")
}

func TestLoadMissingFileReturnsTypedError(t *testing.T) {
	_, err := Load(filepath.Join(t.TempDir(), "nope.json"))
	require.ErrorIs(t, err, ErrConfigNotFound)
}

func TestLoadCorruptJSONFails(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	require.NoError(t, os.WriteFile(path, []byte("{not json"), 0o600))
	_, err := Load(path)
	require.Error(t, err)
	require.NotErrorIs(t, err, ErrConfigNotFound)
	require.Contains(t, err.Error(), "config: parse")
}

func TestExpandHome(t *testing.T) {
	home, err := os.UserHomeDir()
	require.NoError(t, err)
	got, err := ExpandHome("~/foo/bar")
	require.NoError(t, err)
	require.Equal(t, filepath.Join(home, "foo", "bar"), got)

	got2, err := ExpandHome("/abs/path")
	require.NoError(t, err)
	require.Equal(t, "/abs/path", got2)
}

func TestDefaultDir(t *testing.T) {
	home, err := os.UserHomeDir()
	require.NoError(t, err)
	require.Equal(t, filepath.Join(home, ".gocoon-agent"), DefaultDir())
}

func TestSaveCreatesParentDir(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "nested", "deep", "config.json")
	require.NoError(t, Save(path, &Config{TelegramBotToken: "123:ABC"}))
	_, err := os.Stat(path)
	require.NoError(t, err)
}

func TestRedactedString(t *testing.T) {
	c := &Config{
		TelegramBotToken: "123456789:ABCDEFGHIJKLMNOP",
		Providers: ProvidersConfig{
			Tavily: TavilyConfig{APIKey: "tvly-ABCDEFGHIJKLMNOP"},
		},
	}
	s := c.Redacted()
	var m map[string]any
	require.NoError(t, json.Unmarshal([]byte(s), &m))
	require.Equal(t, "123…NOP", m["telegram_bot_token"])
	providers := m["providers"].(map[string]any)
	tavily := providers["tavily"].(map[string]any)
	require.Equal(t, "tvl…NOP", tavily["api_key"])
	require.NotContains(t, s, "123456789:ABCDEFGHIJKLMNOP")
	require.NotContains(t, s, "tvly-ABCDEFGHIJKLMNOP")
}

func TestLoadMinimalConfigAppliesDefaults(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	require.NoError(t, os.WriteFile(path, []byte(`{"config_version":2,"telegram_bot_token":"123:ABC"}`), 0o600))

	got, err := Load(path)
	require.NoError(t, err)
	require.Equal(t, ConfigVersion, got.ConfigVersion)
	require.Equal(t, DefaultSystemPrompt, got.SystemPrompt)
	require.Equal(t, DefaultHistoryMaxMessages, got.HistoryMaxMessages)
	require.Equal(t, filepath.Join(DefaultDir(), "cocoon"), got.CocoonDataDir)
	require.Equal(t, DefaultModel, got.Model)
	require.True(t, got.DefaultToolsEnabled())
	require.Equal(t, HeartbeatDefaultIntervalMs, got.Heartbeat.IntervalMs)
	require.Equal(t, HeartbeatDefaultTimeoutMs, got.Heartbeat.TimeoutMs)
	require.Equal(t, HeartbeatDefaultPrompt, got.Heartbeat.Prompt)
}

func TestLoadVersion1MigratesInMemoryAndSavePersistsVersion2(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	original := []byte(`{
  "config_version": 1,
  "telegram_bot_token": "123:LEGACY",
  "system_prompt": "legacy prompt",
  "history_max_messages": 12,
  "cocoon_data_dir": "/tmp/legacy-cocoon",
  "model": "legacy-model",
  "max_tool_iterations": 4,
  "tools_enabled": true,
  "heartbeat": {"enabled": false, "interval_ms": 3600000, "timeout_ms": 300000}
}`)
	require.NoError(t, os.WriteFile(path, original, 0o600))

	got, err := Load(path)
	require.NoError(t, err)
	require.Equal(t, ConfigVersion, got.ConfigVersion)
	require.Equal(t, "123:LEGACY", got.TelegramBotToken)
	require.Equal(t, "legacy prompt", got.SystemPrompt)
	require.Equal(t, 12, got.HistoryMaxMessages)
	require.Equal(t, "/tmp/legacy-cocoon", got.CocoonDataDir)
	require.Equal(t, "legacy-model", got.Model)
	require.Equal(t, 4, got.MaxToolIterations)
	require.Equal(t, DefaultTemperature, got.Generation.Temperature)
	require.Equal(t, DefaultOpenRouterBaseURL, got.Providers.OpenRouter.BaseURL)

	stillLegacy, err := os.ReadFile(path)
	require.NoError(t, err)
	require.JSONEq(t, string(original), string(stillLegacy), "Load must not rewrite a secret-bearing config")

	require.NoError(t, Save(path, got))
	var header struct {
		ConfigVersion int `json:"config_version"`
	}
	raw, err := os.ReadFile(path)
	require.NoError(t, err)
	require.NoError(t, json.Unmarshal(raw, &header))
	require.Equal(t, ConfigVersion, header.ConfigVersion)
}

func TestValidateReportsMultipleFields(t *testing.T) {
	c := Default()
	c.TelegramBotToken = "bad"
	c.Model = ""
	c.HistoryMaxMessages = MaxHistoryMaxMessages + 1
	c.CocoonDataDir = ""
	c.Heartbeat.Enabled = true
	c.Heartbeat.IntervalMs = 1
	c.Heartbeat.TimeoutMs = -1
	c.Generation.Temperature = 1.1
	c.Providers.Tavily.APIKey = "bad-key"
	c.EnabledTools = []string{"memory_get", "memory_get", ""}

	err := c.Validate()
	require.Error(t, err)
	var validationErr *ValidationError
	require.ErrorAs(t, err, &validationErr)
	require.GreaterOrEqual(t, len(validationErr.Problems), 8)
	msg := err.Error()
	for _, want := range []string{
		"telegram_bot_token",
		"model",
		"history_max_messages",
		"cocoon_data_dir",
		"heartbeat.interval_ms",
		"heartbeat.timeout_ms",
		"generation.temperature",
		"providers.tavily.api_key",
		"enabled_tools",
	} {
		require.Contains(t, msg, want)
	}
}

func TestEnvOverridesSecretsButSaveDoesNotPersistThem(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	original := Default()
	original.TelegramBotToken = "123:FILE"
	original.Providers.Tavily.APIKey = "tvly-file"
	original.Providers.OpenRouter.APIKey = "openrouter-file"
	require.NoError(t, Save(path, &original))

	t.Setenv(secretEnvs[secretTelegram], "456:ENV")
	t.Setenv(secretEnvs[secretTavily], "tvly-env")
	t.Setenv(secretEnvs[secretOpenRouter], "openrouter-env")
	loaded, err := Load(path)
	require.NoError(t, err)
	require.Equal(t, "456:ENV", loaded.TelegramBotToken)
	require.Equal(t, "tvly-env", loaded.Providers.Tavily.APIKey)
	require.Equal(t, "openrouter-env", loaded.Providers.OpenRouter.APIKey)
	require.NoError(t, Save(path, loaded))

	t.Setenv(secretEnvs[secretTelegram], "")
	t.Setenv(secretEnvs[secretTavily], "")
	t.Setenv(secretEnvs[secretOpenRouter], "")
	reloaded, err := Load(path)
	require.NoError(t, err)
	require.Equal(t, "123:FILE", reloaded.TelegramBotToken)
	require.Equal(t, "tvly-file", reloaded.Providers.Tavily.APIKey)
	require.Equal(t, "openrouter-file", reloaded.Providers.OpenRouter.APIKey)

	raw, err := os.ReadFile(path)
	require.NoError(t, err)
	require.NotContains(t, string(raw), "456:ENV")
	require.NotContains(t, string(raw), "tvly-env")
	require.NotContains(t, string(raw), "openrouter-env")
}

func TestLoadRejectsUnknownFields(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	require.NoError(t, os.WriteFile(path, []byte(`{"config_version":2,"telegram_bot_token":"123:ABC","remote_endpoint":"https://example.com"}`), 0o600))
	_, err := Load(path)
	require.Error(t, err)
	require.Contains(t, err.Error(), "unknown field")
}

func TestTemperatureDefaultsAndValidatesRange(t *testing.T) {
	c := Default()
	require.Equal(t, float32(0.6), c.Generation.Temperature)
	for _, temperature := range []float32{0.2, 0.6, 1.0} {
		candidate := c
		candidate.TelegramBotToken = "123:ABC"
		candidate.Generation.Temperature = temperature
		require.NoError(t, candidate.Validate())
	}
}

func TestSaveAtomicKeepsPermissionsAndLeavesNoTempFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	cfg := Default()
	cfg.TelegramBotToken = "123:ABC"
	require.NoError(t, Save(path, &cfg))

	cfg.SystemPrompt = "updated"
	require.NoError(t, Save(path, &cfg))
	info, err := os.Stat(path)
	require.NoError(t, err)
	require.Equal(t, fs.FileMode(0o600), info.Mode().Perm())

	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	for _, entry := range entries {
		require.False(t, strings.HasPrefix(entry.Name(), ".config-"), "temporary save file left behind: %s", entry.Name())
	}
}

func requireTimeRFC3339(t *testing.T, value string) {
	t.Helper()
	_, err := time.Parse(time.RFC3339, value)
	require.NoError(t, err)
}
