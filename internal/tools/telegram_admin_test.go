package tools

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/TONresistor/gocoon-agent/internal/toolcontext"
	"github.com/stretchr/testify/require"
)

type fakeAPICaller struct {
	gotMethod string
	gotParams map[string]any
	result    []byte
	err       error
}

func (f *fakeAPICaller) CallAPI(ctx context.Context, method string, params map[string]any) ([]byte, error) {
	f.gotMethod = method
	f.gotParams = params
	if f.err != nil {
		return nil, f.err
	}
	if f.result == nil {
		return []byte(`true`), nil
	}
	return f.result, nil
}

func TestTelegramAdmin_DispatchesAllowedMethod(t *testing.T) {
	caller := &fakeAPICaller{result: []byte(`{"status":"member"}`)}
	tool := NewTelegramAdmin(caller)

	out, err := tool.Execute(context.Background(), json.RawMessage(`{
		"method": "getChatMember",
		"params": {"chat_id": -100123, "user_id": 42}
	}`))
	require.NoError(t, err)
	require.Equal(t, "getChatMember", caller.gotMethod)
	require.Equal(t, float64(-100123), caller.gotParams["chat_id"])
	require.Equal(t, float64(42), caller.gotParams["user_id"])
	require.Contains(t, out, `"ok":true`)
	require.Contains(t, out, `"method":"getChatMember"`)
	require.Contains(t, out, `"status":"member"`)
}

func TestTelegramAdmin_RejectsUnknownMethod(t *testing.T) {
	caller := &fakeAPICaller{}
	tool := NewTelegramAdmin(caller)

	_, err := tool.Execute(context.Background(), json.RawMessage(`{
		"method": "deleteAccount",
		"params": {}
	}`))
	require.Error(t, err)
	require.Contains(t, err.Error(), "is not allowed")
	require.Empty(t, caller.gotMethod, "caller must not be invoked for denied methods")
}

func TestTelegramAdmin_RejectsBusinessConnectionIDSmuggling(t *testing.T) {
	caller := &fakeAPICaller{}
	tool := NewTelegramAdmin(caller)

	_, err := tool.Execute(context.Background(), json.RawMessage(`{
		"method": "getChat",
		"params": {"chat_id": 123, "business_connection_id": "stolen"}
	}`))
	require.Error(t, err)
	require.Contains(t, err.Error(), "business_connection_id is not allowed")
	require.Empty(t, caller.gotMethod, "caller must not be invoked when smuggling detected")
}

func TestTelegramAdmin_BadArgs(t *testing.T) {
	caller := &fakeAPICaller{}
	tool := NewTelegramAdmin(caller)

	_, err := tool.Execute(context.Background(), json.RawMessage(`not-json`))
	require.Error(t, err)
	require.Contains(t, err.Error(), "invalid arguments")
}

func TestTelegramAdmin_PropagatesCallerError(t *testing.T) {
	caller := &fakeAPICaller{err: errors.New("HTTP 400 chat not found")}
	tool := NewTelegramAdmin(caller)

	_, err := tool.Execute(context.Background(), json.RawMessage(`{
		"method": "banChatMember",
		"params": {"chat_id": -100123, "user_id": 42}
	}`))
	require.Error(t, err)
	require.Contains(t, err.Error(), "HTTP 400 chat not found")
}

func TestTelegramAdmin_SpecEnumMatchesAllowlist(t *testing.T) {
	tool := NewTelegramAdmin(&fakeAPICaller{})
	spec := tool.Spec()
	params := spec.Function.Parameters.(map[string]any)
	props := params["properties"].(map[string]any)
	methodProp := props["method"].(map[string]any)
	enum := methodProp["enum"].([]string)

	require.Len(t, enum, len(telegramAdminMethods),
		"spec enum drift: %d advertised vs %d allow-listed", len(enum), len(telegramAdminMethods))
	for _, m := range enum {
		require.True(t, TelegramAdminMethodAllowed(m), "spec advertises non-allowed method %q", m)
	}
}

func TestTelegramAdminMethodAllowed_KnownMethods(t *testing.T) {
	cases := []struct {
		method string
		want   bool
	}{
		{"banChatMember", true},
		{"unbanChatMember", true},
		{"deleteMessage", true},
		{"getChatMember", true},
		{"getChatAdministrators", true},
		{"getChat", true},
		{"pinChatMessage", true},
		{"unpinChatMessage", true},
		{"setChatTitle", true},
		{"setChatDescription", true},
		{"createChatInviteLink", true},
		{"revokeChatInviteLink", true},

		{"restrictChatMember", false},
		{"approveChatJoinRequest", false},
		{"declineChatJoinRequest", false},
		{"unpinAllChatMessages", false},
		{"promoteChatMember", false},
		{"leaveChat", false},

		{"logOut", false},
		{"close", false},
		{"getManagedBotToken", false},

		{"randomMethodName", false},
		{"", false},
	}
	for _, c := range cases {
		require.Equal(t, c.want, TelegramAdminMethodAllowed(c.method), "method=%q", c.method)
	}
}

func TestTelegramAdmin_ModerationContextBindsDeleteAndBanTargets(t *testing.T) {
	caller := &fakeAPICaller{}
	tool := NewTelegramAdmin(caller)
	ctx := toolcontext.WithModerationTarget(context.Background(), toolcontext.ModerationTarget{
		ChatID: -100, MessageID: 55, AuthorID: 7,
	})

	_, err := tool.Execute(ctx, json.RawMessage(`{"method":"deleteMessage","params":{"chat_id":-100,"message_id":55}}`))
	require.NoError(t, err)
	_, err = tool.Execute(ctx, json.RawMessage(`{"method":"banChatMember","params":{"chat_id":-100,"user_id":7}}`))
	require.NoError(t, err)

	_, err = tool.Execute(ctx, json.RawMessage(`{"method":"deleteMessage","params":{"chat_id":-200,"message_id":55}}`))
	require.ErrorContains(t, err, "moderation target")
	_, err = tool.Execute(ctx, json.RawMessage(`{"method":"banChatMember","params":{"chat_id":-100,"user_id":99}}`))
	require.ErrorContains(t, err, "moderation target")
	_, err = tool.Execute(ctx, json.RawMessage(`{"method":"getChat","params":{"chat_id":-100}}`))
	require.ErrorContains(t, err, "moderation context")
}
