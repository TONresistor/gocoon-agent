package permissions

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

type Where uint8

const (
	WhereDM Where = 1 << iota
	WhereGroup
	WhereHeartbeat
)

const WhereAll = WhereDM | WhereGroup | WhereHeartbeat

var whereBits = []Where{WhereDM, WhereGroup, WhereHeartbeat}

var whereNames = map[Where]string{
	WhereDM:        "dm",
	WhereGroup:     "group",
	WhereHeartbeat: "heartbeat",
}

var whereByName = func() map[string]Where {
	m := make(map[string]Where, len(whereNames))
	for w, n := range whereNames {
		m[n] = w
	}
	return m
}()

func (w Where) Allows(surface Where) bool { return w&surface != 0 }

func (w Where) Bits() []Where {
	out := make([]Where, 0, 3)
	for _, b := range whereBits {
		if w&b != 0 {
			out = append(out, b)
		}
	}
	return out
}

func (w Where) String() string {
	if w == 0 {
		return "none"
	}
	if w == WhereAll {
		return "all"
	}
	parts := make([]string, 0, 3)
	for _, b := range w.Bits() {
		parts = append(parts, whereNames[b])
	}
	return strings.Join(parts, ",")
}

func (w Where) MarshalJSON() ([]byte, error) {
	if w == 0 {
		return json.Marshal("none")
	}
	if w == WhereAll {
		return json.Marshal("all")
	}
	parts := make([]string, 0, 3)
	for _, b := range w.Bits() {
		parts = append(parts, whereNames[b])
	}
	if len(parts) == 1 {
		return json.Marshal(parts[0])
	}
	return json.Marshal(parts)
}

func (w *Where) UnmarshalJSON(b []byte) error {
	var s string
	if err := json.Unmarshal(b, &s); err == nil {
		return w.fromString(s)
	}
	var arr []string
	if err := json.Unmarshal(b, &arr); err != nil {
		return fmt.Errorf("permissions: where must be string or []string, got %s", string(b))
	}
	var out Where
	for _, name := range arr {
		bit, err := parseWhereName(name)
		if err != nil {
			return err
		}
		out |= bit
	}
	*w = out
	return nil
}

func (w *Where) fromString(s string) error {
	s = strings.TrimSpace(strings.ToLower(s))
	switch s {
	case "", "none":
		*w = 0
		return nil
	case "all":
		*w = WhereAll
		return nil
	}
	var out Where
	for _, name := range strings.Split(s, ",") {
		bit, err := parseWhereName(name)
		if err != nil {
			return err
		}
		out |= bit
	}
	*w = out
	return nil
}

func parseWhereName(name string) (Where, error) {
	name = strings.TrimSpace(strings.ToLower(name))
	bit, ok := whereByName[name]
	if !ok {
		return 0, fmt.Errorf("permissions: unknown surface %q (want dm|group|heartbeat|all|none)", name)
	}
	return bit, nil
}

type Permission struct {
	Enabled bool  `json:"enabled"`
	Admin   Where `json:"admin"`
	Trusted Where `json:"trusted,omitempty"`
	Anyone  Where `json:"anyone"`
}

type Context struct {
	Surface Where

	IsOwner bool

	IsPeople bool

	OnlyTool string
}

func (p Permission) Allows(ctx Context) bool {
	if !p.Enabled {
		return false
	}
	allowed := p.Anyone
	switch {
	case ctx.IsOwner:
		allowed |= p.Admin | p.Trusted
	case ctx.IsPeople:
		allowed |= p.Trusted
	}
	return allowed&ctx.Surface != 0
}

func (p Permission) Diff(base Permission) map[string]any {
	out := map[string]any{}
	if p.Enabled != base.Enabled {
		out["enabled"] = p.Enabled
	}
	if p.Admin != base.Admin {
		out["admin"] = p.Admin
	}
	if p.Trusted != base.Trusted {
		out["trusted"] = p.Trusted
	}
	if p.Anyone != base.Anyone {
		out["anyone"] = p.Anyone
	}
	return out
}

func SortedToolNames(m map[string]Permission) []string {
	names := make([]string, 0, len(m))
	for n := range m {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}
