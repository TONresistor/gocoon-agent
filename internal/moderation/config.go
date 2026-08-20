package moderation

import (
	"encoding/json"
	"fmt"
	"os"
)

const (
	ActionNothing = "nothing"
	ActionDelete  = "delete"
	ActionBan     = "ban"
	ActionMute    = "mute"
	ActionKick    = "kick"
	ActionPrompt  = "prompt"

	ModeActive = "active"
	ModeShadow = "shadow"

	MatchKeyword      = "keyword"
	MatchLink         = "link"
	MatchMedia        = "media"
	MatchForward      = "forward"
	MatchMentionFlood = "mention_flood"
	MatchLength       = "length"
	MatchFlood        = "flood"
	MatchRepeat       = "repeat"
)

type Config struct {
	Version int               `json:"version"`
	Groups  map[string]*Group `json:"groups"`
}

type Group struct {
	Enabled      bool    `json:"enabled"`
	Mode         string  `json:"mode"`
	ExemptAdmins bool    `json:"exempt_admins"`
	ExemptUsers  []int64 `json:"exempt_users"`
	Rules        []Rule  `json:"rules"`
}

type Rule struct {
	ID      string `json:"id"`
	Enabled bool   `json:"enabled"`
	Match   Match  `json:"match"`
	Action  Action `json:"action"`
}

type Match struct {
	Type   string          `json:"type"`
	Params json.RawMessage `json:"params"`
}

type Action struct {
	Type   string          `json:"type"`
	Params json.RawMessage `json:"params"`
}

type keywordParams struct {
	Words         []string `json:"words"`
	Regex         bool     `json:"regex"`
	CaseSensitive bool     `json:"case_sensitive"`
}

type linkParams struct {
	BlockDomains []string `json:"block_domains"`
	AllowDomains []string `json:"allow_domains"`
	BlockAll     bool     `json:"block_all"`
	BlockInvites bool     `json:"block_invites"`
}

type mediaParams struct {
	Types []string `json:"types"`
}

type mentionFloodParams struct {
	Max int `json:"max"`
}

type lengthParams struct {
	MaxChars int `json:"max_chars"`
}

type floodParams struct {
	MaxMsgs    int `json:"max_msgs"`
	PerSeconds int `json:"per_seconds"`
}

type repeatParams struct {
	Count int `json:"count"`
}

type promptParams struct {
	Prompt string `json:"prompt"`
}

type muteParams struct {
	Seconds int `json:"seconds"`
}

func loadFile(path string) (*Config, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("moderation: read %s: %w", path, err)
	}
	var cfg Config
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return nil, fmt.Errorf("moderation: parse %s: %w", path, err)
	}
	return &cfg, nil
}
