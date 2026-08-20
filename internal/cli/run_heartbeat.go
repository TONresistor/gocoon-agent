package cli

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/TONresistor/gocoon-agent/internal/config"
	"github.com/TONresistor/gocoon-agent/internal/heartbeat"
	"github.com/TONresistor/gocoon-agent/internal/inference"
	"github.com/TONresistor/gocoon-agent/internal/memory"
)

func buildHeartbeatRunner(cfg *config.Config, systemPrompt string, mem *memory.Store, agent *inference.Agent, logger *slog.Logger) *heartbeat.Runner {
	hbCfg := cfg.Heartbeat
	prompt := hbCfg.Prompt
	if prompt == "" {
		prompt = config.HeartbeatDefaultPrompt
	}
	intervalMs := hbCfg.IntervalMs
	if intervalMs <= 0 {
		intervalMs = config.HeartbeatDefaultIntervalMs
	}
	timeoutMs := hbCfg.TimeoutMs
	if timeoutMs <= 0 {
		timeoutMs = config.HeartbeatDefaultTimeoutMs
	}

	system := systemPrompt + "\n\n" +
		"You are running on a periodic heartbeat tick (no human user is asking you anything live). " +
		"Use your tools — workspace_read/write to consult and update HEARTBEAT.md, " +
		"memory_set/get/search for long-term facts, ton_get_balance to audit your wallet, " +
		"and telegram_send_message ONLY when there is something noteworthy to report."

	if dest := hbCfg.DestinationChatID; dest != 0 {
		system += fmt.Sprintf(" When you report, send it with telegram_send_message to Telegram chat_id %d — that is the destination your operator chose (a group or channel you manage). Use that chat_id, not anyone else.", dest)
	} else {
		hctx, hcancel := context.WithTimeout(context.Background(), 5*time.Second)
		adminID, ok, err := mem.GetAdminChatID(hctx)
		hcancel()
		switch {
		case err != nil:
			logger.Warn("heartbeat: read admin_chat_id failed", "err", err)
			system += " (admin chat_id is unknown — work autonomously and don't try to DM anyone)"
		case ok:
			system += fmt.Sprintf(" Your admin's Telegram chat_id is %d — use it as the destination for telegram_send_message.", adminID)
		default:
			system += " (no admin is configured — work autonomously and don't try to DM anyone)"
		}
	}

	return heartbeat.New(agent, heartbeat.Config{
		Enabled:  hbCfg.Enabled,
		Interval: time.Duration(intervalMs) * time.Millisecond,
		Timeout:  time.Duration(timeoutMs) * time.Millisecond,
		Prompt:   prompt,
		System:   system,
		Logger:   logger,
	})
}
