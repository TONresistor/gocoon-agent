package bot

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/TONresistor/gocoon-agent/internal/access"
	"github.com/TONresistor/gocoon-agent/internal/toolcontext"
	"github.com/TONresistor/gocoon-agent/internal/turnstatus"
)

func (h *Handler) OnMessage(ctx context.Context, in Incoming) error {

	if h.moderate(ctx, in, false) {
		return nil
	}

	adminID, ok, err := h.cfg.Store.GetAdminChatID(ctx)
	if err != nil {
		h.cfg.Logger.Warn("bot: admin lookup failed", "err", err)
		return nil
	}
	if !ok {
		h.cfg.Logger.Warn("bot: rejected message because no admin is configured",
			"user", in.UserID, "chat", in.ChatID, "is_guest", in.IsGuest)
		return nil
	}
	isOwner := in.UserID == adminID && adminID != 0
	if !h.authorize(in, isOwner) {
		h.cfg.Logger.Info("bot: rejected (access)",
			"user", in.UserID, "chat", in.ChatID, "chat_type", in.ChatType,
			"is_guest", in.IsGuest, "text_prefix", truncForLog(in.Text, 60))
		return nil
	}

	if !shouldRespond(in) {
		return nil
	}

	rateReserved := false
	if !isOwner && h.cfg.Access != nil && in.Text == "" && in.VoiceFileID != "" &&
		h.voiceTranscribeEnabled() && in.VoiceDurationSec <= maxVoiceInputSeconds {
		if !h.cfg.Access.AllowReply(in.ChatID, in.UserID, false) {
			h.cfg.Logger.Info("bot: rate-limited non-owner voice before transcription",
				"user", in.UserID, "chat", in.ChatID)
			return nil
		}
		rateReserved = true
	}

	if in.Text == "" && in.VoiceFileID != "" && h.voiceTranscribeEnabled() {
		text, ok := h.transcribeVoice(ctx, in)
		if !ok {
			return nil
		}
		in.Text = text
	}

	if in.Text == "" {
		return h.reply(ctx, in, "v1 supports text messages only")
	}

	if strings.HasPrefix(in.Text, "/") {
		return h.handleCommand(ctx, in)
	}

	if !isOwner && h.cfg.Access != nil && !rateReserved && !h.cfg.Access.AllowReply(in.ChatID, in.UserID, isOwner) {
		h.cfg.Logger.Info("bot: rate-limited non-owner turn",
			"user", in.UserID, "chat", in.ChatID)
		return nil
	}

	_ = h.cfg.Sender.Typing(ctx, in.ChatID)
	stopTyping := h.keepTyping(ctx, in.ChatID)
	defer stopTyping()

	var mgr *statusManager
	var ls liveStatusSender
	if !in.IsGuest && in.ChatType == ChatTypePrivate {
		if s, ok := h.cfg.Sender.(liveStatusSender); ok {
			ls = s
			mgr = newStatusManager(ctx, ls, in.ChatID, in.MessageID)
		}
	}
	if mgr != nil {
		ctx = turnstatus.WithProgress(ctx, mgr.note)
	}

	reply, send, err := h.Converse(ctx, in, adminID)
	if err != nil {
		mgr.stop()
		h.cfg.Logger.Warn("bot: inference failed", "user", in.UserID, "chat", in.ChatID, "err", err)
		return h.reply(ctx, in, "sorry, I can't reason right now — try again in a moment")
	}
	mgr.stop()
	if !send {

		return nil
	}

	if ls != nil && !h.wantVoiceReply(in, reply) {
		if err := ls.SendRichMessage(ctx, in.ChatID, reply); err == nil {
			return nil
		}
		h.cfg.Logger.Warn("bot: rich send failed, falling back to plain", "chat", in.ChatID)
	}
	if err := h.deliverReply(ctx, in, reply); err != nil {
		return fmt.Errorf("bot: send reply: %w", err)
	}
	return nil
}

const turnTimeout = 120 * time.Second

const taskTurnTimeout = 5 * time.Minute

func (h *Handler) Converse(ctx context.Context, in Incoming, adminID int64) (reply string, send bool, err error) {
	ctx, cancel := context.WithTimeout(ctx, turnTimeout)
	defer cancel()
	ctx = withIncomingToolDestination(ctx, in)
	sessionKey := sessionKeyFor(in)

	defer h.conv.lock(sessionKey)()
	if err := h.cfg.Store.Append(ctx, sessionKey, RoleUser, in.Text); err != nil {
		return "", false, fmt.Errorf("bot: store user msg: %w", err)
	}
	history, err := h.cfg.Store.Recent(ctx, sessionKey, h.cfg.HistoryMaxMessages)
	if err != nil {
		return "", false, fmt.Errorf("bot: load history: %w", err)
	}
	sys := h.systemPromptFor(ctx, in)
	reasoner := h.reasonerFor(in)
	perm := h.permContext(in.ChatType, in.UserID, adminID)
	out, err := reasoner.Chat(ctx, perm, sys, history)
	if err != nil {
		return "", false, err
	}
	return h.finalizeReply(ctx, sessionKey, out)
}

func (h *Handler) ConverseFresh(ctx context.Context, in Incoming, adminID int64) (reply string, send bool, err error) {
	ctx, cancel := context.WithTimeout(ctx, taskTurnTimeout)
	defer cancel()
	ctx = withIncomingToolDestination(ctx, in)
	history := []Message{{Role: RoleUser, Content: in.Text}}
	sys := h.systemPromptFor(ctx, in)
	reasoner := h.reasonerFor(in)
	perm := h.permContext(in.ChatType, in.UserID, adminID)
	out, err := reasoner.Chat(ctx, perm, sys, history)
	if err != nil {
		return "", false, err
	}
	out = strings.TrimSpace(out)
	if out == "" {

		return "", false, nil
	}
	return out, true, nil
}

func (h *Handler) authorize(in Incoming, isOwner bool) bool {
	if isOwner {
		return true
	}
	if h.cfg.Access == nil {
		return false
	}
	return h.cfg.Access.Allows(access.Input{
		ChatID:   in.ChatID,
		UserID:   in.UserID,
		ChatType: string(in.ChatType),
		IsGuest:  in.IsGuest,
	}, isOwner, h.cfg.Allowlist)
}

func withIncomingToolDestination(ctx context.Context, in Incoming) context.Context {
	return toolcontext.WithTelegramDestination(ctx, toolcontext.TelegramDestination{
		ChatID:       in.ChatID,
		UserID:       in.UserID,
		GuestQueryID: in.GuestQueryID,
		IsGuest:      in.IsGuest,
		Bound:        true,
	})
}

func shouldRespond(in Incoming) bool {
	switch in.ChatType {
	case ChatTypePrivate:
		return true
	case ChatTypeGroup, ChatTypeSupergroup:
		return in.BotMentioned || in.RepliedToBotMsg
	default:

		return false
	}
}

func sessionKeyFor(in Incoming) string {
	if in.ChatType == ChatTypePrivate {
		return fmt.Sprintf("dm:%d", in.UserID)
	}
	return fmt.Sprintf("group:%d", in.ChatID)
}

func (h *Handler) systemPromptFor(ctx context.Context, in Incoming) string {
	sys := h.cfg.SystemPrompt
	on, err := h.cfg.Store.GetThinking(ctx, in.UserID)
	if err != nil {
		h.cfg.Logger.Warn("bot: GetThinking failed, defaulting to ON", "user", in.UserID, "err", err)
		on = true
	}
	if !on {
		sys = strings.TrimRight(sys, " \n") + "\n\n/no_think"
	}
	sys = strings.TrimRight(sys, " \n") + groundingAddendum
	if in.MediaFileID != "" {
		sys += "\n\n## Attached image\n" +
			"The user attached an image (file_id: " + in.MediaFileID + "). " +
			"If the user asks to edit, transform, restyle, or color this image, call an enabled generate_image tool directly with this file_id as from_image; do not ask them to resend it or provide its file_id. " +
			"To keep it for later, call save_media with this file_id and a short filename; it is stored in your workspace under media/."
	}
	if in.IsGuest {
		sys += fmt.Sprintf("\n\n## Current conversation\n"+
			"- chat_id: %d (guest chat where the bot is not a member; do not use this with sendMessage)\n"+
			"- user_id: %d (the caller you are talking to)\n"+
			"- chat_type: %s\n"+
			"- guest_query_id: %s\n"+
			"- mode: guest (reply by final text normally; pass guest_query_id instead of chat_id to generate_image tools; only call telegram_send_message with guest_query_id when you need inline buttons)"+
			replyContractAddendum,
			in.ChatID, in.UserID, in.ChatType, in.GuestQueryID)
		return sys
	}
	sys += fmt.Sprintf("\n\n## Current conversation\n"+
		"- chat_id: %d (use this when calling telegram_send_message to reply here)\n"+
		"- user_id: %d (the caller you are talking to)\n"+
		"- chat_type: %s"+
		replyContractAddendum,
		in.ChatID, in.UserID, in.ChatType)
	if in.ChatType == ChatTypeGroup || in.ChatType == ChatTypeSupergroup {
		sys += groupSilenceAddendum
	}
	return sys
}

const groupSilenceAddendum = "\n\n## Group etiquette\n" +
	"- You are in a group with multiple people. Staying silent is a valid and often preferred response. Reply only when you genuinely add value or were clearly addressed. If you have nothing useful to say, end the turn with empty content."

const groundingAddendum = "\n\n## Grounding\n" +
	"Your training data may be stale. Do not fabricate current or dated facts, and never invent or " +
	"guess a source URL. If you are not certain or lack a reliable basis, say so plainly instead of guessing."

const replyContractAddendum = "\n\n## Reply contract\n" +
	"- If you call telegram_send_message targeting the chat_id (or guest_query_id) above, that IS your reply for this turn. End the turn with empty content — do NOT add a final assistant text confirming you sent the message. The user already sees what was posted; a second message just repeats the same information.\n" +
	"- If a generate_image tool returns `reply_complete: true`, the guest image (or its error) is already visible. End the turn with empty content because the guest query cannot be answered twice.\n" +
	"- Clicks on buttons that have no `action` re-enter this loop as a fresh user turn marked `[clicked: <data>]`. Use actionless buttons only when you actually want to react to which option was chosen. If the user is just probing the UI, keep the next reply to one short line, or end with empty content if the in-place edit already conveys the answer."

func (h *Handler) keepTyping(parent context.Context, chatID int64) context.CancelFunc {
	ctx, cancel := context.WithCancel(parent)
	go func() {
		t := time.NewTicker(4 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				_ = h.cfg.Sender.Typing(ctx, chatID)
			}
		}
	}()
	return cancel
}
