package telegram

import (
	"encoding/json"
	"testing"
	"time"
)

type noopLogger struct{}

func (noopLogger) Info(string, ...any)  {}
func (noopLogger) Warn(string, ...any)  {}
func (noopLogger) Debug(string, ...any) {}
func (noopLogger) Error(string, ...any) {}

func newTestPoller() *Poller {
	return NewPoller("t", nil, 1, "bot", nil, noopLogger{})
}

func msgJSON(chatID int64, messageID int, userID int64, text string) json.RawMessage {
	v := map[string]any{
		"message_id": messageID,
		"chat":       map[string]any{"id": chatID},
		"from":       map[string]any{"id": userID},
		"text":       text,
	}
	b, _ := json.Marshal(v)
	return b
}

func TestPoller_ClaimMessage_FirstClaimAccepts(t *testing.T) {
	p := newTestPoller()
	raw := msgJSON(42, 10, 7, "hello")
	if !p.claimMessage(raw, "message") {
		t.Fatal("first claim should be accepted")
	}
}

func TestPoller_ClaimMessage_DuplicateRejected(t *testing.T) {
	p := newTestPoller()
	raw := msgJSON(42, 10, 7, "hello")
	if !p.claimMessage(raw, "message") {
		t.Fatal("first claim should succeed")
	}
	if p.claimMessage(raw, "guest_message") {
		t.Fatal("same (chat_id, message_id) replayed under another update_type must be rejected")
	}
}

func TestPoller_ClaimMessage_SameContentCrossType_Rejected(t *testing.T) {
	p := newTestPoller()

	if !p.claimMessage(msgJSON(42, 10, 7, "hello"), "message") {
		t.Fatal("first claim should succeed")
	}

	if p.claimMessage(msgJSON(42, 11, 7, "hello"), "guest_message") {
		t.Fatal("same content from same user under a different update_type must be rejected")
	}
}

func TestPoller_ClaimMessage_SameContentSameType_Allowed(t *testing.T) {
	p := newTestPoller()

	if !p.claimMessage(msgJSON(42, 10, 7, "hello"), "message") {
		t.Fatal("first claim should succeed")
	}
	if !p.claimMessage(msgJSON(42, 11, 7, "hello"), "message") {
		t.Fatal("same content under same update_type must be allowed (legitimate duplicate)")
	}
}

func TestPoller_ClaimMessage_DifferentMessages_BothAccepted(t *testing.T) {
	p := newTestPoller()
	if !p.claimMessage(msgJSON(42, 10, 7, "hello"), "message") {
		t.Fatal("first claim should succeed")
	}
	if !p.claimMessage(msgJSON(42, 11, 7, "world"), "message") {
		t.Fatal("distinct (message_id, text) must be accepted")
	}
}

func TestPoller_ClaimMessage_EmptyTextDoesNotPoisonContentDedup(t *testing.T) {
	p := newTestPoller()

	if !p.claimMessage(msgJSON(42, 10, 7, ""), "message") {
		t.Fatal("empty-text first claim should succeed")
	}
	if !p.claimMessage(msgJSON(42, 11, 7, ""), "guest_message") {
		t.Fatal("distinct message_id with empty text must NOT be rejected by content dedup")
	}
}

func TestPoller_ClaimMessage_GarbageInputAccepted(t *testing.T) {

	p := newTestPoller()
	if !p.claimMessage(json.RawMessage(`not-json`), "message") {
		t.Fatal("unparseable payload should pass through (better than silent drop)")
	}
}

func TestPoller_ClaimMessage_TTLEviction(t *testing.T) {
	p := newTestPoller()

	p.seenMessages[messageDedupKey{ChatID: 42, MessageID: 10}] = messageSeen{
		At:         time.Now().Add(-messageDedupeTTL - time.Second),
		UpdateType: "message",
	}

	if !p.claimMessage(msgJSON(42, 10, 7, "later"), "message") {
		t.Fatal("stale dedupe row past TTL should be evicted, allowing re-claim")
	}
}

func TestParseMessageDedupInfo_HappyPath(t *testing.T) {
	got, ok := parseMessageDedupInfo(msgJSON(42, 10, 7, "hello"))
	if !ok {
		t.Fatal("happy path should parse")
	}
	if got.ChatID != 42 || got.MessageID != 10 || got.UserID != 7 || got.Text != "hello" {
		t.Errorf("parsed wrong values: %+v", got)
	}
}

func TestParseMessageDedupInfo_MissingFields_Rejected(t *testing.T) {
	cases := []struct {
		name string
		raw  json.RawMessage
	}{
		{"no chat", json.RawMessage(`{"message_id": 10, "text": "hi"}`)},
		{"no message_id", json.RawMessage(`{"chat":{"id":42}, "text":"hi"}`)},
		{"bad json", json.RawMessage(`{`)},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if _, ok := parseMessageDedupInfo(c.raw); ok {
				t.Fatal("expected reject")
			}
		})
	}
}

func TestParseMessageDedupInfo_NoFromIsZeroUser(t *testing.T) {

	raw := json.RawMessage(`{"message_id":10,"chat":{"id":42},"text":"hi"}`)
	got, ok := parseMessageDedupInfo(raw)
	if !ok {
		t.Fatal("should parse despite missing from")
	}
	if got.UserID != 0 {
		t.Errorf("UserID should be 0 when from is missing, got %d", got.UserID)
	}
}
