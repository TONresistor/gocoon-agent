package access

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

type fakeAllow map[int64]bool

func (f fakeAllow) Contains(id int64) bool { return f[id] }

func engineFor(p Policy) *Engine {
	e := &Engine{rl: newRateTracker()}
	e.current.Store(compile(&p))
	return e
}

func TestAllows_Matrix(t *testing.T) {
	people := fakeAllow{100: true}
	const (
		owner = 1
		trust = 100
		rando = 200
		g1    = -1001
		g2    = -1002
	)
	dm := func(uid int64, guest bool) Input {
		return Input{ChatID: uid, UserID: uid, ChatType: "private", IsGuest: guest}
	}
	grp := func(chat, uid int64) Input {
		return Input{ChatID: chat, UserID: uid, ChatType: "supergroup"}
	}
	guest := func(uid int64) Input {
		return Input{ChatID: uid, UserID: uid, ChatType: "private", IsGuest: true}
	}

	cases := []struct {
		name   string
		policy Policy
		in     Input
		owner  bool
		want   bool
	}{
		{"owner always passes (dm off)", Policy{DM: Gate{ModeOff}}, dm(owner, false), true, true},
		{"owner always passes (group off)", Policy{Group: GroupGate{Mode: ModeOff}}, grp(g1, owner), true, true},

		{"dm off rejects non-owner", Policy{DM: Gate{ModeOff}}, dm(rando, false), false, false},
		{"dm allowlist allows People", Policy{DM: Gate{ModeAllowlist}}, dm(trust, false), false, true},
		{"dm allowlist rejects stranger", Policy{DM: Gate{ModeAllowlist}}, dm(rando, false), false, false},
		{"dm all allows anyone", Policy{DM: Gate{ModeAll}}, dm(rando, false), false, true},

		{"group off rejects non-owner", Policy{Group: GroupGate{Mode: ModeOff}}, grp(g1, rando), false, false},
		{"group all allows member", Policy{Group: GroupGate{Mode: ModeAll}}, grp(g1, rando), false, true},
		{"group allowlist allows People", Policy{Group: GroupGate{Mode: ModeAllowlist}}, grp(g1, trust), false, true},
		{"group allowlist rejects stranger", Policy{Group: GroupGate{Mode: ModeAllowlist}}, grp(g1, rando), false, false},

		{"WHERE: member in listed group allowed", Policy{Group: GroupGate{Mode: ModeAll, Groups: []int64{g1}}}, grp(g1, rando), false, true},
		{"WHERE: member in unlisted group rejected", Policy{Group: GroupGate{Mode: ModeAll, Groups: []int64{g1}}}, grp(g2, rando), false, false},
		{"WHERE: guest skips the filter", Policy{Group: GroupGate{Mode: ModeAll, Groups: []int64{g1}}}, guest(rando), false, true},
		{"guest follows group mode (off rejects)", Policy{Group: GroupGate{Mode: ModeOff}}, guest(rando), false, false},
		{"guest follows group mode (allowlist allows People)", Policy{Group: GroupGate{Mode: ModeAllowlist}}, guest(trust), false, true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := engineFor(tc.policy).Allows(tc.in, tc.owner, people)
			if got != tc.want {
				t.Fatalf("Allows = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestAllowReply_RateLimit(t *testing.T) {
	e := engineFor(Policy{Group: GroupGate{Mode: ModeAll}, Rate: RateCfg{PerUserHour: 10}})

	for i := 0; i < 10; i++ {
		if !e.AllowReply(-1, 200, false) {
			t.Fatalf("reply %d should be allowed", i+1)
		}
	}
	if e.AllowReply(-1, 200, false) {
		t.Fatal("11th reply should be rate-limited")
	}
	if !e.AllowReply(-1, 200, true) {
		t.Fatal("owner must be exempt from the rate limit")
	}
}

func TestAllowReply_RateLimitFollowsUserAcrossChats(t *testing.T) {
	e := engineFor(Policy{Group: GroupGate{Mode: ModeAll}, Rate: RateCfg{PerUserHour: 1}})
	if !e.AllowReply(-100, 200, false) {
		t.Fatal("first chat should consume the user's quota")
	}
	if e.AllowReply(-200, 200, false) {
		t.Fatal("same user must not receive a fresh quota in another chat")
	}
	if !e.AllowReply(-200, 201, false) {
		t.Fatal("a different user should have an independent quota")
	}
}

func TestAllowReply_Unlimited(t *testing.T) {
	e := engineFor(Policy{Group: GroupGate{Mode: ModeAll}, Rate: RateCfg{PerUserHour: 0}})
	for i := 0; i < 100; i++ {
		if !e.AllowReply(-1, 200, false) {
			t.Fatalf("rate 0 = unlimited, reply %d should pass", i+1)
		}
	}
}

func TestAllowSecretaryReply_AlwaysCapped(t *testing.T) {
	e := engineFor(Policy{Rate: RateCfg{PerUserHour: 0}})
	for i := 0; i < SecretaryPerUserHour; i++ {
		if !e.AllowSecretaryReply(-1, 200) {
			t.Fatalf("secretary reply %d should be allowed", i+1)
		}
	}
	if e.AllowSecretaryReply(-2, 200) {
		t.Fatal("secretary traffic must remain capped when the normal rate is unlimited")
	}
}

func TestAllowSecretaryReply_HonorsStricterAccessCap(t *testing.T) {
	e := engineFor(Policy{Rate: RateCfg{PerUserHour: 1}})
	if !e.AllowSecretaryReply(-1, 200) {
		t.Fatal("first secretary reply should be allowed")
	}
	if e.AllowSecretaryReply(-1, 200) {
		t.Fatal("configured stricter cap should apply to secretary traffic")
	}
}

func TestRateTracker_WindowDecays(t *testing.T) {
	tr := newRateTracker()
	base := time.Unix(1_700_000_000, 0)
	for i := 0; i < 5; i++ {
		if !tr.allow(-1, 7, 5, base.Add(time.Duration(i)*time.Second)) {
			t.Fatalf("fill %d should pass", i)
		}
	}
	if tr.allow(-1, 7, 5, base.Add(6*time.Second)) {
		t.Fatal("6th within the hour should trip")
	}

	if !tr.allow(-1, 7, 5, base.Add(2*time.Hour)) {
		t.Fatal("after the window the cap should reset")
	}
}

func TestNewEngine_MissingFileIsOwnerOnly(t *testing.T) {
	e := NewEngine(filepath.Join(t.TempDir(), "nope.json"), nil)
	people := fakeAllow{}
	if e.Allows(Input{ChatType: "private", UserID: 5}, false, people) {
		t.Fatal("missing file must default to owner-only (reject non-owner DM)")
	}
	if !e.Allows(Input{ChatType: "private", UserID: 5}, true, people) {
		t.Fatal("owner must always pass")
	}
}

func TestEngine_ReloadPicksUpChange(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "access.json")
	if err := os.WriteFile(path, []byte(`{"version":1,"dm":{"mode":"off"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	e := NewEngine(path, nil)
	if e.Allows(Input{ChatType: "private", UserID: 5}, false, fakeAllow{}) {
		t.Fatal("dm off should reject")
	}

	if err := os.WriteFile(path, []byte(`{"version":1,"dm":{"mode":"all"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	future := time.Now().Add(2 * time.Second)
	_ = os.Chtimes(path, future, future)
	e.reload()
	if !e.Allows(Input{ChatType: "private", UserID: 5}, false, fakeAllow{}) {
		t.Fatal("dm all should allow after reload")
	}
}
