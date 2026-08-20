package access

import (
	"encoding/json"
	"fmt"
	"os"
)

const (
	ModeOff       = "off"
	ModeAllowlist = "allowlist"
	ModeAll       = "all"

	Version = 1
)

type Policy struct {
	Version int       `json:"version"`
	DM      Gate      `json:"dm"`
	Group   GroupGate `json:"group"`
	Rate    RateCfg   `json:"rate"`
}

type Gate struct {
	Mode string `json:"mode"`
}

type GroupGate struct {
	Mode string `json:"mode"`

	Groups []int64 `json:"groups"`
}

type RateCfg struct {
	PerUserHour int `json:"per_user_hour"`
}

func loadFile(path string) (*Policy, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("access: read %s: %w", path, err)
	}
	var p Policy
	if err := json.Unmarshal(raw, &p); err != nil {
		return nil, fmt.Errorf("access: parse %s: %w", path, err)
	}
	return &p, nil
}
