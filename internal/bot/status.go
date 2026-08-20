package bot

import (
	"context"
	"strings"
	"sync"
	"time"
)

type liveStatusSender interface {
	SendRichThinkingDraft(ctx context.Context, chatID int64, draftID int, statusText string) error
	SendRichMessage(ctx context.Context, chatID int64, text string) error
}

var thinkingWords = []string{
	"Thinking…",
	"Pondering…",
	"Cooking…",
	"Noodling…",
	"Crunching…",
	"Scheming…",
	"Bambolazing…",
	"Vibing…",
}

func toolStatusLabel(name string) string {
	switch {
	case name == "web_search":
		return "Searching the web…"
	case name == "web_fetch":
		return "Reading the page…"
	case strings.HasPrefix(name, "generate_image"):
		return "Painting…"
	case name == "uranus_deploy":
		return "Launching the coin…"
	case name == "uranus_buy":
		return "Aping in…"
	case name == "uranus_sell":
		return "Selling…"
	case name == "uranus_claim_fees":
		return "Claiming fees…"
	case name == "ton_swap":
		return "Swapping…"
	case name == "ton_swap_quote", name == "ton_token_search":
		return "Getting a quote…"
	case strings.HasSuffix(name, "_send"):
		return "Signing the transaction…"
	case strings.HasPrefix(name, "twitter_"):
		return "Posting to X…"
	case strings.HasPrefix(name, "telegram_admin"), name == "telegram_chat_automation":
		return "Moderating…"
	case name == "telegram_send_message":
		return "Sending…"
	case name == "save_media":
		return "Saving the file…"
	case strings.HasPrefix(name, "uranus_"):
		return "Checking the coin…"
	case strings.HasPrefix(name, "nft_"):
		return "Checking the NFT…"
	case strings.HasPrefix(name, "ton_"), strings.HasPrefix(name, "jetton_"), strings.HasPrefix(name, "dex_"):
		return "Checking the chain…"
	case strings.HasPrefix(name, "workspace"):
		return "Working on a file…"
	default:
		return "Working…"
	}
}

type statusManager struct {
	sender  liveStatusSender
	chatID  int64
	draftID int

	mu       sync.Mutex
	sticky   string
	stickyAt time.Time
	rotIdx   int

	kick   chan struct{}
	cancel context.CancelFunc
	done   chan struct{}
}

const statusTick = 3 * time.Second

const stickyWindow = 10 * time.Second

func newStatusManager(parent context.Context, sender liveStatusSender, chatID int64, draftID int) *statusManager {
	if sender == nil || draftID == 0 {
		return nil
	}
	if err := sender.SendRichThinkingDraft(parent, chatID, draftID, thinkingWords[0]); err != nil {
		return nil
	}
	ctx, cancel := context.WithCancel(parent)
	m := &statusManager{
		sender:  sender,
		chatID:  chatID,
		draftID: draftID,
		rotIdx:  1,
		kick:    make(chan struct{}, 1),
		cancel:  cancel,
		done:    make(chan struct{}),
	}
	go m.loop(ctx)
	return m
}

func (m *statusManager) note(toolNames []string) {
	if m == nil || len(toolNames) == 0 {
		return
	}
	label := toolStatusLabel(toolNames[0])
	m.mu.Lock()
	m.sticky = label
	m.stickyAt = time.Now()
	m.mu.Unlock()
	select {
	case m.kick <- struct{}{}:
	default:
	}
}

func (m *statusManager) loop(ctx context.Context) {
	defer close(m.done)
	t := time.NewTicker(statusTick)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-m.kick:
			m.refresh(ctx)
		case <-t.C:
			m.refresh(ctx)
		}
	}
}

func (m *statusManager) refresh(ctx context.Context) {
	m.mu.Lock()
	var text string
	if m.sticky != "" && time.Since(m.stickyAt) < stickyWindow {
		text = m.sticky
	} else {
		text = thinkingWords[m.rotIdx%len(thinkingWords)]
		m.rotIdx++
	}
	m.mu.Unlock()
	_ = m.sender.SendRichThinkingDraft(ctx, m.chatID, m.draftID, text)
}

func (m *statusManager) stop() {
	if m == nil {
		return
	}
	m.cancel()
	<-m.done
}
