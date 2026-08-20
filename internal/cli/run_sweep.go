package cli

import (
	"context"
	"log/slog"
	"time"

	"github.com/TONresistor/gocoon-agent/internal/memory"
)

const (
	pendingActionsTTL = 1 * time.Hour

	pendingActionsSweepInterval = 1 * time.Hour
)

func startMemorySweep(ctx context.Context, mem *memory.Store, keepMessages int, logger *slog.Logger) {
	go func() {
		ticker := time.NewTicker(pendingActionsSweepInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				sweepCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
				n1, err := mem.SweepPendingActions(sweepCtx, pendingActionsTTL)
				if err != nil {
					logger.Warn("memory: sweep pending_actions failed", "err", err)
				}
				n2, err := mem.SweepPendingInlineActions(sweepCtx, pendingActionsTTL)
				if err != nil {
					logger.Warn("memory: sweep pending_inline_actions failed", "err", err)
				}
				n3, err := mem.PruneMessages(sweepCtx, keepMessages)
				if err != nil {
					logger.Warn("memory: prune messages failed", "err", err)
				}
				cancel()
				if n1+n2 > 0 || n3 > 0 {
					logger.Info("memory: swept",
						"pending_actions", n1,
						"pending_inline_actions", n2,
						"messages_pruned", n3,
						"ttl", pendingActionsTTL.String(),
						"keep_messages", keepMessages)
				}
			}
		}
	}()
}
