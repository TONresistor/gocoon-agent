package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"path/filepath"
	"sync"
	"time"

	"github.com/TONresistor/gocoon-agent/internal/access"
	"github.com/TONresistor/gocoon-agent/internal/bot"
	"github.com/TONresistor/gocoon-agent/internal/bot/telegram"
	"github.com/TONresistor/gocoon-agent/internal/config"
	"github.com/TONresistor/gocoon-agent/internal/heartbeat"
	"github.com/TONresistor/gocoon-agent/internal/inference"
	"github.com/TONresistor/gocoon-agent/internal/memory"
	"github.com/TONresistor/gocoon-agent/internal/moderation"
	"github.com/TONresistor/gocoon-agent/internal/runner"
	appruntime "github.com/TONresistor/gocoon-agent/internal/runtime"
	"github.com/TONresistor/gocoon-agent/internal/supervisor"
	"github.com/TONresistor/gocoon-agent/internal/tools"
	"github.com/TONresistor/gocoon-agent/internal/tools/permissions"
	"github.com/TONresistor/gocoon-agent/internal/workspace"
	"github.com/TONresistor/gocoon-agent/pkg/allowlist"
	"github.com/TONresistor/gocoon-agent/pkg/wallet"
)

type BotRuntime struct {
	cfg         *config.Config
	opts        RunOptions
	ui          *runUI
	logger      *slog.Logger
	childWriter io.Writer

	mu          sync.Mutex
	sup         *supervisor.Supervisor
	mem         *memory.Store
	ws          *workspace.Store
	tg          *telegram.Adapter
	hb          *heartbeat.Runner
	registry    *tools.Registry
	botUsername string
	toolCount   int

	pollCtx    context.Context
	pollCancel context.CancelFunc
	pollDone   chan struct{}
	pollErr    error
}

func NewBotRuntime(cfg *config.Config, opts RunOptions, ui *runUI, logger *slog.Logger, childWriter io.Writer) *BotRuntime {
	return &BotRuntime{
		cfg:         cfg,
		opts:        opts,
		ui:          ui,
		logger:      logger,
		childWriter: childWriter,
	}
}

func (r *BotRuntime) Username() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.botUsername
}

func (r *BotRuntime) ToolCount() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.toolCount
}

func (r *BotRuntime) PollerDone() <-chan struct{} {
	return r.pollDone
}

func (r *BotRuntime) Start(ctx context.Context, sink appruntime.EventSink) (retErr error) {
	if r.cfg == nil {
		return errors.New("runtime: missing config")
	}
	dataDir := config.DefaultDir()
	cocoonDir, err := config.ExpandHome(r.cfg.CocoonDataDir)
	if err != nil {
		return err
	}
	clientCfgPath := filepath.Join(cocoonDir, "client-config.json")

	defer func() {
		if retErr != nil {
			r.releaseAll(context.Background())
		}
	}()

	emitInfo(sink, "preflight agent TON wallet")
	if err := preflightAgentWallet(wallet.DefaultPath()); err != nil {
		return err
	}
	r.uiOK("agent TON wallet ready")

	emitInfo(sink, "extracting gocoon runner")
	runnerPath, err := runner.Extract(dataDir)
	if err != nil {
		return err
	}
	r.logger.Info("runner extracted", "path", runnerPath)
	r.uiOK("gocoon runner extracted")

	emitInfo(sink, "preflight cocoon wallet balance")
	if err := preflightCocoonWalletBalance(ctx, filepath.Join(cocoonDir, "wallet.json"), clientCfgPath, runner.GocoonPath(dataDir), r.ui, r.logger); err != nil {
		return err
	}

	emitInfo(sink, "opening history database")
	mem, err := memory.Open(filepath.Join(dataDir, "history.db"))
	if err != nil {
		return err
	}
	r.mem = mem
	r.uiOK("history database opened")
	if adminID, ok, err := mem.GetAdminChatID(ctx); err != nil {
		r.logger.Warn("admin: read failed", "err", err)
		r.uiWarn("admin unavailable — Telegram messages will be rejected")
	} else if ok {
		r.uiOK(fmt.Sprintf("admin loaded %d", adminID))
	} else {
		r.logger.Warn("admin: not configured")
		r.uiWarn("no admin configured — set one with `gocoon-agent admin set <chat_id>`")
	}

	workspaceRoot := filepath.Join(dataDir, "workspace")
	systemPrompt := normalizeSystemPrompt(r.cfg.SystemPrompt)
	ws, err := workspace.NewStore(workspaceRoot)
	if err != nil {
		r.logger.Warn("workspace: init failed — SOUL.md and workspace tools disabled", "err", err)
		r.uiWarn("workspace unavailable — SOUL.md and workspace tools disabled")
	} else {
		r.ws = ws
		soul, seeded, err := readOrSeedWorkspaceFile(ws, "SOUL.md", defaultSoulMd)
		if err != nil {
			r.logger.Warn("workspace: SOUL.md unavailable", "err", err)
			r.uiWarn("SOUL.md unavailable — using base system prompt")
		} else {
			systemPrompt = composeSystemPrompt(r.cfg.SystemPrompt, soul)
			if seeded {
				r.uiOK("SOUL.md seeded")
			} else {
				r.uiOK("SOUL.md loaded")
			}
		}

		if _, hbSeeded, err := readOrSeedWorkspaceFile(ws, "HEARTBEAT.md", defaultHeartbeatMd); err != nil {
			r.logger.Warn("workspace: HEARTBEAT.md seed failed", "err", err)
		} else if hbSeeded {
			r.uiOK("HEARTBEAT.md seeded")
		}
	}

	emitInfo(sink, "starting COCOON supervisor")
	r.uiStep("starting COCOON runner...")
	runnerVerbosity := 0
	if r.opts.Debug {
		runnerVerbosity = 1
	}
	sup := supervisor.New(supervisor.Config{
		BinaryPath: runnerPath,
		ConfigPath: clientCfgPath,
		HealthURL:  "http://127.0.0.1:10000/v1/models",
		StartGrace: 60 * time.Second,
		Verbosity:  runnerVerbosity,
		Logger:     r.logger,
		Stdout:     r.childWriter,
		Stderr:     r.childWriter,
	})
	startCtx, cancelStart := context.WithTimeout(ctx, 90*time.Second)
	if err := sup.Start(startCtx); err != nil {
		cancelStart()
		return err
	}
	cancelStart()
	r.sup = sup
	r.uiOK("COCOON inference ready")

	emitInfo(sink, "building tool registry")
	inf := inference.New(inference.Config{
		BaseURL:      "http://127.0.0.1:10000/v1",
		Model:        r.cfg.Model,
		Timeout:      5 * time.Minute,
		TempProvider: func() float32 { return r.cfg.Generation.Temperature },
	})
	fwd := &senderForwarder{}
	registry, walletViewer, err := buildToolRegistry(ctx, r.cfg, r.mem, r.ws, cocoonDir, r.logger, r.ui, fwd)
	if err != nil {
		return err
	}
	r.mu.Lock()
	r.registry = registry
	r.toolCount = registry.Len()
	r.mu.Unlock()

	permsPath := toolsJSONPath()
	perms, err := permissions.Load(permsPath)
	if err != nil {
		return fmt.Errorf("permissions: %w", err)
	}
	for _, w := range perms.Warnings() {
		r.logger.Warn("permissions: " + w)
	}
	agent := inference.NewAgent(inf, registry, inference.AgentConfig{
		MaxIterations: r.cfg.MaxToolIterations,
		Logger:        r.logger,
		Permissions:   perms,
	})
	adapter := agentAdapter{agent}
	r.logger.Info("tools: permission registry loaded",
		"path", permsPath,
		"tools", len(perms.All()))

	allowPath := filepath.Join(dataDir, "allowlist.json")
	allow, aerr := allowlist.Load(allowPath)
	if aerr != nil {
		r.logger.Warn("allowlist: load failed (falling back to admin-only)",
			"path", allowPath, "err", aerr)
		allow = allowlist.Empty()
	}
	if allow.Len() > 0 {
		r.uiOK(fmt.Sprintf("allowlist loaded (%d trusted users)", allow.Len()))
	}

	modEngine := moderation.NewEngine(filepath.Join(dataDir, "moderation.json"), r.logger)

	accessEngine := access.NewEngine(filepath.Join(dataDir, "access.json"), r.logger)

	var transcriber bot.Transcriber
	var voiceReplier bot.VoiceReplier
	if r.cfg.Providers.OpenRouter.APIKey != "" {
		vb := newVoiceBridge(r.cfg.Providers.OpenRouter, fwd)
		transcriber = vb
		voiceReplier = vb
	}
	localReports := newLocalStateReporter(dataDir)

	h := bot.NewHandler(bot.Config{
		SystemPrompt:       systemPrompt,
		HistoryMaxMessages: r.cfg.HistoryMaxMessages,
		Store:              memoryAdapter{r.mem},
		Reasoner:           adapter,
		BusinessReasoner:   adapter,
		GuestReasoner:      adapter,
		Sender:             fwd,
		Logger:             r.logger,
		ToolLister:         registryLister{registry},
		WalletViewer:       walletViewer,
		ToolExecutor:       authorizedToolExecutor{tools: registry, permissions: perms},
		Allowlist:          allow,
		Access:             accessEngine,
		Moderation:         modEngine,
		APICaller:          fwd,
		MembershipReporter: localReports,
		SecretaryReporter:  localReports,
		IsSecretaryEnabled: func() bool { return secretaryEnabled(filepath.Join(dataDir, "secretary.json")) },
		SecretaryInstructions: func() string {
			return secretaryInstructions(filepath.Join(dataDir, "workspace", "SECRETARY.md"))
		},
		Transcriber:   transcriber,
		VoiceReplier:  voiceReplier,
		VoiceSettings: func() bot.VoiceSettings { return voiceSettings(filepath.Join(dataDir, "voice.json")) },
	})

	emitInfo(sink, "connecting Telegram bot")
	tg, err := telegram.New(ctx, r.cfg.TelegramBotToken, h, r.mem, r.logger)
	if err != nil {
		return err
	}
	fwd.inner = tg
	r.tg = tg

	r.mu.Lock()
	r.botUsername = tg.Username()
	r.mu.Unlock()
	if r.botUsername != "" {
		r.uiOK("Telegram bot connected as @" + r.botUsername)
	} else {
		r.uiOK("Telegram bot connected")
	}

	pollCtx, pollCancel := context.WithCancel(context.Background())
	r.pollCtx = pollCtx
	r.pollCancel = pollCancel

	keepMessages := r.cfg.HistoryMaxMessages * 10
	if keepMessages < 200 {
		keepMessages = 200
	}
	startMemorySweep(pollCtx, r.mem, keepMessages, r.logger)
	go modEngine.WatchReload(pollCtx)
	go accessEngine.WatchReload(pollCtx)

	hb := buildHeartbeatRunner(r.cfg, systemPrompt, r.mem, agent, r.logger)
	hb.Start(pollCtx)
	r.hb = hb
	if r.cfg.Heartbeat.Enabled {
		r.uiOK("heartbeat enabled")
	} else {
		r.uiStep("heartbeat disabled")
	}

	r.logger.Info("gocoon-agent: bot started")
	r.uiReady()

	r.pollDone = make(chan struct{})
	go func() {
		defer close(r.pollDone)
		if err := tg.Run(pollCtx); err != nil {
			r.mu.Lock()
			r.pollErr = err
			r.mu.Unlock()
			r.logger.Warn("telegram poller exited", "err", err)
		}
	}()
	return nil
}

func (r *BotRuntime) Stop(ctx context.Context) error {
	r.releaseAll(ctx)
	r.mu.Lock()
	err := r.pollErr
	r.mu.Unlock()
	return err
}

func (r *BotRuntime) releaseAll(ctx context.Context) {
	if r.pollCancel != nil {
		r.pollCancel()
		r.pollCancel = nil
	}
	if r.hb != nil {
		r.hb.Stop()
		r.hb = nil
	}
	if r.pollDone != nil {
		select {
		case <-r.pollDone:
		case <-ctx.Done():

		}
		r.pollDone = nil
	}
	if r.sup != nil {
		r.sup.Stop()
		r.sup = nil
	}
	if r.mem != nil {
		_ = r.mem.Close()
		r.mem = nil
	}
	r.mu.Lock()
	r.registry = nil
	r.toolCount = 0
	r.botUsername = ""
	r.mu.Unlock()
}

func (r *BotRuntime) uiOK(msg string) {
	if r.ui != nil {
		r.ui.OK(msg)
	}
}
func (r *BotRuntime) uiWarn(msg string) {
	if r.ui != nil {
		r.ui.Warn(msg)
	}
}
func (r *BotRuntime) uiStep(msg string) {
	if r.ui != nil {
		r.ui.Step(msg)
	}
}
func (r *BotRuntime) uiReady() {
	if r.ui != nil {
		r.ui.Ready()
	}
}

func emitInfo(sink appruntime.EventSink, message string) {
	if sink == nil {
		return
	}
	sink.Emit(appruntime.Event{Kind: appruntime.EventInfo, Message: message})
}
