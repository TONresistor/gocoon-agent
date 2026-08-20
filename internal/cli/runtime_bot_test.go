package cli

import (
	"testing"

	appruntime "github.com/TONresistor/gocoon-agent/internal/runtime"
)

var _ appruntime.Runtime = (*BotRuntime)(nil)

func TestBotRuntime_NewZeroState(t *testing.T) {
	br := NewBotRuntime(nil, RunOptions{}, nil, nil, nil)
	if br.Username() != "" {
		t.Errorf("Username before Start should be empty, got %q", br.Username())
	}
	if br.ToolCount() != 0 {
		t.Errorf("ToolCount before Start should be 0, got %d", br.ToolCount())
	}
	if br.PollerDone() != nil {
		t.Error("PollerDone before Start should be nil (poller not yet launched)")
	}
}
