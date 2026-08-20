package localsettings

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/TONresistor/gocoon-agent/internal/access"
	"github.com/TONresistor/gocoon-agent/internal/moderation"
	"github.com/TONresistor/gocoon-agent/pkg/allowlist"
)

func TestSaveLoadRoundTrip(t *testing.T) {
	dir := t.TempDir()
	matchParams, err := json.Marshal(map[string]any{"block_all": true})
	require.NoError(t, err)
	settings := Settings{
		Access: access.Policy{
			Version: access.Version,
			DM:      access.Gate{Mode: access.ModeAllowlist},
			Group:   access.GroupGate{Mode: access.ModeAll, Groups: []int64{-1001}},
			Rate:    access.RateCfg{PerUserHour: 30},
		},
		TrustedUsers: []allowlist.User{{ID: 42, Username: "example"}},
		Groups:       []Group{{ChatID: -1001, Title: "Community"}},
		Moderation: moderation.Config{Version: 1, Groups: map[string]*moderation.Group{
			"-1001": {Enabled: true, Mode: moderation.ModeShadow, Rules: []moderation.Rule{{ID: "links", Enabled: true, Match: moderation.Match{Type: moderation.MatchLink, Params: matchParams}}}},
		}},
		Voice:     VoiceSettings{TranscribeIncoming: true, ReplyMode: "mirror", Voice: "af_heart", MaxReplyChars: 500},
		Secretary: SecretarySettings{Enabled: true, Connected: true, UserChatID: 7, Instructions: "Be concise."},
	}
	groupsBody, err := json.Marshal(groupsFile{Version: 1, Groups: settings.Groups})
	require.NoError(t, err)
	require.NoError(t, WriteAtomic(dir+"/groups.json", groupsBody))

	require.NoError(t, Save(dir, &settings))
	loaded, err := Load(dir)
	require.NoError(t, err)
	require.Equal(t, settings.Access, loaded.Access)
	require.Equal(t, settings.TrustedUsers, loaded.TrustedUsers)
	require.Equal(t, settings.Groups, loaded.Groups)
	require.Equal(t, settings.Moderation.Version, loaded.Moderation.Version)
	require.Equal(t, settings.Moderation.Groups["-1001"].Enabled, loaded.Moderation.Groups["-1001"].Enabled)
	require.Equal(t, settings.Moderation.Groups["-1001"].Mode, loaded.Moderation.Groups["-1001"].Mode)
	require.Equal(t, settings.Moderation.Groups["-1001"].Rules[0].ID, loaded.Moderation.Groups["-1001"].Rules[0].ID)
	require.Equal(t, settings.Moderation.Groups["-1001"].Rules[0].Match.Type, loaded.Moderation.Groups["-1001"].Rules[0].Match.Type)
	require.JSONEq(t, string(settings.Moderation.Groups["-1001"].Rules[0].Match.Params), string(loaded.Moderation.Groups["-1001"].Rules[0].Match.Params))
	require.Equal(t, settings.Voice, loaded.Voice)
	require.Equal(t, settings.Secretary, loaded.Secretary)
}

func TestSaveRejectsInvalidSettings(t *testing.T) {
	dir := t.TempDir()
	settings := Settings{
		Access: access.Policy{Version: access.Version, DM: access.Gate{Mode: "broken"}, Group: access.GroupGate{Mode: access.ModeOff}},
		Voice:  VoiceSettings{ReplyMode: "off"},
	}
	require.Error(t, Save(dir, &settings))
}
