package bot

import (
	"context"
	"fmt"
	"strings"
)

func (h *Handler) handleCommand(ctx context.Context, in Incoming) error {
	parts := strings.Fields(in.Text)
	cmd := strings.ToLower(strings.TrimPrefix(parts[0], "/"))
	args := parts[1:]
	switch cmd {
	case "think":
		return h.handleThinkCmd(ctx, in, args)
	case "tools":
		return h.handleToolsCmd(ctx, in)
	case "wallet":
		return h.handleWalletCmd(ctx, in)
	case "reset":
		return h.handleResetCmd(ctx, in)
	default:
		return h.reply(ctx, in,
			"unknown command. available: /think <yes|no>, /tools, /wallet, /reset")
	}
}

func (h *Handler) handleResetCmd(ctx context.Context, in Incoming) error {
	sessionKey := sessionKeyFor(in)
	n, err := h.cfg.Store.Clear(ctx, sessionKey)
	if err != nil {
		h.cfg.Logger.Warn("bot: /reset failed", "err", err)
		return h.reply(ctx, in, "reset failed")
	}
	return h.reply(ctx, in,
		fmt.Sprintf("conversation cleared (%d messages forgotten)", n))
}

func (h *Handler) handleWalletCmd(ctx context.Context, in Incoming) error {
	if h.cfg.WalletViewer == nil {
		return h.reply(ctx, in, "no agent wallet configured")
	}
	info, err := h.cfg.WalletViewer.View(ctx)
	if err != nil {
		h.cfg.Logger.Warn("bot: /wallet view failed", "err", err)
		return h.reply(ctx, in,
			"sorry, can't reach the TON network right now, try again")
	}

	recv := info.ReceiveAddress
	if recv == "" {
		recv = info.Address
	}
	body := fmt.Sprintf(
		"**My TON wallet**\n\n"+
			"**To receive funds (UQ):**\n`%s`\n\n"+
			"**Bounceable (EQ):**\n`%s`\n\n"+
			"**Balance:** %s GRAM",
		recv, info.Address, info.BalanceTON)
	return h.reply(ctx, in, body)
}

func (h *Handler) handleToolsCmd(ctx context.Context, in Incoming) error {
	if h.cfg.ToolLister == nil {
		return h.reply(ctx, in, "tools are disabled")
	}
	infos := h.cfg.ToolLister.ListTools()
	if len(infos) == 0 {
		return h.reply(ctx, in, "no tools registered")
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%d tool(s) available:\n\n", len(infos))
	for _, info := range infos {
		fmt.Fprintf(&b, "• **%s** — %s\n", info.Name, info.Description)
	}
	return h.reply(ctx, in, b.String())
}

func (h *Handler) handleThinkCmd(ctx context.Context, in Incoming, args []string) error {

	if len(args) == 0 {
		on, err := h.cfg.Store.GetThinking(ctx, in.UserID)
		if err != nil {
			return fmt.Errorf("bot: read thinking pref: %w", err)
		}
		state := "OFF"
		if on {
			state = "ON"
		}
		return h.reply(ctx, in,
			fmt.Sprintf("thinking is %s. usage: /think yes|no", state))
	}
	var on bool
	switch strings.ToLower(args[0]) {
	case "yes", "on", "true", "1":
		on = true
	case "no", "off", "false", "0":
		on = false
	default:
		return h.reply(ctx, in, "usage: /think yes|no")
	}
	if err := h.cfg.Store.SetThinking(ctx, in.UserID, on); err != nil {
		return fmt.Errorf("bot: set thinking pref: %w", err)
	}
	state := "OFF"
	if on {
		state = "ON"
	}
	return h.reply(ctx, in, "thinking "+state)
}
