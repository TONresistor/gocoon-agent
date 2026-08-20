package config

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

func saveAtomic(path string, c *Config) error {
	if c == nil {
		return fmt.Errorf("config: nil config")
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("config: mkdir: %w", err)
	}

	effective := *c
	effective.ApplyDefaults()
	effective.updateMetadata(time.Now().UTC())
	if err := effective.Validate(); err != nil {
		return err
	}

	persisted := effective
	restoreSecret := func(name string, dst *string) {
		if effective.envOverrides != nil && effective.envOverrides[name] {
			*dst = effective.fileSecrets[name]
		}
	}
	restoreSecret(secretTelegram, &persisted.TelegramBotToken)
	restoreSecret(secretOpenRouter, &persisted.Providers.OpenRouter.APIKey)
	restoreSecret(secretTavily, &persisted.Providers.Tavily.APIKey)
	restoreSecret(secretGiftAsset, &persisted.Providers.GiftAsset.APIKey)
	restoreSecret(secretPinata, &persisted.Providers.Pinata.JWT)
	restoreSecret(secretXAPIKey, &persisted.Providers.X.APIKey)
	restoreSecret(secretXAPISecret, &persisted.Providers.X.APISecret)
	restoreSecret(secretXToken, &persisted.Providers.X.AccessToken)
	restoreSecret(secretXSecret, &persisted.Providers.X.AccessSecret)
	persisted.fileSecrets = nil
	persisted.envOverrides = nil

	b, err := json.MarshalIndent(&persisted, "", "  ")
	if err != nil {
		return fmt.Errorf("config: marshal: %w", err)
	}
	b = append(b, '\n')

	tmp, err := os.CreateTemp(dir, ".config-*.tmp")
	if err != nil {
		return fmt.Errorf("config: temp %s: %w", dir, err)
	}
	tmpName := tmp.Name()
	defer func() {
		_ = os.Remove(tmpName)
	}()

	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("config: chmod %s: %w", tmpName, err)
	}
	if _, err := tmp.Write(b); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("config: write %s: %w", tmpName, err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("config: fsync %s: %w", tmpName, err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("config: close %s: %w", tmpName, err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		return fmt.Errorf("config: rename %s: %w", path, err)
	}
	syncDir(dir)

	*c = effective
	return nil
}

func (c *Config) updateMetadata(now time.Time) {
	if c.ConfigVersion == 0 {
		c.ConfigVersion = ConfigVersion
	}
	stamp := now.Format(time.RFC3339)
	if c.CreatedAt == "" {
		c.CreatedAt = stamp
	}
	c.UpdatedAt = stamp
}

func syncDir(dir string) {
	f, err := os.Open(dir)
	if err != nil {
		return
	}
	defer func() { _ = f.Close() }()
	_ = f.Sync()
}
