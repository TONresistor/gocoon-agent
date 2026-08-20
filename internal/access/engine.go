package access

import (
	"context"
	"log/slog"
	"os"
	"sync/atomic"
	"time"
)

type Input struct {
	ChatID   int64
	UserID   int64
	ChatType string
	IsGuest  bool
}

type Allowlist interface {
	Contains(userID int64) bool
}

type compiled struct {
	dmMode    string
	groupMode string
	groups    map[int64]bool
	rate      int
}

type Engine struct {
	path    string
	logger  *slog.Logger
	current atomic.Pointer[compiled]
	modTime atomic.Int64
	rl      *rateTracker
}

const SecretaryPerUserHour = 10

func NewEngine(path string, logger *slog.Logger) *Engine {
	if logger == nil {
		logger = slog.Default()
	}
	e := &Engine{path: path, logger: logger, rl: newRateTracker()}
	e.current.Store(&compiled{dmMode: ModeOff, groupMode: ModeOff})
	e.reload()
	return e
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
			e.logger.Warn("access: stat failed", "path", e.path, "err", err)
		}
		return
	}
	mt := fi.ModTime().UnixNano()
	if mt == e.modTime.Load() {
		return
	}
	p, err := loadFile(e.path)
	if err != nil {
		e.logger.Warn("access: reload failed, keeping previous policy", "err", err)
		return
	}
	e.current.Store(compile(p))
	e.modTime.Store(mt)
	c := e.current.Load()
	e.logger.Info("access: policy loaded", "dm", c.dmMode, "group", c.groupMode,
		"where_groups", len(c.groups), "rate_per_hour", c.rate)
}

func compile(p *Policy) *compiled {
	if p == nil {
		return &compiled{dmMode: ModeOff, groupMode: ModeOff}
	}
	c := &compiled{
		dmMode:    normMode(p.DM.Mode),
		groupMode: normMode(p.Group.Mode),
		rate:      p.Rate.PerUserHour,
	}
	if len(p.Group.Groups) > 0 {
		c.groups = make(map[int64]bool, len(p.Group.Groups))
		for _, id := range p.Group.Groups {
			c.groups[id] = true
		}
	}
	return c
}

func normMode(m string) string {
	switch m {
	case ModeAllowlist, ModeAll:
		return m
	default:
		return ModeOff
	}
}

func (e *Engine) Allows(in Input, isOwner bool, people Allowlist) bool {
	if isOwner {
		return true
	}
	c := e.current.Load()
	if c == nil {
		return false
	}
	if in.ChatType == "private" && !in.IsGuest {
		return modeAllows(c.dmMode, in.UserID, people)
	}

	if !in.IsGuest && isGroupType(in.ChatType) && len(c.groups) > 0 && !c.groups[in.ChatID] {
		return false
	}
	return modeAllows(c.groupMode, in.UserID, people)
}

func (e *Engine) AllowReply(chatID, userID int64, isOwner bool) bool {
	if isOwner {
		return true
	}
	c := e.current.Load()
	if c == nil {
		return true
	}
	return e.rl.allow(chatID, userID, c.rate, time.Now())
}

func (e *Engine) AllowSecretaryReply(chatID, userID int64) bool {
	rate := SecretaryPerUserHour
	if c := e.current.Load(); c != nil && c.rate > 0 && c.rate < rate {
		rate = c.rate
	}
	return e.rl.allow(chatID, userID, rate, time.Now())
}

func modeAllows(mode string, userID int64, people Allowlist) bool {
	switch mode {
	case ModeAll:
		return true
	case ModeAllowlist:
		return people != nil && people.Contains(userID)
	default:
		return false
	}
}

func isGroupType(t string) bool {
	return t == "group" || t == "supergroup"
}
