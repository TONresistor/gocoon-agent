package cli

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/TONresistor/gocoon-agent/internal/config"
)

type fakeVoiceUploader struct {
	sent []byte
}

func (*fakeVoiceUploader) DownloadFile(context.Context, string) ([]byte, error) {
	return []byte("ogg-data"), nil
}
func (f *fakeVoiceUploader) SendVoiceBytes(_ context.Context, _ int64, data []byte, _ string, _ int) error {
	f.sent = append([]byte(nil), data...)
	return nil
}

func TestVoiceBridgeUsesDirectOpenRouterEndpoints(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer local-key" {
			t.Fatalf("auth=%q", r.Header.Get("Authorization"))
		}
		switch r.URL.Path {
		case "/audio/transcriptions":
			var body map[string]any
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Fatal(err)
			}
			if body["model"] != "stt-model" {
				t.Fatalf("body=%v", body)
			}
			_ = json.NewEncoder(w).Encode(map[string]string{"text": "hello"})
		case "/audio/speech":
			_, _ = w.Write([]byte("mp3-data"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	uploader := &fakeVoiceUploader{}
	bridge := newVoiceBridge(config.OpenRouterConfig{BaseURL: server.URL, APIKey: "local-key", STTModel: "stt-model", TTSModel: "tts-model", DefaultVoice: "voice"}, uploader)
	text, err := bridge.Transcribe(context.Background(), "telegram-file")
	if err != nil || text != "hello" {
		t.Fatalf("text=%q err=%v", text, err)
	}
	if err := bridge.SendVoiceReply(context.Background(), 42, "reply", "", 7); err != nil {
		t.Fatal(err)
	}
	if string(uploader.sent) != "mp3-data" {
		t.Fatalf("sent=%q", uploader.sent)
	}
}
