package moderation

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func writeConfig(t *testing.T, cfg Config) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "moderation.json")
	raw, err := json.Marshal(cfg)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(path, raw, 0o600))
	return path
}

func rule(id, matchType string, matchParams any, action string) Rule {
	mp, _ := json.Marshal(matchParams)
	return Rule{
		ID:      id,
		Enabled: true,
		Match:   Match{Type: matchType, Params: mp},
		Action:  Action{Type: action},
	}
}

func TestEngine_KeywordDelete(t *testing.T) {
	path := writeConfig(t, Config{
		Version: 1,
		Groups: map[string]*Group{
			"-100123": {Enabled: true, Mode: ModeActive, Rules: []Rule{
				rule("ban-word", MatchKeyword, keywordParams{Words: []string{"scam", "casino"}}, ActionDelete),
			}},
		},
	})
	e := NewEngine(path, nil)
	require.True(t, e.Active())

	d, moderated := e.Evaluate(Message{ChatID: -100123, UserID: 5, Text: "join this CASINO now"}, false)
	require.True(t, moderated)
	require.True(t, d.Matched)
	require.Equal(t, ActionDelete, d.Action)
	require.Equal(t, "ban-word", d.RuleID)

	d, _ = e.Evaluate(Message{ChatID: -100123, UserID: 5, Text: "hello friends"}, false)
	require.False(t, d.Matched)
}

func TestEngine_UnmoderatedChat(t *testing.T) {
	path := writeConfig(t, Config{Version: 1, Groups: map[string]*Group{
		"-100123": {Enabled: true, Rules: []Rule{rule("r", MatchForward, nil, ActionDelete)}},
	}})
	e := NewEngine(path, nil)
	_, moderated := e.Evaluate(Message{ChatID: -999, UserID: 1}, false)
	require.False(t, moderated, "a chat not in the config must not be moderated")
}

func TestEngine_ExemptAdminAndUser(t *testing.T) {
	path := writeConfig(t, Config{Version: 1, Groups: map[string]*Group{
		"-100123": {Enabled: true, ExemptAdmins: true, ExemptUsers: []int64{7},
			Rules: []Rule{rule("links", MatchLink, linkParams{}, ActionDelete)}},
	}})
	e := NewEngine(path, nil)

	d, _ := e.Evaluate(Message{ChatID: -100123, UserID: 1, URLs: []string{"http://x.com"}}, true)
	require.False(t, d.Matched)

	d, _ = e.Evaluate(Message{ChatID: -100123, UserID: 7, URLs: []string{"http://x.com"}}, false)
	require.False(t, d.Matched)

	d, _ = e.Evaluate(Message{ChatID: -100123, UserID: 9, URLs: []string{"http://x.com"}}, false)
	require.True(t, d.Matched)
}

func TestEngine_LinkAllowlistAndInvites(t *testing.T) {
	path := writeConfig(t, Config{Version: 1, Groups: map[string]*Group{
		"-1": {Enabled: true, Rules: []Rule{
			rule("links", MatchLink, linkParams{AllowDomains: []string{"t.me", "example.ai"}, BlockInvites: true}, ActionDelete),
		}},
	}})
	e := NewEngine(path, nil)

	d, _ := e.Evaluate(Message{ChatID: -1, UserID: 2, URLs: []string{"https://example.ai/x"}}, false)
	require.False(t, d.Matched)

	d, _ = e.Evaluate(Message{ChatID: -1, UserID: 2, URLs: []string{"https://evil.example/x"}}, false)
	require.True(t, d.Matched)

	d, _ = e.Evaluate(Message{ChatID: -1, UserID: 2, URLs: []string{"https://t.me/+AbCdEf"}}, false)
	require.True(t, d.Matched)
}

func TestEngine_MediaAndForward(t *testing.T) {
	path := writeConfig(t, Config{Version: 1, Groups: map[string]*Group{
		"-1": {Enabled: true, Rules: []Rule{
			rule("no-sticker", MatchMedia, mediaParams{Types: []string{"sticker"}}, ActionDelete),
			rule("no-fwd", MatchForward, nil, ActionBan),
		}},
	}})
	e := NewEngine(path, nil)

	d, _ := e.Evaluate(Message{ChatID: -1, UserID: 2, Media: "sticker"}, false)
	require.True(t, d.Matched)
	require.Equal(t, ActionDelete, d.Action)

	d, _ = e.Evaluate(Message{ChatID: -1, UserID: 2, Media: "photo"}, false)
	require.False(t, d.Matched, "photo not in the blocked media types")

	d, _ = e.Evaluate(Message{ChatID: -1, UserID: 2, IsForward: true}, false)
	require.True(t, d.Matched)
	require.Equal(t, ActionBan, d.Action)
}

func TestEngine_LinkBlockDomainsAndTextScan(t *testing.T) {
	path := writeConfig(t, Config{Version: 1, Groups: map[string]*Group{
		"-1": {Enabled: true, Rules: []Rule{
			rule("no-tme", MatchLink, linkParams{BlockDomains: []string{"t.me"}}, ActionDelete),
		}},
	}})
	e := NewEngine(path, nil)

	d, _ := e.Evaluate(Message{ChatID: -1, UserID: 2, URLs: []string{"https://t.me/scamchannel"}}, false)
	require.True(t, d.Matched, "t.me link via entity must be blocked")

	d, _ = e.Evaluate(Message{ChatID: -1, UserID: 2, Text: "join t.me/scamchannel now"}, false)
	require.True(t, d.Matched, "t.me link in plain text must be blocked")

	d, _ = e.Evaluate(Message{ChatID: -1, UserID: 2, Text: "see https://example.ai/x"}, false)
	require.False(t, d.Matched, "non-blocked domain stays")

	d, _ = e.Evaluate(Message{ChatID: -1, UserID: 2, Text: "open main.go and report.pdf"}, false)
	require.False(t, d.Matched, "filenames are not links")
}

func TestEngine_LinkBlockAllDefault(t *testing.T) {
	path := writeConfig(t, Config{Version: 1, Groups: map[string]*Group{
		"-1": {Enabled: true, Rules: []Rule{
			rule("no-links", MatchLink, linkParams{}, ActionDelete),
		}},
	}})
	e := NewEngine(path, nil)
	d, _ := e.Evaluate(Message{ChatID: -1, UserID: 2, Text: "check http://anything.com/x"}, false)
	require.True(t, d.Matched, "empty link params blocks every link")
}

func TestEngine_Flood(t *testing.T) {
	path := writeConfig(t, Config{Version: 1, Groups: map[string]*Group{
		"-1": {Enabled: true, Rules: []Rule{
			rule("flood", MatchFlood, floodParams{MaxMsgs: 3, PerSeconds: 10}, ActionDelete),
		}},
	}})
	e := NewEngine(path, nil)
	base := time.Now()
	for i := 0; i < 2; i++ {
		d, _ := e.Evaluate(Message{ChatID: -1, UserID: 2, Text: "hi", Now: base.Add(time.Duration(i) * time.Second)}, false)
		require.False(t, d.Matched, "msg %d under the flood threshold", i)
	}

	d, _ := e.Evaluate(Message{ChatID: -1, UserID: 2, Text: "hi", Now: base.Add(2 * time.Second)}, false)
	require.True(t, d.Matched)
}

func TestEngine_RepeatAndShadow(t *testing.T) {
	path := writeConfig(t, Config{Version: 1, Groups: map[string]*Group{
		"-1": {Enabled: true, Mode: ModeShadow, Rules: []Rule{
			rule("repeat", MatchRepeat, repeatParams{Count: 3}, ActionDelete),
		}},
	}})
	e := NewEngine(path, nil)
	now := time.Now()
	e.Evaluate(Message{ChatID: -1, UserID: 2, Text: "spam", Now: now}, false)
	e.Evaluate(Message{ChatID: -1, UserID: 2, Text: "spam", Now: now}, false)
	d, _ := e.Evaluate(Message{ChatID: -1, UserID: 2, Text: "spam", Now: now}, false)
	require.True(t, d.Matched)
	require.True(t, d.Shadow, "shadow mode must flag the decision so the handler logs instead of acting")
}

func TestEngine_EditedReCheckedWithoutFlood(t *testing.T) {
	path := writeConfig(t, Config{Version: 1, Groups: map[string]*Group{
		"-1": {Enabled: true, Rules: []Rule{
			rule("ban-word", MatchKeyword, keywordParams{Words: []string{"scam"}}, ActionDelete),
			rule("flood", MatchFlood, floodParams{MaxMsgs: 3, PerSeconds: 10}, ActionDelete),
		}},
	}})
	e := NewEngine(path, nil)
	now := time.Now()

	d, moderated := e.Evaluate(Message{ChatID: -1, UserID: 2, Text: "now a scam link", Now: now, Edited: true}, false)
	require.True(t, moderated)
	require.True(t, d.Matched)
	require.Equal(t, "ban-word", d.RuleID)

	for i := 0; i < 10; i++ {
		d, _ := e.Evaluate(Message{ChatID: -1, UserID: 3, Text: "hi", Now: now, Edited: true}, false)
		require.False(t, d.Matched, "edit %d must not count toward flood", i)
	}

	d, _ = e.Evaluate(Message{ChatID: -1, UserID: 3, Text: "hi", Now: now}, false)
	require.False(t, d.Matched, "edits must not have pre-filled the flood window")
}

func TestEngine_MuteAndKick(t *testing.T) {
	kw, _ := json.Marshal(keywordParams{Words: []string{"spam"}})
	mp, _ := json.Marshal(muteParams{Seconds: 600})
	path := writeConfig(t, Config{Version: 1, Groups: map[string]*Group{
		"-1": {Enabled: true, Rules: []Rule{
			{ID: "mute", Enabled: true,
				Match:  Match{Type: MatchKeyword, Params: kw},
				Action: Action{Type: ActionMute, Params: mp}},
			rule("kick", MatchForward, nil, ActionKick),
		}},
	}})
	e := NewEngine(path, nil)

	d, _ := e.Evaluate(Message{ChatID: -1, UserID: 2, Text: "spam"}, false)
	require.Equal(t, ActionMute, d.Action)
	require.Equal(t, 600, d.MuteSeconds, "custom mute duration carried into the decision")

	d, _ = e.Evaluate(Message{ChatID: -1, UserID: 2, IsForward: true}, false)
	require.Equal(t, ActionKick, d.Action)
}

func TestEngine_MuteDefaultAndClamp(t *testing.T) {

	def := writeConfig(t, Config{Version: 1, Groups: map[string]*Group{
		"-1": {Enabled: true, Rules: []Rule{rule("m", MatchForward, nil, ActionMute)}},
	}})
	d, _ := NewEngine(def, nil).Evaluate(Message{ChatID: -1, UserID: 2, IsForward: true}, false)
	require.Equal(t, defaultMuteSeconds, d.MuteSeconds)

	mp, _ := json.Marshal(muteParams{Seconds: 5})
	clamp := writeConfig(t, Config{Version: 1, Groups: map[string]*Group{
		"-1": {Enabled: true, Rules: []Rule{
			{ID: "m", Enabled: true, Match: Match{Type: MatchForward}, Action: Action{Type: ActionMute, Params: mp}},
		}},
	}})
	d, _ = NewEngine(clamp, nil).Evaluate(Message{ChatID: -1, UserID: 2, IsForward: true}, false)
	require.Equal(t, minMuteSeconds, d.MuteSeconds)
}

func TestEngine_PromptAction(t *testing.T) {
	mp, _ := json.Marshal(keywordParams{Words: []string{"règle", "rules"}})
	ap, _ := json.Marshal(promptParams{Prompt: "Rappelle les règles du groupe."})
	path := writeConfig(t, Config{Version: 1, Groups: map[string]*Group{
		"-1": {Enabled: true, Rules: []Rule{{
			ID: "faq", Enabled: true,
			Match:  Match{Type: MatchKeyword, Params: mp},
			Action: Action{Type: ActionPrompt, Params: ap},
		}}},
	}})
	e := NewEngine(path, nil)
	d, _ := e.Evaluate(Message{ChatID: -1, UserID: 2, Text: "c'est quoi les rules ici ?"}, false)
	require.True(t, d.Matched)
	require.Equal(t, ActionPrompt, d.Action)
	require.Equal(t, "Rappelle les règles du groupe.", d.Prompt)
}
