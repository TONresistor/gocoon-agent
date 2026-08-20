package telegram

import (
	"encoding/json"
	"testing"

	"github.com/go-telegram/bot/models"
)

func senderChatMsg(t *testing.T, chatType string, chatID, senderChatID int64, autoForward bool, text string) *models.Message {
	t.Helper()
	v := map[string]any{
		"message_id": 5,
		"chat":       map[string]any{"id": chatID, "type": chatType},
		"text":       text,
	}
	if senderChatID != 0 {
		v["sender_chat"] = map[string]any{"id": senderChatID, "type": "channel"}
	}
	if autoForward {
		v["is_automatic_forward"] = true
	}
	b, _ := json.Marshal(v)
	var m models.Message
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	return &m
}

func TestSenderChatIncoming(t *testing.T) {

	in, ok := senderChatIncoming(senderChatMsg(t, "supergroup", -100, -200, false, "spam t.me/x"))
	if !ok {
		t.Fatal("channel-as-sender must be moderated")
	}
	if in.ChatID != -100 || in.SenderChatID != -200 || in.UserID != -200 {
		t.Errorf("channel sender: want ChatID=-100 SenderChatID/UserID=-200, got %d %d/%d",
			in.ChatID, in.SenderChatID, in.UserID)
	}
	if in.RawText != "spam t.me/x" {
		t.Errorf("moderation signals not filled: RawText=%q", in.RawText)
	}

	in, ok = senderChatIncoming(senderChatMsg(t, "supergroup", -100, -100, false, "hi"))
	if !ok {
		t.Fatal("anonymous admin message should still reach moderation")
	}
	if in.SenderChatID != in.ChatID {
		t.Errorf("anonymous admin: SenderChatID (%d) must equal ChatID (%d)", in.SenderChatID, in.ChatID)
	}

	if _, ok := senderChatIncoming(senderChatMsg(t, "supergroup", -100, -200, true, "channel post")); ok {
		t.Fatal("linked-channel auto-forward must be skipped")
	}

	if _, ok := senderChatIncoming(senderChatMsg(t, "supergroup", -100, 0, false, "")); ok {
		t.Fatal("message without sender_chat must be skipped")
	}

	if _, ok := senderChatIncoming(senderChatMsg(t, "channel", -100, -200, false, "post")); ok {
		t.Fatal("non-group chat must be skipped")
	}
}
