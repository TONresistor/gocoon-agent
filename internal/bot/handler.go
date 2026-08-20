package bot

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"sync"

	"github.com/TONresistor/gocoon-agent/internal/tools/permissions"
)

type Handler struct {
	cfg  Config
	conv keyedMutex

	groupAdmins *groupAdminCache

	escalator *modEscalator
}

type keyedMutex struct {
	mu sync.Mutex
	m  map[string]*sync.Mutex
}

func (k *keyedMutex) lock(key string) func() {
	k.mu.Lock()
	if k.m == nil {
		k.m = make(map[string]*sync.Mutex)
	}
	m, ok := k.m[key]
	if !ok {
		m = &sync.Mutex{}
		k.m[key] = m
	}
	k.mu.Unlock()
	m.Lock()
	return m.Unlock
}

func NewHandler(cfg Config) *Handler {
	if cfg.HistoryMaxMessages == 0 {
		cfg.HistoryMaxMessages = 20
	}
	if cfg.Logger == nil {
		cfg.Logger = slog.Default()
	}
	h := &Handler{cfg: cfg}
	if cfg.Moderation != nil && cfg.APICaller != nil {
		h.groupAdmins = newGroupAdminCache(cfg.APICaller)
		h.escalator = newModEscalator(maxConcurrentEscalations)
	}
	return h
}

func truncForLog(s string, max int) string {
	s = strings.ReplaceAll(s, "\n", " ")
	if len(s) <= max {
		return s
	}
	return s[:max] + "…"
}

func (h *Handler) reply(ctx context.Context, in Incoming, text string) error {
	if in.IsGuest {
		return h.cfg.Sender.AnswerGuestQuery(ctx, in.GuestQueryID, text)
	}
	return h.cfg.Sender.Send(ctx, in.ChatID, text, in.MessageID)
}

func (h *Handler) permContext(chatType ChatType, userID, adminID int64) permissions.Context {
	surface := permissions.WhereGroup
	if chatType == ChatTypePrivate {
		surface = permissions.WhereDM
	}
	isOwner := userID == adminID && adminID != 0
	isPeople := !isOwner && h.cfg.Allowlist != nil && h.cfg.Allowlist.Contains(userID)
	return permissions.Context{Surface: surface, IsOwner: isOwner, IsPeople: isPeople}
}

func (h *Handler) finalizeReply(ctx context.Context, sessionKey string, reply string) (text string, shouldSend bool, err error) {
	reply = strings.TrimSpace(reply)
	if reply == "" {
		h.cfg.Logger.Info("bot: empty final assistant text — turn delivered via tools",
			"session_key", sessionKey)
		return "", false, nil
	}
	if err := h.cfg.Store.Append(ctx, sessionKey, RoleAssistant, reply); err != nil {
		return "", false, fmt.Errorf("bot: store assistant msg: %w", err)
	}
	return reply, true, nil
}

func (h *Handler) reasonerFor(in Incoming) Reasoner {
	if in.IsGuest && h.cfg.GuestReasoner != nil {
		return h.cfg.GuestReasoner
	}
	return h.cfg.Reasoner
}
