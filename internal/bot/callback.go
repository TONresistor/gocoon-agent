package bot

import (
	"context"
	"fmt"
	"strings"

	"github.com/TONresistor/gocoon-agent/internal/toolcontext"
	"github.com/TONresistor/gocoon-agent/internal/tools/permissions"
)

func (h *Handler) OnCallbackQuery(ctx context.Context, cb CallbackQuery) error {

	adminID, ok, err := h.cfg.Store.GetAdminChatID(ctx)
	if err != nil {
		h.cfg.Logger.Warn("bot: callback admin lookup failed", "err", err)
		return nil
	}
	if !ok {
		h.cfg.Logger.Warn("bot: rejected callback because no admin is configured",
			"user", cb.UserID, "data", cb.Data)
		_ = h.cfg.Sender.AnswerCallbackQuery(ctx, cb.ID, "")
		return nil
	}
	isOwner := cb.UserID == adminID && adminID != 0
	in := Incoming{ChatID: cb.ChatID, UserID: cb.UserID, ChatType: cb.ChatType}
	if cb.InlineMessageID != "" {
		in.ChatType = ChatTypeSupergroup
		in.IsGuest = true
	}
	if !h.authorize(in, isOwner) {
		h.cfg.Logger.Info("bot: rejected callback (access)",
			"user", cb.UserID, "data", cb.Data)
		_ = h.cfg.Sender.AnswerCallbackQuery(ctx, cb.ID, "")
		return nil
	}
	if !isOwner && h.cfg.Access != nil && !h.cfg.Access.AllowReply(cb.ChatID, cb.UserID, false) {
		h.cfg.Logger.Info("bot: callback rate-limited", "user", cb.UserID, "chat", cb.ChatID)
		_ = h.cfg.Sender.AnswerCallbackQuery(ctx, cb.ID, "")
		return nil
	}
	ctx = toolcontext.WithTelegramDestination(ctx, toolcontext.TelegramDestination{
		ChatID: cb.ChatID, IsGuest: cb.InlineMessageID != "", Bound: true,
	})

	var action PendingAction
	var found bool
	if cb.InlineMessageID != "" {
		action, found, err = h.cfg.Store.GetPendingInlineAction(ctx, cb.InlineMessageID, cb.Data)
		if err != nil {
			h.cfg.Logger.Warn("bot: pending inline action lookup failed", "err", err)
		}
	} else {
		action, found, err = h.cfg.Store.GetPendingAction(ctx, cb.ChatID, int64(cb.MessageID), cb.Data)
		if err != nil {
			h.cfg.Logger.Warn("bot: pending action lookup failed", "err", err)
		}
	}

	if found {
		perm := h.permContext(cb.ChatType, cb.UserID, adminID)
		if cb.InlineMessageID != "" {
			perm.Surface = permissions.WhereGroup
		}
		return h.handleDirectAction(ctx, cb, action, perm)
	}
	return h.handleClarifyClick(ctx, cb, adminID)
}

func (h *Handler) handleDirectAction(ctx context.Context, cb CallbackQuery, action PendingAction, perm permissions.Context) error {
	if h.cfg.ToolExecutor == nil {
		h.cfg.Logger.Warn("bot: pending action found but no ToolExecutor configured",
			"tool", action.ToolName)
		_ = h.cfg.Sender.AnswerCallbackQuery(ctx, cb.ID, "Action unavailable")
		return nil
	}

	h.cfg.Logger.Info("bot: callback direct action",
		"user", cb.UserID, "chat", cb.ChatID, "message_id", cb.MessageID,
		"inline_message_id", cb.InlineMessageID, "tool", action.ToolName, "data", cb.Data)

	ctx = toolcontext.WithConfirmedAction(ctx, action.ToolName)
	result, execErr := h.cfg.ToolExecutor.ExecuteAuthorized(ctx, perm, action.ToolName, action.ToolArgs)

	if cb.InlineMessageID != "" {
		if _, err := h.cfg.Store.DeletePendingInlineActions(ctx, cb.InlineMessageID); err != nil {
			h.cfg.Logger.Warn("bot: delete pending inline actions failed", "err", err)
		}
	} else if _, err := h.cfg.Store.DeletePendingActionsByMessage(ctx, cb.ChatID, int64(cb.MessageID)); err != nil {
		h.cfg.Logger.Warn("bot: delete pending actions failed", "err", err)
	}

	toast := "Done ✓"
	summary := summarizeResult(result)
	editText := cb.Text + "\n\n✓ " + action.ToolName + ": " + summary
	if strings.TrimSpace(cb.Text) == "" {
		editText = "✓ " + action.ToolName + ": " + summary
	}
	if execErr != nil {
		toast = "Failed"
		editText = cb.Text + "\n\n✗ " + action.ToolName + " failed: " + execErr.Error()
		if strings.TrimSpace(cb.Text) == "" {
			editText = "✗ " + action.ToolName + " failed: " + execErr.Error()
		}
	}
	if err := h.cfg.Sender.AnswerCallbackQuery(ctx, cb.ID, toast); err != nil {
		h.cfg.Logger.Warn("bot: answer callback query failed", "err", err)
	}
	if err := h.editCallbackMessage(ctx, cb, editText); err != nil {
		h.cfg.Logger.Warn("bot: edit callback message failed", "err", err)
	}

	sessionKey := sessionKeyForCallback(cb)
	historyEntry := "[Executed " + action.ToolName + " (via button) → " + summary + "]"
	if execErr != nil {
		historyEntry = "[Failed " + action.ToolName + " (via button): " + execErr.Error() + "]"
	}
	if err := h.cfg.Store.Append(ctx, sessionKey, RoleAssistant, historyEntry); err != nil {
		h.cfg.Logger.Warn("bot: store callback result failed", "err", err)
	}
	return nil
}

func (h *Handler) handleClarifyClick(ctx context.Context, cb CallbackQuery, adminID int64) error {
	h.cfg.Logger.Info("bot: callback clarify",
		"user", cb.UserID, "chat", cb.ChatID, "message_id", cb.MessageID,
		"inline_message_id", cb.InlineMessageID, "data", cb.Data)

	if err := h.cfg.Sender.AnswerCallbackQuery(ctx, cb.ID, ""); err != nil {
		h.cfg.Logger.Warn("bot: answer callback query failed", "err", err)
	}

	editedText := cb.Text + "\n\n→ " + cb.Data
	if strings.TrimSpace(cb.Text) == "" {
		editedText = "→ " + cb.Data
	}
	if err := h.editCallbackMessage(ctx, cb, editedText); err != nil {
		h.cfg.Logger.Warn("bot: edit callback message failed", "err", err)
	}

	sessionKey := sessionKeyForCallback(cb)
	clickText := "[clicked: " + cb.Data + "]"
	if err := h.cfg.Store.Append(ctx, sessionKey, RoleUser, clickText); err != nil {
		return fmt.Errorf("bot: store callback as user msg: %w", err)
	}
	history, err := h.cfg.Store.Recent(ctx, sessionKey, h.cfg.HistoryMaxMessages)
	if err != nil {
		return fmt.Errorf("bot: load history: %w", err)
	}
	sys := h.systemPromptFor(ctx, Incoming{
		ChatID:    cb.ChatID,
		UserID:    cb.UserID,
		ChatType:  cb.ChatType,
		MessageID: cb.MessageID,
	})

	reasoner := h.cfg.Reasoner
	if cb.InlineMessageID != "" {
		sys = h.systemPromptFor(ctx, Incoming{
			ChatID:   cb.UserID,
			UserID:   cb.UserID,
			ChatType: ChatTypePrivate,
		}) + "\n\nInline guest callback mode: answer by final text only. The runtime will edit the existing inline guest message; do not call telegram_send_message."
		if h.cfg.GuestReasoner != nil {
			reasoner = h.cfg.GuestReasoner
		}
	}
	perm := h.permContext(cb.ChatType, cb.UserID, adminID)
	if cb.InlineMessageID != "" {

		perm.Surface = permissions.WhereGroup
	}
	reply, err := reasoner.Chat(ctx, perm, sys, history)
	if err != nil {
		h.cfg.Logger.Warn("bot: callback inference failed",
			"user", cb.UserID, "chat", cb.ChatID, "err", err)
		if cb.InlineMessageID != "" {
			return h.cfg.Sender.EditInlineMessageText(ctx, cb.InlineMessageID,
				"sorry, I can't reason right now — try again in a moment")
		}
		return h.cfg.Sender.Send(ctx, cb.ChatID, "sorry, I can't reason right now — try again in a moment", 0)
	}
	reply, send, err := h.finalizeReply(ctx, sessionKey, reply)
	if err != nil {
		return err
	}
	if !send {
		return nil
	}
	if cb.InlineMessageID != "" {
		return h.cfg.Sender.EditInlineMessageText(ctx, cb.InlineMessageID, reply)
	}
	return h.cfg.Sender.Send(ctx, cb.ChatID, reply, 0)
}

func (h *Handler) editCallbackMessage(ctx context.Context, cb CallbackQuery, text string) error {
	if cb.InlineMessageID != "" {
		return h.cfg.Sender.EditInlineMessageText(ctx, cb.InlineMessageID, text)
	}
	return h.cfg.Sender.EditMessageText(ctx, cb.ChatID, cb.MessageID, text)
}

func sessionKeyForCallback(cb CallbackQuery) string {
	if cb.InlineMessageID != "" {
		return fmt.Sprintf("dm:%d", cb.UserID)
	}
	if cb.ChatType == ChatTypePrivate {
		return fmt.Sprintf("dm:%d", cb.UserID)
	}
	return fmt.Sprintf("group:%d", cb.ChatID)
}

func summarizeResult(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return "ok"
	}
	if len(s) <= 200 {
		return s
	}
	return s[:200] + "…"
}
