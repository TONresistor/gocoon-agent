package permissions

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestWhere_JSON_Roundtrip(t *testing.T) {
	cases := []struct {
		w   Where
		out string
	}{
		{0, `"none"`},
		{WhereDM, `"dm"`},
		{WhereGroup, `"group"`},
		{WhereHeartbeat, `"heartbeat"`},
		{WhereDM | WhereGroup, `["dm","group"]`},
		{WhereAll, `"all"`},
	}
	for _, tc := range cases {
		b, err := json.Marshal(tc.w)
		require.NoError(t, err)
		require.Equal(t, tc.out, string(b), "marshal %v", tc.w)
		var back Where
		require.NoError(t, json.Unmarshal(b, &back), "unmarshal %s", string(b))
		require.Equal(t, tc.w, back, "roundtrip %s", string(b))
	}
}

func TestWhere_UnmarshalAcceptsHumanForms(t *testing.T) {
	cases := map[string]Where{
		`"dm,group"`:       WhereDM | WhereGroup,
		`["dm","group"]`:   WhereDM | WhereGroup,
		`"all"`:            WhereAll,
		`"none"`:           0,
		`""`:               0,
		`"DM"`:             WhereDM,
		`["dm","dm","dm"]`: WhereDM,
	}
	for in, want := range cases {
		var w Where
		require.NoError(t, json.Unmarshal([]byte(in), &w), "input %s", in)
		require.Equal(t, want, w, "input %s", in)
	}
}

func TestWhere_UnmarshalRejectsGarbage(t *testing.T) {
	bad := []string{
		`"nope"`,
		`["dm","nope"]`,
		`42`,
		`{}`,
	}
	for _, in := range bad {
		var w Where
		err := json.Unmarshal([]byte(in), &w)
		require.Error(t, err, "input %s must fail", in)
	}
}

func TestPermission_Allows(t *testing.T) {
	type tcase struct {
		name string
		p    Permission
		ctx  Context
		want bool
	}
	cases := []tcase{
		{
			name: "disabled blocks everything",
			p:    Permission{Enabled: false, Admin: WhereAll, Anyone: WhereAll},
			ctx:  Context{Surface: WhereDM, IsOwner: true},
			want: false,
		},
		{
			name: "admin in DM, ton_send-style",
			p:    Permission{Enabled: true, Admin: WhereDM, Anyone: 0},
			ctx:  Context{Surface: WhereDM, IsOwner: true},
			want: true,
		},
		{
			name: "admin in group not allowed when Admin=DM only",
			p:    Permission{Enabled: true, Admin: WhereDM, Anyone: 0},
			ctx:  Context{Surface: WhereGroup, IsOwner: true},
			want: false,
		},
		{
			name: "guest (non-admin) in group, telegram_send_message buttons",
			p:    Permission{Enabled: true, Admin: WhereAll, Anyone: WhereGroup},
			ctx:  Context{Surface: WhereGroup, IsOwner: false},
			want: true,
		},
		{
			name: "business (non-admin in DM) blocked when Anyone has no DM bit",
			p:    Permission{Enabled: true, Admin: WhereAll, Anyone: WhereGroup},
			ctx:  Context{Surface: WhereDM, IsOwner: false},
			want: false,
		},
		{
			name: "heartbeat counted as admin",
			p:    Permission{Enabled: true, Admin: WhereAll, Anyone: 0},
			ctx:  Context{Surface: WhereHeartbeat, IsOwner: true},
			want: true,
		},
		{
			name: "heartbeat blocked when Admin excludes Heartbeat bit",
			p:    Permission{Enabled: true, Admin: WhereDM | WhereGroup, Anyone: 0},
			ctx:  Context{Surface: WhereHeartbeat, IsOwner: true},
			want: false,
		},

		{
			name: "People reach a tool promoted to trusted",
			p:    Permission{Enabled: true, Admin: WhereAll, Trusted: WhereDM, Anyone: 0},
			ctx:  Context{Surface: WhereDM, IsPeople: true},
			want: true,
		},
		{
			name: "People blocked from an owner-only tool (Trusted=0)",
			p:    Permission{Enabled: true, Admin: WhereDM, Trusted: 0, Anyone: 0},
			ctx:  Context{Surface: WhereDM, IsPeople: true},
			want: false,
		},
		{
			name: "monotonicity: People inherit an Anyone surface even with Trusted=0",
			p:    Permission{Enabled: true, Admin: WhereAll, Trusted: 0, Anyone: WhereGroup},
			ctx:  Context{Surface: WhereGroup, IsPeople: true},
			want: true,
		},
		{
			name: "monotonicity: owner inherits a Trusted surface not in Admin",
			p:    Permission{Enabled: true, Admin: WhereDM, Trusted: WhereGroup, Anyone: 0},
			ctx:  Context{Surface: WhereGroup, IsOwner: true},
			want: true,
		},
		{
			name: "anyone caller never reaches a trusted-only surface",
			p:    Permission{Enabled: true, Admin: WhereAll, Trusted: WhereGroup, Anyone: 0},
			ctx:  Context{Surface: WhereGroup, IsOwner: false, IsPeople: false},
			want: false,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, tc.want, tc.p.Allows(tc.ctx))
		})
	}
}

func TestLoad_MissingFileReturnsDefaultsOnly(t *testing.T) {
	r, err := Load(filepath.Join(t.TempDir(), "does-not-exist.json"))
	require.NoError(t, err)
	require.Empty(t, r.Warnings())

	p, ok := r.Effective("ton_send")
	require.True(t, ok)
	require.Equal(t, Defaults["ton_send"], p)
}

func TestRegistry_OnlyToolRestrictionIsAnAuthorizationBoundary(t *testing.T) {
	r := NewFromDefaults()
	require.NoError(t, r.Set("telegram_admin", Permission{Enabled: true, Admin: WhereDM | WhereGroup}))
	ctx := Context{Surface: WhereGroup, IsOwner: true, OnlyTool: "telegram_admin"}

	require.True(t, r.Allows("telegram_admin", ctx))
	require.False(t, r.Allows("memory_set", ctx))
	require.False(t, r.Allows("workspace_write", ctx))
	require.Equal(t, []string{"telegram_admin"}, r.AllowedNames(ctx, []string{"memory_set", "telegram_admin", "workspace_write"}))
}

func TestLoad_EmptyFileIsValid(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tools.json")
	require.NoError(t, os.WriteFile(path, []byte(`{"schemaVersion":1}`), 0o600))
	r, err := Load(path)
	require.NoError(t, err)
	require.Empty(t, r.Warnings())
	require.Equal(t, Defaults["ton_send"], must(r.Effective("ton_send")))
}

func TestLoad_OverridesAreShallowMergedPerField(t *testing.T) {

	path := filepath.Join(t.TempDir(), "tools.json")
	body := `{
	  "schemaVersion": 1,
	  "tools": {
	    "ton_send": { "enabled": false }
	  }
	}`
	require.NoError(t, os.WriteFile(path, []byte(body), 0o600))
	r, err := Load(path)
	require.NoError(t, err)

	got := must(r.Effective("ton_send"))
	require.False(t, got.Enabled, "user override applied")
	require.Equal(t, Defaults["ton_send"].Admin, got.Admin, "admin came from defaults")
	require.Equal(t, Defaults["ton_send"].Anyone, got.Anyone, "anyone came from defaults")

	require.Equal(t, Defaults["web_search"], must(r.Effective("web_search")))
}

func TestLoad_NewToolInDefaultsAppearsAutomatically(t *testing.T) {

	path := filepath.Join(t.TempDir(), "tools.json")
	body := `{"schemaVersion":1,"tools":{"web_fetch":{"enabled":false}}}`
	require.NoError(t, os.WriteFile(path, []byte(body), 0o600))

	r, err := Load(path)
	require.NoError(t, err)

	got, ok := r.Effective("memory_get")
	require.True(t, ok, "every default tool must appear in effective registry")
	require.Equal(t, Defaults["memory_get"], got)
}

func TestLoad_UnknownToolOverrideIsWarningNotError(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tools.json")
	body := `{"schemaVersion":1,"tools":{"removed_tool_xyz":{"enabled":false}}}`
	require.NoError(t, os.WriteFile(path, []byte(body), 0o600))

	r, err := Load(path)
	require.NoError(t, err, "stale override should not break startup")
	warnings := r.Warnings()
	require.Len(t, warnings, 1)
	require.Contains(t, warnings[0], "removed_tool_xyz")
}

func TestLoad_MalformedJSONFailsHard(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tools.json")
	require.NoError(t, os.WriteFile(path, []byte(`{not json`), 0o600))
	_, err := Load(path)
	require.Error(t, err)
}

func TestLoad_FutureSchemaVersionRefusedLoudly(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tools.json")
	require.NoError(t, os.WriteFile(path, []byte(`{"schemaVersion":99}`), 0o600))
	_, err := Load(path)
	require.Error(t, err)
	require.Contains(t, err.Error(), "newer than this binary supports")
}

func TestSave_PersistsDiffsOnly(t *testing.T) {
	r := NewFromDefaults()

	require.NoError(t, r.Set("ton_send", Permission{Enabled: true, Admin: WhereDM, Anyone: 0}))

	path := filepath.Join(t.TempDir(), "tools.json")
	require.NoError(t, r.Save(path))

	body, err := os.ReadFile(path)
	require.NoError(t, err)

	s := string(body)
	require.Contains(t, s, "ton_send")
	require.Contains(t, s, `"enabled": true`)
	require.NotContains(t, s, `"admin":`, "unchanged field must not be persisted")
	require.NotContains(t, s, `"anyone":`, "unchanged field must not be persisted")

	info, err := os.Stat(path)
	require.NoError(t, err)
	require.Equal(t, os.FileMode(0o600), info.Mode().Perm())
}

func TestSaveLoad_Roundtrip(t *testing.T) {
	r := NewFromDefaults()
	require.NoError(t, r.Set("ton_send", Permission{Enabled: false, Admin: WhereDM, Anyone: 0}))
	require.NoError(t, r.Set("web_fetch", Permission{Enabled: true, Admin: WhereDM, Anyone: WhereDM}))

	path := filepath.Join(t.TempDir(), "tools.json")
	require.NoError(t, r.Save(path))

	loaded, err := Load(path)
	require.NoError(t, err)
	require.Equal(t, must(r.Effective("ton_send")), must(loaded.Effective("ton_send")))
	require.Equal(t, must(r.Effective("web_fetch")), must(loaded.Effective("web_fetch")))
}

func TestAllowedNames_PreservesInputOrder(t *testing.T) {
	r := NewFromDefaults()
	in := []string{"web_search", "ton_send", "memory_get", "telegram_admin"}
	ctx := Context{Surface: WhereGroup, IsOwner: false}

	out := r.AllowedNames(ctx, in)

	require.Equal(t, []string{"web_search"}, out)
}

func TestDefaults_NoUnreachableTool(t *testing.T) {
	for name, p := range Defaults {
		if !p.Enabled {
			continue
		}
		require.NotEqual(t, Where(0), p.Admin|p.Anyone,
			"tool %q is enabled but has empty Admin AND Anyone — unreachable", name)
	}
}

func TestDefaults_FundMovingToolsDisabledAndNeverHeartbeat(t *testing.T) {
	fundMoving := []string{
		"ton_send", "jetton_send", "nft_send", "ton_swap",
		"uranus_buy", "uranus_sell", "uranus_deploy", "uranus_claim_fees",
		"telegram_chat_automation", "telegram_gifts", "request_star_payment",
	}
	for _, name := range fundMoving {
		p, ok := Defaults[name]
		require.True(t, ok, "missing permission for %s", name)
		require.False(t, p.Enabled, "%s must ship disabled", name)
		require.Equal(t, WhereDM, p.Admin, "%s must be callable only from an owner DM", name)
		require.Equal(t, Where(0), p.Trusted|p.Anyone, "%s must be owner-only", name)
	}
}

func TestRegistry_FundMovingToolsCannotBeWidened(t *testing.T) {
	r := NewFromDefaults()

	err := r.Set("ton_send", Permission{Enabled: true, Admin: WhereAll, Anyone: 0})
	require.ErrorContains(t, err, "locked to owner DM")

	err = r.Set("ton_send", Permission{Enabled: true, Admin: WhereDM, Anyone: WhereGroup})
	require.ErrorContains(t, err, "locked to owner DM")

	require.NoError(t, r.Set("ton_send", Permission{Enabled: true, Admin: WhereDM, Anyone: 0}))
	require.True(t, must(r.Effective("ton_send")).Enabled)
}

func TestLoad_FundMovingOverrideCannotWidenSurfaces(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tools.json")
	body := `{"schemaVersion":1,"tools":{"ton_send":{"enabled":true,"admin":"all"}}}`
	require.NoError(t, os.WriteFile(path, []byte(body), 0o600))

	_, err := Load(path)
	require.ErrorContains(t, err, "ton_send")
	require.ErrorContains(t, err, "locked to owner DM")
}

func TestPermission_Diff_EmptyWhenIdentical(t *testing.T) {
	p := Defaults["ton_send"]
	require.Empty(t, p.Diff(Defaults["ton_send"]))
}

func TestPermission_Diff_OnlyChangedFields(t *testing.T) {
	base := Defaults["ton_send"]
	mod := base
	mod.Enabled = !base.Enabled

	d := mod.Diff(base)
	require.Len(t, d, 1)
	require.Equal(t, !base.Enabled, d["enabled"])
}

func must[T any](v T, ok bool) T {
	if !ok {
		panic("must: value not present")
	}
	return v
}
