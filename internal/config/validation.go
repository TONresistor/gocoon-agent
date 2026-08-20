package config

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"
)

const (
	MinHistoryMaxMessages = 1
	MaxHistoryMaxMessages = 1000

	MinMaxToolIterations = 1
	MaxMaxToolIterations = 50

	MinTemperature = float32(0.2)
	MaxTemperature = float32(1.0)
)

type ValidationError struct {
	Problems []string
}

func (e *ValidationError) Error() string {
	return "invalid config: " + strings.Join(e.Problems, "; ")
}

func (c Config) Validate() error {
	var problems []string

	if c.ConfigVersion != ConfigVersion {
		problems = append(problems, fmt.Sprintf("config_version must be %d", ConfigVersion))
	}
	if err := validateTelegramBotToken(c.TelegramBotToken); err != nil {
		problems = append(problems, "telegram_bot_token "+err.Error())
	}
	if strings.TrimSpace(c.Model) == "" {
		problems = append(problems, "model must not be empty")
	}
	if c.HistoryMaxMessages < MinHistoryMaxMessages || c.HistoryMaxMessages > MaxHistoryMaxMessages {
		problems = append(problems, fmt.Sprintf("history_max_messages must be between %d and %d", MinHistoryMaxMessages, MaxHistoryMaxMessages))
	}
	if c.MaxToolIterations < MinMaxToolIterations || c.MaxToolIterations > MaxMaxToolIterations {
		problems = append(problems, fmt.Sprintf("max_tool_iterations must be between %d and %d", MinMaxToolIterations, MaxMaxToolIterations))
	}
	if c.Generation.Temperature < MinTemperature || c.Generation.Temperature > MaxTemperature {
		problems = append(problems, fmt.Sprintf("generation.temperature must be between %.1f and %.1f", MinTemperature, MaxTemperature))
	}
	if strings.TrimSpace(c.CocoonDataDir) == "" {
		problems = append(problems, "cocoon_data_dir must not be empty")
	} else if _, err := ExpandHome(c.CocoonDataDir); err != nil {
		problems = append(problems, "cocoon_data_dir must be expandable: "+err.Error())
	}
	if c.Heartbeat.Enabled && c.Heartbeat.IntervalMs < 60_000 {
		problems = append(problems, "heartbeat.interval_ms must be at least 60000 when heartbeat is enabled")
	}
	if c.Heartbeat.TimeoutMs <= 0 {
		problems = append(problems, "heartbeat.timeout_ms must be greater than 0")
	}
	if c.Providers.Tavily.APIKey != "" && !strings.HasPrefix(c.Providers.Tavily.APIKey, "tvly-") {
		problems = append(problems, "providers.tavily.api_key must be empty or start with tvly-")
	}
	for name, value := range map[string]string{
		"providers.openrouter.base_url":  c.Providers.OpenRouter.BaseURL,
		"providers.giftasset.base_url":   c.Providers.GiftAsset.BaseURL,
		"providers.dexscreener.base_url": c.Providers.DexScreener.BaseURL,
	} {
		if err := validateHTTPURL(value); err != nil {
			problems = append(problems, name+" "+err.Error())
		}
	}
	if duplicates := duplicateEnabledTools(c.EnabledTools); len(duplicates) > 0 {
		problems = append(problems, "enabled_tools contains duplicates: "+strings.Join(duplicates, ", "))
	}
	for _, tool := range c.EnabledTools {
		if strings.TrimSpace(tool) == "" {
			problems = append(problems, "enabled_tools must not contain empty names")
			break
		}
	}

	if len(problems) > 0 {
		return &ValidationError{Problems: problems}
	}
	return nil
}

func validateHTTPURL(value string) error {
	u, err := url.ParseRequestURI(strings.TrimSpace(value))
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return fmt.Errorf("must be an absolute http(s) URL")
	}
	return nil
}

func validateTelegramBotToken(token string) error {
	token = strings.TrimSpace(token)
	if token == "" {
		return fmt.Errorf("must not be empty")
	}
	id, secret, ok := strings.Cut(token, ":")
	if !ok || id == "" || secret == "" {
		return fmt.Errorf("must have format id:token")
	}
	if _, err := strconv.ParseInt(id, 10, 64); err != nil {
		return fmt.Errorf("id must be numeric")
	}
	if strings.ContainsAny(secret, " \t\r\n") {
		return fmt.Errorf("token must not contain whitespace")
	}
	return nil
}

func duplicateEnabledTools(tools []string) []string {
	seen := make(map[string]struct{}, len(tools))
	duplicates := make([]string, 0)
	duplicateSeen := make(map[string]struct{})
	for _, tool := range tools {
		if _, ok := seen[tool]; ok {
			if _, already := duplicateSeen[tool]; !already {
				duplicates = append(duplicates, tool)
				duplicateSeen[tool] = struct{}{}
			}
			continue
		}
		seen[tool] = struct{}{}
	}
	return duplicates
}
