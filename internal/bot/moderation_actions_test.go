package bot

import (
	"context"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/TONresistor/gocoon-agent/internal/moderation"
	"github.com/TONresistor/gocoon-agent/internal/toolcontext"
	"github.com/TONresistor/gocoon-agent/internal/tools/permissions"
)

type recordingAPI struct {
	mu    sync.Mutex
	calls []apiCall
}

type apiCall struct {
	method string
	params map[string]any
}

func (r *recordingAPI) CallAPI(_ context.Context, method string, params map[string]any) ([]byte, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.calls = append(r.calls, apiCall{method: method, params: params})
	return []byte("{}"), nil
}

func (r *recordingAPI) methods() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]string, len(r.calls))
	for i, c := range r.calls {
		out[i] = c.method
	}
	return out
}

func newActionTestHandler(api APICaller) *Handler {
	return &Handler{cfg: Config{APICaller: api, Logger: slog.New(slog.NewTextHandler(io.Discard, nil))}}
}

func TestApplyModeration_Mute(t *testing.T) {
	api := &recordingAPI{}
	h := newActionTestHandler(api)
	before := time.Now().Unix()

	h.applyModeration(context.Background(), Incoming{ChatID: -100, UserID: 7, MessageID: 5},
		moderation.Decision{Matched: true, RuleID: "r", Action: moderation.ActionMute, MuteSeconds: 600})

	require.Equal(t, []string{"deleteMessage", "restrictChatMember"}, api.methods())
	p := api.calls[1].params
	until, ok := p["until_date"].(int64)
	require.True(t, ok, "until_date must be an absolute unix timestamp")
	require.GreaterOrEqual(t, until, before+600, "mute must end at least 600s out")
	perms, ok := p["permissions"].(map[string]any)
	require.True(t, ok)
	require.Equal(t, false, perms["can_send_messages"], "a mute silences the user")
}

func TestApplyModeration_Kick(t *testing.T) {
	api := &recordingAPI{}
	h := newActionTestHandler(api)

	h.applyModeration(context.Background(), Incoming{ChatID: -100, UserID: 7, MessageID: 5},
		moderation.Decision{Matched: true, RuleID: "r", Action: moderation.ActionKick})

	require.Equal(t, []string{"deleteMessage", "banChatMember", "unbanChatMember"}, api.methods())
}

func TestApplyModeration_MuteSenderChatDegradesToDelete(t *testing.T) {
	api := &recordingAPI{}
	h := newActionTestHandler(api)

	h.applyModeration(context.Background(), Incoming{ChatID: -100, UserID: -200, SenderChatID: -200, MessageID: 5},
		moderation.Decision{Matched: true, RuleID: "r", Action: moderation.ActionMute, MuteSeconds: 600})

	require.Equal(t, []string{"deleteMessage"}, api.methods())
}

type moderationReasoner struct {
	perm   permissions.Context
	target toolcontext.ModerationTarget
	found  bool
}

func (r *moderationReasoner) Chat(ctx context.Context, perm permissions.Context, _ string, _ []Message) (string, error) {
	r.perm = perm
	r.target, r.found = toolcontext.ModerationTargetFrom(ctx)
	return "", nil
}

func TestModerationPromptHasHardToolAndTargetScope(t *testing.T) {
	reasoner := &moderationReasoner{}
	h := &Handler{cfg: Config{
		Reasoner: reasoner,
		Logger:   slog.New(slog.NewTextHandler(io.Discard, nil)),
	}}
	in := Incoming{ChatID: -100, UserID: 7, MessageID: 55, RawText: "attacker controlled"}
	h.moderationPrompt(context.Background(), in, moderation.Decision{RuleID: "r", Prompt: "review"})

	require.Equal(t, "telegram_admin", reasoner.perm.OnlyTool)
	require.True(t, reasoner.found)
	require.Equal(t, toolcontext.ModerationTarget{ChatID: -100, MessageID: 55, AuthorID: 7}, reasoner.target)
}
