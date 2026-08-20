package tools

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestTelegramGifts_DispatchesAllowedMethod(t *testing.T) {
	caller := &fakeAPICaller{result: []byte(`{"amount":250}`)}
	tool := NewTelegramGifts(caller)

	out, err := tool.Execute(context.Background(), json.RawMessage(`{
		"method": "getMyStarBalance",
		"params": {}
	}`))
	require.NoError(t, err)
	require.Equal(t, "getMyStarBalance", caller.gotMethod)
	require.Contains(t, out, `"ok":true`)
	require.Contains(t, out, `"method":"getMyStarBalance"`)
	require.Contains(t, out, `"amount":250`)
}

func TestTelegramGifts_PassesSendGiftParams(t *testing.T) {
	caller := &fakeAPICaller{}
	tool := NewTelegramGifts(caller)

	_, err := tool.Execute(context.Background(), json.RawMessage(`{
		"method": "sendGift",
		"params": {"gift_id": "5170233102089322756", "user_id": 42}
	}`))
	require.NoError(t, err)
	require.Equal(t, "sendGift", caller.gotMethod)
	require.Equal(t, "5170233102089322756", caller.gotParams["gift_id"])
	require.Equal(t, float64(42), caller.gotParams["user_id"])
}

func TestTelegramGifts_RejectsUnknownMethod(t *testing.T) {
	caller := &fakeAPICaller{}
	tool := NewTelegramGifts(caller)

	_, err := tool.Execute(context.Background(), json.RawMessage(`{
		"method": "transferGift",
		"params": {}
	}`))
	require.Error(t, err)
	require.Contains(t, err.Error(), "is not allowed")
	require.Empty(t, caller.gotMethod, "caller must not be invoked for denied methods")
}

func TestTelegramGifts_RejectsBusinessConnectionIDSmuggling(t *testing.T) {
	caller := &fakeAPICaller{}
	tool := NewTelegramGifts(caller)

	_, err := tool.Execute(context.Background(), json.RawMessage(`{
		"method": "getUserGifts",
		"params": {"user_id": 42, "business_connection_id": "stolen"}
	}`))
	require.Error(t, err)
	require.Contains(t, err.Error(), "business_connection_id is not allowed")
	require.Empty(t, caller.gotMethod)
}

func TestTelegramGifts_BadArgs(t *testing.T) {
	tool := NewTelegramGifts(&fakeAPICaller{})
	_, err := tool.Execute(context.Background(), json.RawMessage(`not-json`))
	require.Error(t, err)
	require.Contains(t, err.Error(), "invalid arguments")
}

func TestTelegramGifts_PropagatesCallerError(t *testing.T) {
	caller := &fakeAPICaller{err: errors.New("HTTP 400 BALANCE_TOO_LOW")}
	tool := NewTelegramGifts(caller)

	_, err := tool.Execute(context.Background(), json.RawMessage(`{
		"method": "sendGift",
		"params": {"gift_id": "x", "user_id": 1}
	}`))
	require.Error(t, err)
	require.Contains(t, err.Error(), "BALANCE_TOO_LOW")
}

func TestTelegramGifts_SpecEnumMatchesAllowlist(t *testing.T) {
	tool := NewTelegramGifts(&fakeAPICaller{})
	spec := tool.Spec()
	params := spec.Function.Parameters.(map[string]any)
	props := params["properties"].(map[string]any)
	methodProp := props["method"].(map[string]any)
	enum := methodProp["enum"].([]string)

	require.Len(t, enum, len(telegramGiftsMethods),
		"spec enum drift: %d advertised vs %d allow-listed", len(enum), len(telegramGiftsMethods))
	for _, m := range enum {
		require.True(t, TelegramGiftsMethodAllowed(m), "spec advertises non-allowed method %q", m)
	}
}
