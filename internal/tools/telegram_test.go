package tools

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/TONresistor/gocoon-agent/internal/bot"
	"github.com/TONresistor/gocoon-agent/internal/toolcontext"
	"github.com/TONresistor/gocoon-agent/internal/tools/permissions"
	"github.com/stretchr/testify/require"
)

type fakeTelegramDispatcher struct {
	sent          []string
	sentChatIDs   []int64
	keyboardSent  []bot.Button
	keyboardChat  int64
	guestQueryID  string
	guestText     string
	guestKeyboard []bot.Button
}

func (f *fakeTelegramDispatcher) Send(ctx context.Context, chatID int64, text string, replyToMessageID int) error {
	f.sent = append(f.sent, text)
	f.sentChatIDs = append(f.sentChatIDs, chatID)
	return nil
}

func (f *fakeTelegramDispatcher) SendWithKeyboard(ctx context.Context, chatID int64, text string, keyboard [][]bot.Button, replyToMessageID int) (int, error) {
	f.keyboardChat = chatID
	if len(keyboard) > 0 {
		f.keyboardSent = keyboard[0]
	}
	return 42, nil
}

func (f *fakeTelegramDispatcher) AnswerGuestQueryWithKeyboard(ctx context.Context, queryID, text string, keyboard [][]bot.Button) (string, error) {
	f.guestQueryID = queryID
	f.guestText = text
	if len(keyboard) > 0 {
		f.guestKeyboard = keyboard[0]
	}
	return "inline_42", nil
}

type fakePendingActionStore struct {
	inline []struct {
		id   string
		data string
		tool string
		args string
	}
}

func (f *fakePendingActionStore) SetPendingAction(ctx context.Context, chatID, messageID int64, buttonData, toolName string, toolArgs json.RawMessage) error {
	return nil
}

func (f *fakePendingActionStore) SetPendingInlineAction(ctx context.Context, inlineMessageID, buttonData, toolName string, toolArgs json.RawMessage) error {
	f.inline = append(f.inline, struct {
		id   string
		data string
		tool string
		args string
	}{inlineMessageID, buttonData, toolName, string(toolArgs)})
	return nil
}

func TestTelegramSendMessage_GuestButtonsUseAnswerGuestQuery(t *testing.T) {
	dispatcher := &fakeTelegramDispatcher{}
	store := &fakePendingActionStore{}
	tool := NewTelegramSendMessage(dispatcher, store)

	ctx := toolcontext.WithPermission(context.Background(), permissions.Context{Surface: permissions.WhereGroup, IsOwner: true})
	out, err := tool.Execute(ctx, json.RawMessage(`{
		"guest_query_id": "guest_q",
		"text": "Choose",
		"buttons": [[
			{"text": "Yes", "data": "y", "action": {"tool": "memory_set", "args": {"key": "k"}}},
			{"text": "No", "data": "n"}
		]]
	}`))
	require.NoError(t, err)
	require.Contains(t, out, `"guest":true`)
	require.Equal(t, "guest_q", dispatcher.guestQueryID)
	require.Equal(t, "Choose", dispatcher.guestText)
	require.Equal(t, []bot.Button{{Text: "Yes", Data: "y"}, {Text: "No", Data: "n"}}, dispatcher.guestKeyboard)
	require.Len(t, store.inline, 1)
	require.Equal(t, "inline_42", store.inline[0].id)
	require.Equal(t, "y", store.inline[0].data)
	require.Equal(t, "memory_set", store.inline[0].tool)
}

func TestTelegramSendMessage_AcceptsEncodedButtonObjects(t *testing.T) {
	dispatcher := &fakeTelegramDispatcher{}
	tool := NewTelegramSendMessage(dispatcher, nil)

	ctx := toolcontext.WithPermission(context.Background(), permissions.Context{Surface: permissions.WhereDM, IsOwner: true})
	_, err := tool.Execute(ctx, json.RawMessage(`{
		"chat_id": "123",
		"text": "Choose",
		"buttons": [
			["{\"text\":\"Yes\",\"data\":\"y\"}"],
			["{\"text\":\"No\",\"data\":\"n\"}"]
		]
	}`))
	require.NoError(t, err)
	require.Equal(t, []bot.Button{{Text: "Yes", Data: "y"}}, dispatcher.keyboardSent)
}

func TestTelegramSendMessage_NonOwnerIsBoundToCurrentGroupChat(t *testing.T) {
	dispatcher := &fakeTelegramDispatcher{}
	tool := NewTelegramSendMessage(dispatcher, nil)
	ctx := toolcontext.WithPermission(context.Background(), permissions.Context{Surface: permissions.WhereGroup})
	ctx = toolcontext.WithTelegramDestination(ctx, toolcontext.TelegramDestination{ChatID: -100, Bound: true})

	_, err := tool.Execute(ctx, json.RawMessage(`{"chat_id":"42","text":"redirected"}`))
	require.ErrorContains(t, err, "current conversation")
	require.Empty(t, dispatcher.sent)

	_, err = tool.Execute(ctx, json.RawMessage(`{"chat_id":"-100","text":"local"}`))
	require.NoError(t, err)
	require.Equal(t, []int64{-100}, dispatcher.sentChatIDs)
}

func TestTelegramSendMessage_NonOwnerGuestCannotForgeQueryID(t *testing.T) {
	dispatcher := &fakeTelegramDispatcher{}
	tool := NewTelegramSendMessage(dispatcher, nil)
	ctx := toolcontext.WithPermission(context.Background(), permissions.Context{Surface: permissions.WhereGroup})
	ctx = toolcontext.WithTelegramDestination(ctx, toolcontext.TelegramDestination{GuestQueryID: "guest_current", IsGuest: true, Bound: true})
	buttons := `[[{"text":"A","data":"a"}]]`

	_, err := tool.Execute(ctx, json.RawMessage(`{"guest_query_id":"guest_forged","text":"pick","buttons":`+buttons+`}`))
	require.ErrorContains(t, err, "current guest query")
	require.Empty(t, dispatcher.guestQueryID)

	_, err = tool.Execute(ctx, json.RawMessage(`{"guest_query_id":"guest_current","text":"pick","buttons":`+buttons+`}`))
	require.NoError(t, err)
	require.Equal(t, "guest_current", dispatcher.guestQueryID)
}

func TestTelegramSendMessage_NonOwnerCannotCreateDirectActionButtons(t *testing.T) {
	dispatcher := &fakeTelegramDispatcher{}
	store := &fakePendingActionStore{}
	tool := NewTelegramSendMessage(dispatcher, store)
	ctx := toolcontext.WithPermission(context.Background(), permissions.Context{Surface: permissions.WhereGroup, IsPeople: true})
	ctx = toolcontext.WithTelegramDestination(ctx, toolcontext.TelegramDestination{ChatID: -100, Bound: true})

	_, err := tool.Execute(ctx, json.RawMessage(`{
		"chat_id":"-100","text":"confirm","buttons":[[
			{"text":"Yes","data":"yes","action":{"tool":"ton_send","args":{"to":"UQ...","amount":"1"}}}
		]]
	}`))
	require.ErrorContains(t, err, "direct action buttons require the owner")
	require.Empty(t, dispatcher.keyboardSent)
}

func TestTelegramSendMessage_OwnerMayTargetAnotherChat(t *testing.T) {
	dispatcher := &fakeTelegramDispatcher{}
	tool := NewTelegramSendMessage(dispatcher, nil)
	ctx := toolcontext.WithPermission(context.Background(), permissions.Context{Surface: permissions.WhereDM, IsOwner: true})
	ctx = toolcontext.WithTelegramDestination(ctx, toolcontext.TelegramDestination{ChatID: 42, Bound: true})

	_, err := tool.Execute(ctx, json.RawMessage(`{"chat_id":"777","text":"operator broadcast"}`))
	require.NoError(t, err)
	require.Equal(t, []int64{777}, dispatcher.sentChatIDs)
}
