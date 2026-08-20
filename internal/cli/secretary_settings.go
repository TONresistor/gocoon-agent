package cli

import (
	"encoding/json"
	"os"
	"strings"
)

func secretaryEnabled(path string) bool {
	b, err := os.ReadFile(path)
	if err != nil {
		return true
	}
	var settings struct {
		Enabled *bool `json:"enabled"`
	}
	if json.Unmarshal(b, &settings) != nil || settings.Enabled == nil {
		return true
	}
	return *settings.Enabled
}

const secretaryInstructionsMax = 8 * 1024

func secretaryInstructions(path string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	if len(b) > secretaryInstructionsMax {
		b = b[:secretaryInstructionsMax]
	}
	return strings.TrimSpace(string(b))
}
