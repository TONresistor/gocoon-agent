package moderation

import (
	"context"
	"encoding/json"
	"log/slog"
	"os"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

type Message struct {
	ChatID       int64
	UserID       int64
	MessageID    int
	Text         string
	IsForward    bool
	Media        string
	URLs         []string
	MentionCount int
	Now          time.Time

	Edited bool
}

type Decision struct {
	Matched     bool
	RuleID      string
	Action      string
	Prompt      string
	MuteSeconds int
	Shadow      bool
}

type compiledRule struct {
	id          string
	matcher     func(m Message, st evalState) bool
	action      string
	prompt      string
	muteSeconds int
}

type compiledGroup struct {
	mode         string
	exemptAdmins bool
	exemptUsers  map[int64]bool
	rules        []compiledRule
}

type compiled struct {
	groups map[int64]*compiledGroup
}

type Engine struct {
	path    string
	logger  *slog.Logger
	current atomic.Pointer[compiled]
	modTime atomic.Int64
	tracker *tracker
}

func NewEngine(path string, logger *slog.Logger) *Engine {
	if logger == nil {
		logger = slog.Default()
	}
	e := &Engine{path: path, logger: logger, tracker: newTracker()}
	e.current.Store(&compiled{groups: map[int64]*compiledGroup{}})
	e.reload()
	return e
}

func (e *Engine) Active() bool {
	c := e.current.Load()
	return c != nil && len(c.groups) > 0
}

func (e *Engine) ExemptsAdmins(chatID int64) bool {
	c := e.current.Load()
	if c == nil {
		return false
	}
	g := c.groups[chatID]
	return g != nil && g.exemptAdmins
}

func (e *Engine) WatchReload(ctx context.Context) {
	t := time.NewTicker(30 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			e.reload()
		}
	}
}

func (e *Engine) reload() {
	fi, err := os.Stat(e.path)
	if err != nil {
		if !os.IsNotExist(err) {
			e.logger.Warn("moderation: stat failed", "path", e.path, "err", err)
		}
		return
	}
	mt := fi.ModTime().UnixNano()
	if mt == e.modTime.Load() {
		return
	}
	cfg, err := loadFile(e.path)
	if err != nil {
		e.logger.Warn("moderation: reload failed, keeping previous config", "err", err)
		return
	}
	e.current.Store(compile(cfg, e.logger))
	e.modTime.Store(mt)
	groups := 0
	if cfg != nil {
		groups = len(cfg.Groups)
	}
	e.logger.Info("moderation: config loaded", "groups", groups)
}

func (e *Engine) Evaluate(m Message, isGroupAdmin bool) (Decision, bool) {
	c := e.current.Load()
	if c == nil {
		return Decision{}, false
	}
	g := c.groups[m.ChatID]
	if g == nil {
		return Decision{}, false
	}
	if m.Now.IsZero() {
		m.Now = time.Now()
	}

	var st evalState
	if !m.Edited {
		st = e.tracker.observe(m)
	}

	if g.exemptUsers[m.UserID] || (g.exemptAdmins && isGroupAdmin) {
		return Decision{}, true
	}

	for _, r := range g.rules {
		if r.matcher(m, st) {
			d := Decision{
				Matched:     true,
				RuleID:      r.id,
				Action:      r.action,
				Prompt:      r.prompt,
				MuteSeconds: r.muteSeconds,
				Shadow:      g.mode == ModeShadow,
			}
			return d, true
		}
	}
	return Decision{Matched: false}, true
}

func compile(cfg *Config, logger *slog.Logger) *compiled {
	out := &compiled{groups: map[int64]*compiledGroup{}}
	if cfg == nil {
		return out
	}
	for chatStr, g := range cfg.Groups {
		if g == nil || !g.Enabled {
			continue
		}
		chatID, err := strconv.ParseInt(strings.TrimSpace(chatStr), 10, 64)
		if err != nil {
			logger.Warn("moderation: bad chat_id key, skipping group", "key", chatStr)
			continue
		}
		cg := &compiledGroup{
			mode:         g.Mode,
			exemptAdmins: g.ExemptAdmins,
			exemptUsers:  map[int64]bool{},
		}
		for _, u := range g.ExemptUsers {
			cg.exemptUsers[u] = true
		}
		for _, r := range g.Rules {
			if !r.Enabled {
				continue
			}
			matcher, err := compileMatch(r.Match)
			if err != nil {
				logger.Warn("moderation: bad rule, skipping", "rule", r.ID, "err", err)
				continue
			}
			action, prompt, muteSeconds, err := compileAction(r.Action)
			if err != nil {
				logger.Warn("moderation: bad action, skipping rule", "rule", r.ID, "err", err)
				continue
			}
			cg.rules = append(cg.rules, compiledRule{
				id: r.ID, matcher: matcher, action: action, prompt: prompt, muteSeconds: muteSeconds,
			})
		}
		out.groups[chatID] = cg
	}
	return out
}

const (
	defaultMuteSeconds = 3600

	minMuteSeconds = 30
)

func compileAction(a Action) (action, prompt string, muteSeconds int, err error) {
	switch a.Type {
	case ActionDelete, ActionBan, ActionKick, ActionNothing:
		return a.Type, "", 0, nil
	case ActionMute:
		secs := defaultMuteSeconds
		if len(a.Params) > 0 {
			var p muteParams
			if err := json.Unmarshal(a.Params, &p); err != nil {
				return "", "", 0, err
			}
			if p.Seconds > 0 {
				secs = p.Seconds
			}
		}
		if secs < minMuteSeconds {
			secs = minMuteSeconds
		}
		return ActionMute, "", secs, nil
	case ActionPrompt:
		var p promptParams
		if len(a.Params) > 0 {
			if err := json.Unmarshal(a.Params, &p); err != nil {
				return "", "", 0, err
			}
		}
		return ActionPrompt, strings.TrimSpace(p.Prompt), 0, nil
	default:

		return ActionNothing, "", 0, nil
	}
}

type evalState struct {
	windowTimes []time.Time
	sameTextRun int
}
