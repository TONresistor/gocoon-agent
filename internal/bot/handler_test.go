package bot

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/TONresistor/gocoon-agent/internal/access"
	"github.com/TONresistor/gocoon-agent/internal/toolcontext"
	"github.com/TONresistor/gocoon-agent/internal/tools/permissions"
)

type testAllowlist map[int64]bool

func (a testAllowlist) Contains(userID int64) bool { return a[userID] }

func callbackAccessEngine(t *testing.T, dmMode, groupMode string, rate int) *access.Engine {
	t.Helper()
	path := filepath.Join(t.TempDir(), "access.json")
	body, err := json.Marshal(map[string]any{
		"version": 1,
		"dm":      map[string]any{"mode": dmMode},
		"group":   map[string]any{"mode": groupMode},
		"rate":    map[string]any{"per_user_hour": rate},
	})
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(path, body, 0o600))
	return access.NewEngine(path, nil)
}

type fakeStore struct {
	mu          sync.Mutex
	appended    []appendCall
	recent      []Message
	thinking    map[int64]bool
	adminChatID int64
	businessID  string
	pending     map[pendingKey]PendingAction
	inlinePend  map[inlinePendingKey]PendingAction
}

type appendCall struct {
	SessionKey string
	Role       Role
	Content    string
}

func (f *fakeStore) Append(ctx context.Context, sessionKey string, role Role, content string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.appended = append(f.appended, appendCall{sessionKey, role, content})
	return nil
}
func (f *fakeStore) Recent(ctx context.Context, sessionKey string, n int) ([]Message, error) {
	return f.recent, nil
}
func (f *fakeStore) GetAdminChatID(ctx context.Context) (int64, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.adminChatID == 0 {
		return 0, false, nil
	}
	return f.adminChatID, true, nil
}
func (f *fakeStore) SetBusinessConnection(ctx context.Context, id string, userID, userChatID int64, isEnabled bool) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if isEnabled {
		f.businessID = id
	} else {
		f.businessID = ""
	}
	return nil
}
func (f *fakeStore) GetBusinessConnectionID(ctx context.Context) (string, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.businessID == "" {
		return "", false, nil
	}
	return f.businessID, true, nil
}
func (f *fakeStore) DeleteBusinessConnection(ctx context.Context) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	deleted := f.businessID != ""
	f.businessID = ""
	return deleted, nil
}
func (f *fakeStore) Clear(ctx context.Context, sessionKey string) (int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := int64(0)
	kept := f.appended[:0]
	for _, m := range f.appended {
		if m.SessionKey == sessionKey {
			n++
			continue
		}
		kept = append(kept, m)
	}
	f.appended = kept
	return n, nil
}
func (f *fakeStore) GetThinking(ctx context.Context, userID int64) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.thinking == nil {
		return true, nil
	}
	v, ok := f.thinking[userID]
	if !ok {
		return true, nil
	}
	return v, nil
}
func (f *fakeStore) SetThinking(ctx context.Context, userID int64, on bool) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.thinking == nil {
		f.thinking = map[int64]bool{}
	}
	f.thinking[userID] = on
	return nil
}

type pendingKey struct {
	ChatID    int64
	MessageID int64
	Data      string
}

type inlinePendingKey struct {
	InlineMessageID string
	Data            string
}

func (f *fakeStore) SetPendingAction(ctx context.Context, chatID, messageID int64, buttonData, toolName string, toolArgs json.RawMessage) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.pending == nil {
		f.pending = map[pendingKey]PendingAction{}
	}
	f.pending[pendingKey{chatID, messageID, buttonData}] = PendingAction{ToolName: toolName, ToolArgs: toolArgs}
	return nil
}
func (f *fakeStore) GetPendingAction(ctx context.Context, chatID, messageID int64, buttonData string) (PendingAction, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	pa, ok := f.pending[pendingKey{chatID, messageID, buttonData}]
	return pa, ok, nil
}
func (f *fakeStore) DeletePendingActionsByMessage(ctx context.Context, chatID, messageID int64) (int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var n int64
	for k := range f.pending {
		if k.ChatID == chatID && k.MessageID == messageID {
			delete(f.pending, k)
			n++
		}
	}
	return n, nil
}
func (f *fakeStore) SetPendingInlineAction(ctx context.Context, inlineMessageID, buttonData, toolName string, toolArgs json.RawMessage) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.inlinePend == nil {
		f.inlinePend = map[inlinePendingKey]PendingAction{}
	}
	f.inlinePend[inlinePendingKey{inlineMessageID, buttonData}] = PendingAction{ToolName: toolName, ToolArgs: toolArgs}
	return nil
}
func (f *fakeStore) GetPendingInlineAction(ctx context.Context, inlineMessageID, buttonData string) (PendingAction, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	pa, ok := f.inlinePend[inlinePendingKey{inlineMessageID, buttonData}]
	return pa, ok, nil
}
func (f *fakeStore) DeletePendingInlineActions(ctx context.Context, inlineMessageID string) (int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var n int64
	for k := range f.inlinePend {
		if k.InlineMessageID == inlineMessageID {
			delete(f.inlinePend, k)
			n++
		}
	}
	return n, nil
}

type fakeReasoner struct {
	reply string
	err   error
	got   struct {
		system  string
		history []Message
		perm    permissions.Context
	}
}

func (r *fakeReasoner) Chat(ctx context.Context, perm permissions.Context, system string, history []Message) (string, error) {
	r.got.system = system
	r.got.history = history
	r.got.perm = perm
	return r.reply, r.err
}

type fakeToolExecutor struct {
	result string
	err    error
	got    struct {
		name      string
		args      json.RawMessage
		perm      permissions.Context
		confirmed bool
	}
}

type countingTranscriber struct {
	calls int
	text  string
}

func (t *countingTranscriber) Transcribe(context.Context, string) (string, error) {
	t.calls++
	return t.text, nil
}

func (e *fakeToolExecutor) ExecuteAuthorized(ctx context.Context, perm permissions.Context, name string, args json.RawMessage) (string, error) {
	e.got.name = name
	e.got.args = args
	e.got.perm = perm
	e.got.confirmed = toolcontext.ConfirmedAction(ctx, name)
	return e.result, e.err
}

type fakeSender struct {
	mu            sync.Mutex
	sent          []sendCall
	typingOn      []int64
	guestSent     []guestSendCall
	businessSent  []businessSendCall
	keyboardSent  []keyboardCall
	guestKeyboard []guestKeyboardCall
	cbAnswered    []cbAnswerCall
	edits         []editCall
	inlineEdits   []inlineEditCall
	nextMessageID int
}
type sendCall struct {
	ChatID    int64
	Text      string
	ReplyToID int
}
type guestSendCall struct {
	QueryID string
	Text    string
}
type businessSendCall struct {
	ConnectionID string
	ChatID       int64
	Text         string
	ReplyToID    int
}

func (s *fakeSender) Send(ctx context.Context, chatID int64, text string, replyToMessageID int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sent = append(s.sent, sendCall{chatID, text, replyToMessageID})
	return nil
}
func (s *fakeSender) Typing(ctx context.Context, chatID int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.typingOn = append(s.typingOn, chatID)
	return nil
}
func (s *fakeSender) AnswerGuestQuery(ctx context.Context, queryID, text string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.guestSent = append(s.guestSent, guestSendCall{queryID, text})
	return nil
}
func (s *fakeSender) SendBusiness(ctx context.Context, businessConnectionID string, chatID int64, text string, replyToMessageID int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.businessSent = append(s.businessSent, businessSendCall{businessConnectionID, chatID, text, replyToMessageID})
	return nil
}

type keyboardCall struct {
	ChatID    int64
	Text      string
	Keyboard  [][]Button
	ReplyToID int
}
type guestKeyboardCall struct {
	QueryID  string
	Text     string
	Keyboard [][]Button
}
type cbAnswerCall struct {
	QueryID string
	Text    string
}
type editCall struct {
	ChatID    int64
	MessageID int
	Text      string
}
type inlineEditCall struct {
	InlineMessageID string
	Text            string
}

func (s *fakeSender) SendWithKeyboard(ctx context.Context, chatID int64, text string, keyboard [][]Button, replyToMessageID int) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.keyboardSent = append(s.keyboardSent, keyboardCall{chatID, text, keyboard, replyToMessageID})
	s.nextMessageID++
	return s.nextMessageID, nil
}
func (s *fakeSender) AnswerGuestQueryWithKeyboard(ctx context.Context, queryID, text string, keyboard [][]Button) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.guestKeyboard = append(s.guestKeyboard, guestKeyboardCall{queryID, text, keyboard})
	return "inline-test-id", nil
}
func (s *fakeSender) AnswerCallbackQuery(ctx context.Context, callbackQueryID, text string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.cbAnswered = append(s.cbAnswered, cbAnswerCall{callbackQueryID, text})
	return nil
}
func (s *fakeSender) EditMessageText(ctx context.Context, chatID int64, messageID int, text string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.edits = append(s.edits, editCall{chatID, messageID, text})
	return nil
}
func (s *fakeSender) EditInlineMessageText(ctx context.Context, inlineMessageID, text string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.inlineEdits = append(s.inlineEdits, inlineEditCall{inlineMessageID, text})
	return nil
}

func TestHandlePrivateTextMessage(t *testing.T) {
	store := &fakeStore{adminChatID: 42, recent: []Message{{Role: RoleUser, Content: "salut"}}}
	reas := &fakeReasoner{reply: "coin"}
	send := &fakeSender{}
	h := NewHandler(Config{
		SystemPrompt: "you are a example",
		Store:        store,
		Reasoner:     reas,
		Sender:       send,
	})
	require.NoError(t, h.OnMessage(context.Background(), Incoming{
		ChatID:   42,
		UserID:   42,
		ChatType: ChatTypePrivate,
		Text:     "salut",
	}))

	require.Equal(t, []appendCall{
		{"dm:42", RoleUser, "salut"},
		{"dm:42", RoleAssistant, "coin"},
	}, store.appended)

	require.Contains(t, reas.got.system, "you are a example",
		"base system prompt must be preserved")
	require.Contains(t, reas.got.system, "chat_id: 42",
		"system prompt must carry the current chat_id for tools")
	require.Equal(t, []sendCall{{ChatID: 42, Text: "coin", ReplyToID: 0}}, send.sent)
	require.Contains(t, send.typingOn, int64(42))
}

func TestEmptyReplyIsSuppressed(t *testing.T) {
	store := &fakeStore{adminChatID: 42, recent: []Message{{Role: RoleUser, Content: "ping"}}}
	reas := &fakeReasoner{reply: "   \n  "}
	send := &fakeSender{}
	h := NewHandler(Config{Store: store, Reasoner: reas, Sender: send})

	require.NoError(t, h.OnMessage(context.Background(), Incoming{
		ChatID:   42,
		UserID:   42,
		ChatType: ChatTypePrivate,
		Text:     "ping",
	}))
	require.Empty(t, send.sent, "empty agent reply must not be sent")

	require.Equal(t, []appendCall{{"dm:42", RoleUser, "ping"}}, store.appended)
}

func TestEmptyReplyIsSuppressedOnCallback(t *testing.T) {
	store := &fakeStore{adminChatID: 7}
	reas := &fakeReasoner{reply: ""}
	send := &fakeSender{}
	h := NewHandler(Config{Store: store, Reasoner: reas, Sender: send})

	require.NoError(t, h.OnCallbackQuery(context.Background(), CallbackQuery{
		ID:        "cb_1",
		UserID:    7,
		ChatID:    7,
		ChatType:  ChatTypePrivate,
		MessageID: 100,
		Data:      "t1",
		Text:      "Click to test",
	}))

	require.Len(t, send.edits, 1, "in-place edit still happens for the click feedback")
	require.Empty(t, send.sent, "empty agent reply must not be posted as a separate message")
}

func TestHandleIgnoresGroupMessageWithoutTrigger(t *testing.T) {
	store := &fakeStore{adminChatID: 1}
	send := &fakeSender{}
	h := NewHandler(Config{Store: store, Reasoner: &fakeReasoner{}, Sender: send})
	require.NoError(t, h.OnMessage(context.Background(), Incoming{
		ChatID:   -100,
		UserID:   1,
		ChatType: ChatTypeGroup,
		Text:     "hi everyone",
	}))
	require.Empty(t, store.appended)
	require.Empty(t, send.sent)
}

func TestHandleGroupMentionTriggers(t *testing.T) {
	store := &fakeStore{adminChatID: 42}
	reas := &fakeReasoner{reply: "coin"}
	send := &fakeSender{}
	h := NewHandler(Config{Store: store, Reasoner: reas, Sender: send})
	require.NoError(t, h.OnMessage(context.Background(), Incoming{
		ChatID:       -100,
		UserID:       42,
		ChatType:     ChatTypeGroup,
		Text:         "what's up?",
		BotMentioned: true,
	}))

	require.Len(t, send.sent, 1)
	require.Equal(t, int64(-100), send.sent[0].ChatID)

	require.Len(t, store.appended, 2)
	require.Equal(t, "group:-100", store.appended[0].SessionKey, "group memory must use chat_id")
}

func TestHandleGroupReplyToBotTriggers(t *testing.T) {
	store := &fakeStore{adminChatID: 7}
	reas := &fakeReasoner{reply: "ack"}
	send := &fakeSender{}
	h := NewHandler(Config{Store: store, Reasoner: reas, Sender: send})
	require.NoError(t, h.OnMessage(context.Background(), Incoming{
		ChatID:          -200,
		UserID:          7,
		ChatType:        ChatTypeSupergroup,
		Text:            "yes please",
		RepliedToBotMsg: true,
	}))
	require.Len(t, send.sent, 1)
	require.Equal(t, int64(-200), send.sent[0].ChatID)
	require.NotEmpty(t, store.appended)
	require.Equal(t, "group:-200", store.appended[0].SessionKey)
}

func TestPrivateChatMemoryStillKeyedByUser(t *testing.T) {
	store := &fakeStore{adminChatID: 9}
	reas := &fakeReasoner{reply: "ok"}
	send := &fakeSender{}
	h := NewHandler(Config{Store: store, Reasoner: reas, Sender: send})
	require.NoError(t, h.OnMessage(context.Background(), Incoming{
		ChatID: 9, UserID: 9, ChatType: ChatTypePrivate, Text: "hi",
	}))
	require.NotEmpty(t, store.appended)
	require.Equal(t, "dm:9", store.appended[0].SessionKey)
}

func TestGroupReplyThreadsUnderTriggerMessage(t *testing.T) {
	store := &fakeStore{adminChatID: 42}
	reas := &fakeReasoner{reply: "ok"}
	send := &fakeSender{}
	h := NewHandler(Config{Store: store, Reasoner: reas, Sender: send})
	require.NoError(t, h.OnMessage(context.Background(), Incoming{
		ChatID:       -100,
		UserID:       42,
		ChatType:     ChatTypeGroup,
		MessageID:    9876,
		Text:         "yo",
		BotMentioned: true,
	}))
	require.Len(t, send.sent, 1)
	require.Equal(t, 9876, send.sent[0].ReplyToID,
		"group reply must thread under the triggering message")
}

func TestApologyAlsoThreaded(t *testing.T) {
	store := &fakeStore{adminChatID: 42}
	reas := &fakeReasoner{err: errors.New("boom")}
	send := &fakeSender{}
	h := NewHandler(Config{Store: store, Reasoner: reas, Sender: send})
	require.NoError(t, h.OnMessage(context.Background(), Incoming{
		ChatID:       -100,
		UserID:       42,
		ChatType:     ChatTypeGroup,
		MessageID:    1234,
		Text:         "hey",
		BotMentioned: true,
	}))
	require.Len(t, send.sent, 1)
	require.Equal(t, 1234, send.sent[0].ReplyToID,
		"apology in group must thread under the user's message, not float free")
	require.Contains(t, strings.ToLower(send.sent[0].Text), "sorry")
}

func TestHandleChannelTypeIgnored(t *testing.T) {
	store := &fakeStore{adminChatID: 1}
	send := &fakeSender{}
	h := NewHandler(Config{Store: store, Reasoner: &fakeReasoner{}, Sender: send})
	require.NoError(t, h.OnMessage(context.Background(), Incoming{
		ChatID:       -300,
		UserID:       1,
		ChatType:     ChatTypeChannel,
		Text:         "post",
		BotMentioned: true,
	}))
	require.Empty(t, store.appended)
	require.Empty(t, send.sent)
}

func TestHandleNonTextMessageReplies(t *testing.T) {
	send := &fakeSender{}
	h := NewHandler(Config{Store: &fakeStore{adminChatID: 42}, Reasoner: &fakeReasoner{}, Sender: send})
	require.NoError(t, h.OnMessage(context.Background(), Incoming{
		ChatID:   42,
		UserID:   42,
		ChatType: ChatTypePrivate,
		Text:     "",
	}))
	require.Len(t, send.sent, 1)
	require.Contains(t, send.sent[0].Text, "text")
}

func TestHandleInferenceErrorRepliesAndDoesNotStoreAssistant(t *testing.T) {
	store := &fakeStore{adminChatID: 1}
	send := &fakeSender{}
	h := NewHandler(Config{
		Store:    store,
		Reasoner: &fakeReasoner{err: errors.New("boom")},
		Sender:   send,
	})
	require.NoError(t, h.OnMessage(context.Background(), Incoming{
		ChatID:   1,
		UserID:   1,
		ChatType: ChatTypePrivate,
		Text:     "hi",
	}))
	require.Len(t, store.appended, 1)
	require.Equal(t, RoleUser, store.appended[0].Role)
	require.Len(t, send.sent, 1)
	require.Contains(t, strings.ToLower(send.sent[0].Text), "sorry")
}

func TestThinkCommandSetsPrefAndDoesNotInfer(t *testing.T) {
	store := &fakeStore{adminChatID: 7}
	reas := &fakeReasoner{reply: "should never be called"}
	send := &fakeSender{}
	h := NewHandler(Config{Store: store, Reasoner: reas, Sender: send})

	require.NoError(t, h.OnMessage(context.Background(), Incoming{
		ChatID: 7, UserID: 7, ChatType: ChatTypePrivate, Text: "/think no",
	}))

	on, _ := store.GetThinking(context.Background(), 7)
	require.False(t, on)

	require.Empty(t, store.appended, "command must not be stored as conversation")
	require.Empty(t, reas.got.history)

	require.Len(t, send.sent, 1)
	require.Contains(t, strings.ToLower(send.sent[0].Text), "off")
}

func TestThinkCommandStatus(t *testing.T) {
	store := &fakeStore{adminChatID: 8}
	send := &fakeSender{}
	h := NewHandler(Config{Store: store, Reasoner: &fakeReasoner{}, Sender: send})

	require.NoError(t, h.OnMessage(context.Background(), Incoming{
		ChatID: 8, UserID: 8, ChatType: ChatTypePrivate, Text: "/think",
	}))
	require.Len(t, send.sent, 1)

	require.Contains(t, strings.ToLower(send.sent[0].Text), "on")
}

func TestThinkCommandInvalidArg(t *testing.T) {
	send := &fakeSender{}
	h := NewHandler(Config{Store: &fakeStore{adminChatID: 9}, Reasoner: &fakeReasoner{}, Sender: send})

	require.NoError(t, h.OnMessage(context.Background(), Incoming{
		ChatID: 9, UserID: 9, ChatType: ChatTypePrivate, Text: "/think maybe",
	}))
	require.Len(t, send.sent, 1)
	require.Contains(t, strings.ToLower(send.sent[0].Text), "usage")
}

func TestUnknownCommandFallsThrough(t *testing.T) {
	send := &fakeSender{}
	h := NewHandler(Config{Store: &fakeStore{adminChatID: 10}, Reasoner: &fakeReasoner{}, Sender: send})

	require.NoError(t, h.OnMessage(context.Background(), Incoming{
		ChatID: 10, UserID: 10, ChatType: ChatTypePrivate, Text: "/foobar",
	}))
	require.Len(t, send.sent, 1)
	require.Contains(t, strings.ToLower(send.sent[0].Text), "unknown")
}

type fakeToolLister struct{ infos []ToolInfo }

func (f fakeToolLister) ListTools() []ToolInfo { return f.infos }

func TestToolsCommand_Lists(t *testing.T) {
	send := &fakeSender{}
	h := NewHandler(Config{
		Store: &fakeStore{adminChatID: 50}, Reasoner: &fakeReasoner{}, Sender: send,
		ToolLister: fakeToolLister{infos: []ToolInfo{
			{Name: "web_search", Description: "Search the web."},
			{Name: "web_fetch", Description: "Fetch a page."},
		}},
	})
	require.NoError(t, h.OnMessage(context.Background(), Incoming{
		ChatID: 50, UserID: 50, ChatType: ChatTypePrivate, Text: "/tools",
	}))
	require.Len(t, send.sent, 1)
	body := send.sent[0].Text
	require.Contains(t, body, "2 tool")
	require.Contains(t, body, "web_search")
	require.Contains(t, body, "web_fetch")
}

func TestToolsCommand_DisabledWhenNoLister(t *testing.T) {
	send := &fakeSender{}
	h := NewHandler(Config{Store: &fakeStore{adminChatID: 51}, Reasoner: &fakeReasoner{}, Sender: send})
	require.NoError(t, h.OnMessage(context.Background(), Incoming{
		ChatID: 51, UserID: 51, ChatType: ChatTypePrivate, Text: "/tools",
	}))
	require.Len(t, send.sent, 1)
	require.Contains(t, strings.ToLower(send.sent[0].Text), "disabled")
}

func TestAdminGate_RejectsNonAdminSilently(t *testing.T) {
	store := &fakeStore{adminChatID: 999}
	reas := &fakeReasoner{reply: "should not reply"}
	send := &fakeSender{}
	h := NewHandler(Config{Store: store, Reasoner: reas, Sender: send})
	require.NoError(t, h.OnMessage(context.Background(), Incoming{
		ChatID: 100, UserID: 100, ChatType: ChatTypePrivate, Text: "hi",
	}))
	require.Empty(t, send.sent, "non-admin must get no reply")
	require.Empty(t, send.guestSent, "non-admin must get no guest reply")
	require.Empty(t, store.appended, "non-admin must not be stored in conversation")
}

func TestAdminGate_AdminPasses(t *testing.T) {
	store := &fakeStore{adminChatID: 999}
	reas := &fakeReasoner{reply: "hi back"}
	send := &fakeSender{}
	h := NewHandler(Config{Store: store, Reasoner: reas, Sender: send})
	require.NoError(t, h.OnMessage(context.Background(), Incoming{
		ChatID: 999, UserID: 999, ChatType: ChatTypePrivate, Text: "hi",
	}))
	require.Len(t, send.sent, 1)
	require.Equal(t, "hi back", send.sent[0].Text)
}

func TestAdminGate_NoAdminConfiguredRejects(t *testing.T) {
	store := &fakeStore{}
	reas := &fakeReasoner{reply: "should not reply"}
	send := &fakeSender{}
	h := NewHandler(Config{Store: store, Reasoner: reas, Sender: send})
	require.NoError(t, h.OnMessage(context.Background(), Incoming{
		ChatID: 200, UserID: 200, ChatType: ChatTypePrivate, Text: "hi there",
	}))
	require.Empty(t, send.sent)
	require.Empty(t, store.appended)
}

func TestAdminGate_RejectsGuestModeFromNonAdmin(t *testing.T) {
	store := &fakeStore{adminChatID: 999}
	send := &fakeSender{}
	h := NewHandler(Config{Store: store, Reasoner: &fakeReasoner{reply: "x"}, Sender: send})
	require.NoError(t, h.OnMessage(context.Background(), Incoming{
		ChatID:       -42,
		UserID:       7777,
		ChatType:     ChatTypeSupergroup,
		Text:         "@TGchanRobot do something",
		IsGuest:      true,
		GuestQueryID: "gq_99",
		BotMentioned: true,
	}))
	require.Empty(t, send.sent)
	require.Empty(t, send.guestSent, "non-admin guest query must be ignored")
}

func TestGuestMessage_RoutesReplyToAnswerGuestQuery(t *testing.T) {
	store := &fakeStore{adminChatID: 12345, recent: []Message{{Role: RoleUser, Content: "from another chat"}}}
	reas := &fakeReasoner{reply: "guest reply"}
	send := &fakeSender{}
	h := NewHandler(Config{
		Store: store, Reasoner: reas, Sender: send,
		HistoryMaxMessages: 5,
	})
	require.NoError(t, h.OnMessage(context.Background(), Incoming{
		ChatID:       -100,
		UserID:       12345,
		ChatType:     ChatTypeSupergroup,
		Text:         "hello bot",
		IsGuest:      true,
		GuestQueryID: "guest_q_42",
		BotMentioned: true,
	}))
	require.Empty(t, send.sent, "guest path must not call Send()")
	require.Len(t, send.guestSent, 1)
	require.Equal(t, "guest_q_42", send.guestSent[0].QueryID)
	require.Equal(t, "guest reply", send.guestSent[0].Text)
}

func TestGuestMessage_CommandRoutesToAnswerGuestQuery(t *testing.T) {
	store := &fakeStore{adminChatID: 7}
	send := &fakeSender{}
	h := NewHandler(Config{Store: store, Reasoner: &fakeReasoner{}, Sender: send})

	require.NoError(t, h.OnMessage(context.Background(), Incoming{
		ChatID:       -101,
		UserID:       7,
		ChatType:     ChatTypeSupergroup,
		Text:         "/think",
		IsGuest:      true,
		GuestQueryID: "guest_q_77",
		BotMentioned: true,
	}))
	require.Empty(t, send.sent, "guest command must not call Send()")
	require.Len(t, send.guestSent, 1)
	require.Contains(t, strings.ToLower(send.guestSent[0].Text), "thinking")
}

func TestGuestSystemPromptUsesGuestQueryIDForButtonTool(t *testing.T) {
	store := &fakeStore{adminChatID: 7, recent: []Message{{Role: RoleUser, Content: "buttons"}}}
	reas := &fakeReasoner{reply: "reply"}
	send := &fakeSender{}
	h := NewHandler(Config{Store: store, Reasoner: reas, Sender: send})

	require.NoError(t, h.OnMessage(context.Background(), Incoming{
		ChatID:       -100,
		UserID:       7,
		ChatType:     ChatTypeSupergroup,
		Text:         "buttons",
		BotMentioned: true,
		IsGuest:      true,
		GuestQueryID: "guest_q_99",
	}))

	require.Contains(t, reas.got.system, "guest_query_id: guest_q_99")
	require.Contains(t, reas.got.system, "do not use this with sendMessage")
}

func TestGuestSystemPromptRoutesAttachedImageToGuestImageTool(t *testing.T) {
	store := &fakeStore{adminChatID: 7, recent: []Message{{Role: RoleUser, Content: "color this"}}}
	reas := &fakeReasoner{reply: "reply"}
	send := &fakeSender{}
	h := NewHandler(Config{Store: store, Reasoner: reas, Sender: send})

	require.NoError(t, h.OnMessage(context.Background(), Incoming{
		ChatID:       -100,
		UserID:       7,
		ChatType:     ChatTypeSupergroup,
		Text:         "color this",
		BotMentioned: true,
		IsGuest:      true,
		GuestQueryID: "guest_q_image",
		MediaFileID:  "telegram_photo_id",
	}))

	require.Contains(t, reas.got.system, "file_id: telegram_photo_id")
	require.Contains(t, reas.got.system, "generate_image tool directly")
	require.Contains(t, reas.got.system, "pass guest_query_id instead of chat_id")
}

func TestNonOwnerVoiceRateLimitRunsBeforePaidTranscription(t *testing.T) {
	store := &fakeStore{adminChatID: 42, recent: []Message{{Role: RoleUser, Content: "voice"}}}
	transcriber := &countingTranscriber{text: "hello"}
	h := NewHandler(Config{
		Store: store, Reasoner: &fakeReasoner{reply: "hi"}, Sender: &fakeSender{},
		Access:      callbackAccessEngine(t, access.ModeAll, access.ModeOff, 1),
		Transcriber: transcriber,
		VoiceSettings: func() VoiceSettings {
			return VoiceSettings{TranscribeIncoming: true}
		},
	})
	in := Incoming{ChatID: 99, UserID: 99, ChatType: ChatTypePrivate, VoiceFileID: "voice", VoiceDurationSec: 10}

	require.NoError(t, h.OnMessage(context.Background(), in))
	require.NoError(t, h.OnMessage(context.Background(), in))
	require.Equal(t, 1, transcriber.calls, "the over-quota turn must not call the paid STT provider")
}

func TestInlineCallbackDirectActionEditsInlineMessage(t *testing.T) {
	store := &fakeStore{adminChatID: 7}
	require.NoError(t, store.SetPendingInlineAction(context.Background(),
		"inline_1", "yes", "memory_set", json.RawMessage(`{"key":"k"}`)))
	exec := &fakeToolExecutor{result: `{"ok":true}`}
	send := &fakeSender{}
	h := NewHandler(Config{Store: store, Reasoner: &fakeReasoner{}, Sender: send, ToolExecutor: exec})

	require.NoError(t, h.OnCallbackQuery(context.Background(), CallbackQuery{
		ID:              "cb_1",
		UserID:          7,
		InlineMessageID: "inline_1",
		Data:            "yes",
	}))

	require.Equal(t, "memory_set", exec.got.name)
	require.Len(t, send.cbAnswered, 1)
	require.Equal(t, "Done ✓", send.cbAnswered[0].Text)
	require.Len(t, send.inlineEdits, 1)
	require.Equal(t, "inline_1", send.inlineEdits[0].InlineMessageID)
	require.Contains(t, send.inlineEdits[0].Text, "memory_set")
	_, ok, err := store.GetPendingInlineAction(context.Background(), "inline_1", "yes")
	require.NoError(t, err)
	require.False(t, ok)
}

func TestInlineCallbackClarifyEditsInlineMessageWithReply(t *testing.T) {
	store := &fakeStore{adminChatID: 7, recent: []Message{{Role: RoleUser, Content: "[clicked: no]"}}}
	reas := &fakeReasoner{reply: "D'accord, annulé."}
	send := &fakeSender{}
	h := NewHandler(Config{Store: store, Reasoner: reas, Sender: send})

	require.NoError(t, h.OnCallbackQuery(context.Background(), CallbackQuery{
		ID:              "cb_2",
		UserID:          7,
		InlineMessageID: "inline_2",
		Data:            "no",
	}))

	require.Len(t, send.cbAnswered, 1)
	require.Len(t, send.inlineEdits, 2)
	require.Equal(t, "→ no", send.inlineEdits[0].Text)
	require.Equal(t, "D'accord, annulé.", send.inlineEdits[1].Text)
	require.Contains(t, reas.got.system, "Inline guest callback mode")
}

func TestResetCommand_ClearsHistory(t *testing.T) {
	store := &fakeStore{adminChatID: 99}
	store.appended = []appendCall{
		{SessionKey: "dm:99", Role: RoleUser, Content: "hi"},
		{SessionKey: "dm:99", Role: RoleAssistant, Content: "hello"},
		{SessionKey: "dm:100", Role: RoleUser, Content: "other user"},
	}
	send := &fakeSender{}
	h := NewHandler(Config{Store: store, Reasoner: &fakeReasoner{}, Sender: send})

	require.NoError(t, h.OnMessage(context.Background(), Incoming{
		ChatID: 99, UserID: 99, ChatType: ChatTypePrivate, Text: "/reset",
	}))
	require.Len(t, send.sent, 1)
	require.Contains(t, strings.ToLower(send.sent[0].Text), "cleared")
	require.Contains(t, send.sent[0].Text, "2")

	require.Len(t, store.appended, 1)
	require.Equal(t, "dm:100", store.appended[0].SessionKey)
}

func TestToolsCommand_EmptyRegistry(t *testing.T) {
	send := &fakeSender{}
	h := NewHandler(Config{
		Store: &fakeStore{adminChatID: 52}, Reasoner: &fakeReasoner{}, Sender: send,
		ToolLister: fakeToolLister{infos: nil},
	})
	require.NoError(t, h.OnMessage(context.Background(), Incoming{
		ChatID: 52, UserID: 52, ChatType: ChatTypePrivate, Text: "/tools",
	}))
	require.Len(t, send.sent, 1)
	require.Contains(t, strings.ToLower(send.sent[0].Text), "no tools registered")
}

func TestSystemPromptInjectsNoThinkWhenOff(t *testing.T) {
	store := &fakeStore{adminChatID: 11}
	require.NoError(t, store.SetThinking(context.Background(), 11, false))
	reas := &fakeReasoner{reply: "ok"}
	send := &fakeSender{}
	h := NewHandler(Config{
		SystemPrompt: "you are helpful",
		Store:        store,
		Reasoner:     reas,
		Sender:       send,
	})
	require.NoError(t, h.OnMessage(context.Background(), Incoming{
		ChatID: 11, UserID: 11, ChatType: ChatTypePrivate, Text: "salut",
	}))
	require.Contains(t, reas.got.system, "/no_think",
		"thinking OFF must inject /no_think directive into system prompt")
}

func TestSystemPromptUntouchedWhenOn(t *testing.T) {
	store := &fakeStore{adminChatID: 12}
	reas := &fakeReasoner{reply: "ok"}
	send := &fakeSender{}
	h := NewHandler(Config{
		SystemPrompt: "you are helpful",
		Store:        store,
		Reasoner:     reas,
		Sender:       send,
	})
	require.NoError(t, h.OnMessage(context.Background(), Incoming{
		ChatID: 12, UserID: 12, ChatType: ChatTypePrivate, Text: "salut",
	}))
	require.Contains(t, reas.got.system, "you are helpful",
		"base system prompt must be preserved")
	require.NotContains(t, reas.got.system, "/no_think")
}

func TestBusinessConnection_StoresOnlyAdminConnection(t *testing.T) {
	store := &fakeStore{adminChatID: 42}
	h := NewHandler(Config{Store: store, Reasoner: &fakeReasoner{}, Sender: &fakeSender{}})

	require.NoError(t, h.OnBusinessConnection(context.Background(), BusinessConnectionUpdate{
		ID: "non-admin", UserID: 7, UserChatID: 700, IsEnabled: true,
	}))
	_, ok, err := store.GetBusinessConnectionID(context.Background())
	require.NoError(t, err)
	require.False(t, ok)

	require.NoError(t, h.OnBusinessConnection(context.Background(), BusinessConnectionUpdate{
		ID: "admin-business", UserID: 42, UserChatID: 4200, IsEnabled: true,
	}))
	got, ok, err := store.GetBusinessConnectionID(context.Background())
	require.NoError(t, err)
	require.True(t, ok)
	require.Equal(t, "admin-business", got)
}

func TestBusinessConnection_DisabledClearsStoredConnection(t *testing.T) {
	store := &fakeStore{adminChatID: 42, businessID: "admin-business"}
	h := NewHandler(Config{Store: store, Reasoner: &fakeReasoner{}, Sender: &fakeSender{}})

	require.NoError(t, h.OnBusinessConnection(context.Background(), BusinessConnectionUpdate{
		ID: "admin-business", UserID: 42, UserChatID: 4200, IsEnabled: false,
	}))
	_, ok, err := store.GetBusinessConnectionID(context.Background())
	require.NoError(t, err)
	require.False(t, ok)
}

func TestBusinessMessage_RepliesForExternalChatOnAdminConnection(t *testing.T) {
	store := &fakeStore{adminChatID: 42, businessID: "admin-business"}
	reas := &fakeReasoner{reply: "business reply"}
	send := &fakeSender{}
	h := NewHandler(Config{Store: store, Reasoner: reas, Sender: send})

	require.NoError(t, h.OnBusinessMessage(context.Background(), "admin-business", 777, 123, 55, "hello"))

	require.Len(t, send.businessSent, 1)
	require.Equal(t, "admin-business", send.businessSent[0].ConnectionID)
	require.Equal(t, int64(777), send.businessSent[0].ChatID)
	require.Equal(t, 55, send.businessSent[0].ReplyToID)
	require.Equal(t, "business reply", send.businessSent[0].Text)
	require.Len(t, store.appended, 2)
	require.Equal(t, "biz:777", store.appended[0].SessionKey)
	require.Contains(t, reas.got.system, "Telegram Chat Automation mode")
}

func TestBusinessMessage_IgnoresInactiveConnection(t *testing.T) {
	store := &fakeStore{adminChatID: 42, businessID: "admin-business"}
	send := &fakeSender{}
	h := NewHandler(Config{Store: store, Reasoner: &fakeReasoner{reply: "no"}, Sender: send})

	require.NoError(t, h.OnBusinessMessage(context.Background(), "other-business", 777, 123, 55, "hello"))

	require.Empty(t, send.businessSent)
	require.Empty(t, store.appended)
}

func TestBusinessMessage_IgnoresOutgoingAdminMessage(t *testing.T) {
	store := &fakeStore{adminChatID: 42, businessID: "admin-business"}
	send := &fakeSender{}
	h := NewHandler(Config{Store: store, Reasoner: &fakeReasoner{reply: "no"}, Sender: send})

	require.NoError(t, h.OnBusinessMessage(context.Background(), "admin-business", 777, 42, 55, "manual admin reply"))

	require.Empty(t, send.businessSent)
	require.Empty(t, store.appended)
}

func TestOnCallbackQuery_NoAdminConfigured_SilentAckOnly(t *testing.T) {
	store := &fakeStore{}
	exec := &fakeToolExecutor{result: `{"ok":true}`}
	send := &fakeSender{}
	h := NewHandler(Config{Store: store, Reasoner: &fakeReasoner{}, Sender: send, ToolExecutor: exec})

	require.NoError(t, h.OnCallbackQuery(context.Background(), CallbackQuery{
		ID: "cb_x", UserID: 7, ChatID: 7, ChatType: ChatTypePrivate, MessageID: 10, Data: "yes",
	}))

	require.Len(t, send.cbAnswered, 1, "silent ack expected")
	require.Equal(t, "", send.cbAnswered[0].Text)
	require.Empty(t, exec.got.name, "tool must NOT be executed without admin")
	require.Empty(t, send.edits, "no message edit when admin gate fails")
	require.Empty(t, store.appended, "no history append when admin gate fails")
}

func TestOnCallbackQuery_NonAdmin_SilentAckOnly(t *testing.T) {
	store := &fakeStore{adminChatID: 42}

	require.NoError(t, store.SetPendingAction(context.Background(), 99, 10, "yes",
		"memory_set", json.RawMessage(`{"k":"v"}`)))
	exec := &fakeToolExecutor{result: `OK`}
	send := &fakeSender{}
	h := NewHandler(Config{Store: store, Reasoner: &fakeReasoner{}, Sender: send, ToolExecutor: exec})

	require.NoError(t, h.OnCallbackQuery(context.Background(), CallbackQuery{
		ID: "cb_x", UserID: 99, ChatID: 99, ChatType: ChatTypePrivate, MessageID: 10, Data: "yes",
	}))

	require.Len(t, send.cbAnswered, 1)
	require.Equal(t, "", send.cbAnswered[0].Text, "non-admin gets silent ack")
	require.Empty(t, exec.got.name, "tool must NOT be executed for non-admin click")

	_, ok, err := store.GetPendingAction(context.Background(), 99, 10, "yes")
	require.NoError(t, err)
	require.True(t, ok, "non-admin click must not consume the pending action")
}

func TestOnCallbackQuery_TrustedCallerCanUseActionlessButton(t *testing.T) {
	store := &fakeStore{adminChatID: 42, recent: []Message{{Role: RoleUser, Content: "[clicked: blue]"}}}
	reas := &fakeReasoner{reply: "Blue selected."}
	send := &fakeSender{}
	h := NewHandler(Config{
		Store: store, Reasoner: reas, Sender: send,
		Access:    callbackAccessEngine(t, access.ModeAllowlist, access.ModeOff, 10),
		Allowlist: testAllowlist{99: true},
	})

	require.NoError(t, h.OnCallbackQuery(context.Background(), CallbackQuery{
		ID: "cb_trusted", UserID: 99, ChatID: 99, ChatType: ChatTypePrivate,
		MessageID: 10, Data: "blue", Text: "Pick",
	}))

	require.Equal(t, permissions.Context{Surface: permissions.WhereDM, IsPeople: true}, reas.got.perm)
	require.Len(t, send.edits, 1)
	require.Len(t, send.sent, 1)
	require.Equal(t, "Blue selected.", send.sent[0].Text)
}

func TestOnCallbackQuery_GuestActionlessButtonUsesAccessAndRateLimit(t *testing.T) {
	store := &fakeStore{adminChatID: 42, recent: []Message{{Role: RoleUser, Content: "[clicked: a]"}}}
	reas := &fakeReasoner{reply: "A selected."}
	send := &fakeSender{}
	h := NewHandler(Config{
		Store: store, Reasoner: reas, GuestReasoner: reas, Sender: send,
		Access: callbackAccessEngine(t, access.ModeOff, access.ModeAll, 1),
	})

	for _, id := range []string{"inline_one", "inline_two"} {
		require.NoError(t, h.OnCallbackQuery(context.Background(), CallbackQuery{
			ID: "cb_" + id, UserID: 99, InlineMessageID: id, Data: "a", Text: "Pick",
		}))
	}

	require.Equal(t, permissions.Context{Surface: permissions.WhereGroup}, reas.got.perm)
	require.Len(t, store.appended, 2)
	require.Len(t, send.inlineEdits, 2)
	require.Len(t, send.cbAnswered, 2)
}

func TestOnCallbackQuery_DirectAction_ChatScope_EditsAndCleansSiblings(t *testing.T) {
	store := &fakeStore{adminChatID: 42}
	require.NoError(t, store.SetPendingAction(context.Background(), 42, 10, "yes",
		"memory_set", json.RawMessage(`{"k":"v"}`)))
	require.NoError(t, store.SetPendingAction(context.Background(), 42, 10, "no",
		"memory_set", json.RawMessage(`{"k":"v2"}`)))
	exec := &fakeToolExecutor{result: `{"stored":true}`}
	send := &fakeSender{}
	h := NewHandler(Config{Store: store, Reasoner: &fakeReasoner{}, Sender: send, ToolExecutor: exec})

	require.NoError(t, h.OnCallbackQuery(context.Background(), CallbackQuery{
		ID: "cb_1", UserID: 42, ChatID: 42, ChatType: ChatTypePrivate, MessageID: 10,
		Data: "yes", Text: "Save it?",
	}))

	require.Equal(t, "memory_set", exec.got.name)
	require.Equal(t, permissions.Context{Surface: permissions.WhereDM, IsOwner: true}, exec.got.perm)
	require.True(t, exec.got.confirmed)
	require.Len(t, send.cbAnswered, 1)
	require.Equal(t, "Done ✓", send.cbAnswered[0].Text)
	require.Len(t, send.edits, 1, "non-inline path edits via chat_id+message_id")
	require.Equal(t, int64(42), send.edits[0].ChatID)
	require.Equal(t, 10, send.edits[0].MessageID)
	require.Contains(t, send.edits[0].Text, "Save it?")
	require.Contains(t, send.edits[0].Text, "memory_set")

	_, ok, err := store.GetPendingAction(context.Background(), 42, 10, "yes")
	require.NoError(t, err)
	require.False(t, ok, "clicked button's pending action must be deleted")
	_, ok, err = store.GetPendingAction(context.Background(), 42, 10, "no")
	require.NoError(t, err)
	require.False(t, ok, "sibling button's pending action must be deleted too")

	require.Len(t, store.appended, 1)
	require.Contains(t, store.appended[0].Content, "Executed memory_set")
}

func TestOnCallbackQuery_DirectAction_GroupUsesOwnerGroupPermissions(t *testing.T) {
	store := &fakeStore{adminChatID: 42}
	require.NoError(t, store.SetPendingAction(context.Background(), -100, 10, "yes",
		"ton_send", json.RawMessage(`{"to":"UQ...","amount":"1"}`)))
	exec := &fakeToolExecutor{result: `{"ok":true}`}
	send := &fakeSender{}
	h := NewHandler(Config{Store: store, Reasoner: &fakeReasoner{}, Sender: send, ToolExecutor: exec})

	require.NoError(t, h.OnCallbackQuery(context.Background(), CallbackQuery{
		ID: "cb_group", UserID: 42, ChatID: -100, ChatType: ChatTypeSupergroup,
		MessageID: 10, Data: "yes", Text: "Send?",
	}))

	require.Equal(t, permissions.Context{Surface: permissions.WhereGroup, IsOwner: true}, exec.got.perm)
}

func TestOnCallbackQuery_DirectAction_ToolError_ReportsFailedToast(t *testing.T) {
	store := &fakeStore{adminChatID: 42}
	require.NoError(t, store.SetPendingAction(context.Background(), 42, 10, "yes",
		"memory_set", json.RawMessage(`{"k":"v"}`)))
	exec := &fakeToolExecutor{err: errors.New("backend down")}
	send := &fakeSender{}
	h := NewHandler(Config{Store: store, Reasoner: &fakeReasoner{}, Sender: send, ToolExecutor: exec})

	require.NoError(t, h.OnCallbackQuery(context.Background(), CallbackQuery{
		ID: "cb_e", UserID: 42, ChatID: 42, ChatType: ChatTypePrivate, MessageID: 10,
		Data: "yes", Text: "Save it?",
	}))

	require.Len(t, send.cbAnswered, 1)
	require.Equal(t, "Failed", send.cbAnswered[0].Text)
	require.Len(t, send.edits, 1)
	require.Contains(t, send.edits[0].Text, "✗ memory_set failed")
	require.Contains(t, send.edits[0].Text, "backend down")

	require.Len(t, store.appended, 1)
	require.Contains(t, store.appended[0].Content, "Failed memory_set")
}

func TestOnCallbackQuery_DirectAction_NoExecutor_ReportsUnavailable(t *testing.T) {
	store := &fakeStore{adminChatID: 42}
	require.NoError(t, store.SetPendingAction(context.Background(), 42, 10, "yes",
		"memory_set", json.RawMessage(`{"k":"v"}`)))
	send := &fakeSender{}
	h := NewHandler(Config{
		Store: store, Reasoner: &fakeReasoner{}, Sender: send,
	})

	require.NoError(t, h.OnCallbackQuery(context.Background(), CallbackQuery{
		ID: "cb_z", UserID: 42, ChatID: 42, ChatType: ChatTypePrivate, MessageID: 10,
		Data: "yes", Text: "Save it?",
	}))

	require.Len(t, send.cbAnswered, 1)
	require.Equal(t, "Action unavailable", send.cbAnswered[0].Text)
	require.Empty(t, send.edits, "no edit when executor is missing")
	require.Empty(t, store.appended, "no history append when executor is missing")

	_, ok, err := store.GetPendingAction(context.Background(), 42, 10, "yes")
	require.NoError(t, err)
	require.True(t, ok)
}

func TestOnCallbackQuery_Clarify_ChatScope_EditsAndReinjects(t *testing.T) {
	store := &fakeStore{adminChatID: 42, recent: []Message{{Role: RoleUser, Content: "[clicked: cancel]"}}}
	reas := &fakeReasoner{reply: "OK, cancelled."}
	send := &fakeSender{}
	h := NewHandler(Config{Store: store, Reasoner: reas, Sender: send})

	require.NoError(t, h.OnCallbackQuery(context.Background(), CallbackQuery{
		ID: "cb_c", UserID: 42, ChatID: 42, ChatType: ChatTypePrivate, MessageID: 11,
		Data: "cancel", Text: "Confirm?",
	}))

	require.Len(t, send.cbAnswered, 1)
	require.Equal(t, "", send.cbAnswered[0].Text, "clarify path uses silent ack")

	require.Len(t, send.edits, 1)
	require.Contains(t, send.edits[0].Text, "Confirm?")
	require.Contains(t, send.edits[0].Text, "→ cancel")
	require.Len(t, send.sent, 1)
	require.Equal(t, "OK, cancelled.", send.sent[0].Text)

	require.Contains(t, reas.got.system, "chat_id: 42")

	gotRoles := []Role{}
	for _, a := range store.appended {
		gotRoles = append(gotRoles, a.Role)
	}
	require.Equal(t, []Role{RoleUser, RoleAssistant}, gotRoles)
}
