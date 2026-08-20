package heartbeat

import (
	"context"
	"log/slog"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/TONresistor/gocoon-agent/internal/tools/permissions"
)

type AgentRunner interface {
	RunOneShot(ctx context.Context, perm permissions.Context, system, userText string) (string, error)
}

type Config struct {
	Enabled  bool
	Interval time.Duration
	Prompt   string
	System   string
	Timeout  time.Duration
	Logger   *slog.Logger

	Report func(ctx context.Context, ok bool, summary string, durMs int64, errMsg string)
}

const reportSummaryMax = 4 * 1024

type Runner struct {
	cfg    Config
	agent  AgentRunner
	cancel context.CancelFunc
	wg     sync.WaitGroup

	running atomic.Bool
}

func New(agent AgentRunner, cfg Config) *Runner {
	if cfg.Interval <= 0 {
		cfg.Interval = time.Hour
	}
	if cfg.Interval < 60*time.Second {
		cfg.Interval = 60 * time.Second
	}
	if cfg.Timeout <= 0 {
		cfg.Timeout = 5 * time.Minute
	}
	if cfg.Logger == nil {
		cfg.Logger = slog.Default()
	}
	return &Runner{cfg: cfg, agent: agent}
}

func (r *Runner) Start(parent context.Context) {
	if !r.cfg.Enabled {
		r.cfg.Logger.Info("heartbeat: disabled by config")
		return
	}
	if r.cancel != nil {
		return
	}
	ctx, cancel := context.WithCancel(parent)
	r.cancel = cancel

	r.wg.Add(1)
	go func() {
		defer r.wg.Done()
		t := time.NewTicker(r.cfg.Interval)
		defer t.Stop()
		r.cfg.Logger.Info("heartbeat: started",
			"interval", r.cfg.Interval.String(),
			"timeout", r.cfg.Timeout.String())
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				r.fire(ctx)
			}
		}
	}()
}

func (r *Runner) Stop() {
	if r.cancel == nil {
		return
	}
	r.cancel()
	r.cancel = nil
	r.wg.Wait()
}

func (r *Runner) fire(parent context.Context) {
	if !r.running.CompareAndSwap(false, true) {
		r.cfg.Logger.Debug("heartbeat: skipping tick (previous still running)")
		return
	}
	defer r.running.Store(false)

	tickCtx, cancel := context.WithTimeout(parent, r.cfg.Timeout)
	defer cancel()
	started := time.Now()
	r.cfg.Logger.Info("heartbeat: tick start")

	perm := permissions.Context{Surface: permissions.WhereHeartbeat, IsOwner: true}
	out, err := r.agent.RunOneShot(tickCtx, perm, r.cfg.System, r.cfg.Prompt)
	dur := time.Since(started)
	if err != nil {
		r.cfg.Logger.Warn("heartbeat: tick failed", "dur", dur.String(), "err", err)
		r.report(parent, false, "", dur, err.Error())
		return
	}
	r.cfg.Logger.Info("heartbeat: tick done", "dur", dur.String())
	r.report(parent, true, out, dur, "")
}

func (r *Runner) report(parent context.Context, ok bool, summary string, dur time.Duration, errMsg string) {
	if r.cfg.Report == nil {
		return
	}
	summary = strings.TrimSpace(summary)
	if len(summary) > reportSummaryMax {
		summary = summary[:reportSummaryMax]
	}
	ctx, cancel := context.WithTimeout(parent, 8*time.Second)
	defer cancel()
	r.cfg.Report(ctx, ok, summary, dur.Milliseconds(), errMsg)
}
