package bot

import (
	"context"
	"sync"
	"testing"
)

func TestToolStatusLabel(t *testing.T) {
	cases := map[string]string{
		"web_search":            "Searching the web…",
		"web_fetch":             "Reading the page…",
		"generate_image_flux":   "Painting…",
		"generate_image_nano":   "Painting…",
		"uranus_deploy":         "Launching the coin…",
		"uranus_buy":            "Aping in…",
		"uranus_sell":           "Selling…",
		"uranus_claim_fees":     "Claiming fees…",
		"uranus_info":           "Checking the coin…",
		"ton_swap":              "Swapping…",
		"ton_swap_quote":        "Getting a quote…",
		"ton_token_search":      "Getting a quote…",
		"ton_send":              "Signing the transaction…",
		"jetton_send":           "Signing the transaction…",
		"nft_send":              "Signing the transaction…",
		"twitter_post":          "Posting to X…",
		"telegram_admin":        "Moderating…",
		"telegram_send_message": "Sending…",
		"save_media":            "Saving the file…",
		"nft_info":              "Checking the NFT…",
		"ton_price":             "Checking the chain…",
		"jetton_balance":        "Checking the chain…",
		"dex_pools":             "Checking the chain…",
		"workspace_read":        "Working on a file…",
		"some_unknown_tool":     "Working…",
	}
	for name, want := range cases {
		if got := toolStatusLabel(name); got != want {
			t.Errorf("toolStatusLabel(%q) = %q, want %q", name, got, want)
		}
	}
}

type fakeLiveSender struct {
	mu        sync.Mutex
	drafts    []string
	lastDraft int
	final     string
}

func (f *fakeLiveSender) SendRichThinkingDraft(_ context.Context, _ int64, draftID int, statusText string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.drafts = append(f.drafts, statusText)
	f.lastDraft = draftID
	return nil
}

func (f *fakeLiveSender) SendRichMessage(_ context.Context, _ int64, text string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.final = text
	return nil
}

func TestStatusManagerLifecycle(t *testing.T) {
	f := &fakeLiveSender{}
	mgr := newStatusManager(context.Background(), f, 100, 5)
	if mgr == nil {
		t.Fatal("newStatusManager returned nil")
	}
	f.mu.Lock()
	first, draftID := f.drafts[0], f.lastDraft
	f.mu.Unlock()
	if first != thinkingWords[0] {
		t.Errorf("initial draft = %q, want %q", first, thinkingWords[0])
	}
	if draftID != 5 {
		t.Errorf("draftID = %d, want 5", draftID)
	}

	mgr.note([]string{"uranus_deploy"})
	mgr.mu.Lock()
	sticky := mgr.sticky
	mgr.mu.Unlock()
	if sticky != "Launching the coin…" {
		t.Errorf("sticky = %q, want %q", sticky, "Launching the coin…")
	}

	mgr.stop()

	if err := f.SendRichMessage(context.Background(), 100, "here is the answer"); err != nil {
		t.Fatalf("SendRichMessage: %v", err)
	}
	f.mu.Lock()
	final := f.final
	f.mu.Unlock()
	if final != "here is the answer" {
		t.Errorf("final = %q, want the answer", final)
	}
}

func TestStatusManagerZeroDraftID(t *testing.T) {
	if mgr := newStatusManager(context.Background(), &fakeLiveSender{}, 100, 0); mgr != nil {
		t.Error("expected nil manager for draftID 0")
	}
}

func TestStatusManagerNilSafe(t *testing.T) {
	var mgr *statusManager
	mgr.stop()
	mgr.note([]string{"web_search"})
}
