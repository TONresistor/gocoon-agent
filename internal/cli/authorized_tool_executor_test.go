package cli

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/sashabaranov/go-openai"
	"github.com/stretchr/testify/require"

	"github.com/TONresistor/gocoon-agent/internal/tools"
	"github.com/TONresistor/gocoon-agent/internal/tools/permissions"
)

type callbackProbeTool struct{ calls int }

func (*callbackProbeTool) Name() string      { return "ton_send" }
func (*callbackProbeTool) Tags() []string    { return []string{"ton", "write"} }
func (*callbackProbeTool) Spec() openai.Tool { return openai.Tool{} }
func (t *callbackProbeTool) Execute(context.Context, json.RawMessage) (string, error) {
	t.calls++
	return `{"sent":true}`, nil
}

func TestAuthorizedToolExecutorEnforcesCallbackPermissions(t *testing.T) {
	toolRegistry := tools.NewRegistry()
	probe := &callbackProbeTool{}
	toolRegistry.Register(probe)
	permissionRegistry := permissions.NewFromDefaults()
	executor := authorizedToolExecutor{tools: toolRegistry, permissions: permissionRegistry}
	ownerDM := permissions.Context{Surface: permissions.WhereDM, IsOwner: true}
	ownerGroup := permissions.Context{Surface: permissions.WhereGroup, IsOwner: true}
	heartbeat := permissions.Context{Surface: permissions.WhereHeartbeat, IsOwner: true}

	_, err := executor.ExecuteAuthorized(context.Background(), ownerDM, "ton_send", nil)
	require.ErrorContains(t, err, "not allowed")
	require.Zero(t, probe.calls, "disabled tool must not execute")

	require.NoError(t, permissionRegistry.Set("ton_send", permissions.Permission{
		Enabled: true, Admin: permissions.WhereDM,
	}))
	for _, denied := range []permissions.Context{ownerGroup, heartbeat} {
		_, err = executor.ExecuteAuthorized(context.Background(), denied, "ton_send", nil)
		require.ErrorContains(t, err, "not allowed")
	}
	require.Zero(t, probe.calls, "non-DM callbacks must not execute")

	result, err := executor.ExecuteAuthorized(context.Background(), ownerDM, "ton_send", nil)
	require.NoError(t, err)
	require.JSONEq(t, `{"sent":true}`, result)
	require.Equal(t, 1, probe.calls)
}
