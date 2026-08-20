package telegram

import (
	"encoding/json"
	"testing"

	"github.com/go-telegram/bot/models"

	"github.com/TONresistor/gocoon-agent/internal/bot"
)

func mediaMsg(t *testing.T, field string) *models.Message {
	t.Helper()
	v := map[string]any{
		"chat":       map[string]any{"id": -1, "type": "supergroup"},
		"message_id": 1,
		"from":       map[string]any{"id": 9},
	}
	if field == "photo" {
		v["photo"] = []any{map[string]any{}}
	} else {
		v[field] = map[string]any{}
	}
	b, _ := json.Marshal(v)
	var m models.Message
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	return &m
}

func TestFillModerationSignals_MediaTypes(t *testing.T) {
	cases := []struct{ field, want string }{
		{"photo", "photo"},
		{"video", "video"},
		{"video_note", "video_note"},
		{"animation", "gif"},
		{"sticker", "sticker"},
		{"document", "document"},
		{"voice", "voice"},
		{"audio", "audio"},
	}
	for _, c := range cases {
		t.Run(c.field, func(t *testing.T) {
			in := bot.Incoming{ChatType: bot.ChatTypeSupergroup}
			fillModerationSignals(&in, mediaMsg(t, c.field))
			if in.Media != c.want {
				t.Errorf("field %s: want Media=%q, got %q", c.field, c.want, in.Media)
			}
		})
	}
}
