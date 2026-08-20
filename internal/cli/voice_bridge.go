package cli

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/TONresistor/gocoon-agent/internal/bot"
	"github.com/TONresistor/gocoon-agent/internal/config"
)

type voiceUploader interface {
	DownloadFile(context.Context, string) ([]byte, error)
	SendVoiceBytes(context.Context, int64, []byte, string, int) error
}

type voiceBridge struct {
	cfg      config.OpenRouterConfig
	uploader voiceUploader
	hc       *http.Client
}

func newVoiceBridge(cfg config.OpenRouterConfig, uploader voiceUploader) *voiceBridge {
	return &voiceBridge{
		cfg: cfg, uploader: uploader,
		hc: &http.Client{Timeout: 110 * time.Second},
	}
}

func (b *voiceBridge) Transcribe(ctx context.Context, fileID string) (string, error) {
	audio, err := b.uploader.DownloadFile(ctx, fileID)
	if err != nil {
		return "", fmt.Errorf("download Telegram voice: %w", err)
	}
	body, _ := json.Marshal(map[string]any{
		"model": b.cfg.STTModel,
		"input_audio": map[string]string{
			"data":   base64.StdEncoding.EncodeToString(audio),
			"format": "ogg",
		},
	})
	raw, err := b.postJSON(ctx, "/audio/transcriptions", body)
	if err != nil {
		return "", err
	}
	var out struct {
		Text string `json:"text"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return "", fmt.Errorf("transcribe: decode response: %w", err)
	}
	return out.Text, nil
}

func (b *voiceBridge) SendVoiceReply(ctx context.Context, chatID int64, text, voice string, replyTo int) error {
	if strings.TrimSpace(voice) == "" {
		voice = b.cfg.DefaultVoice
	}
	body, _ := json.Marshal(map[string]any{
		"model": b.cfg.TTSModel, "input": text, "voice": voice,
		"response_format": "mp3",
	})
	audio, err := b.postJSON(ctx, "/audio/speech", body)
	if err != nil {
		return err
	}
	return b.uploader.SendVoiceBytes(ctx, chatID, audio, "reply.mp3", replyTo)
}

func (b *voiceBridge) postJSON(ctx context.Context, path string, body []byte) ([]byte, error) {
	url := strings.TrimRight(b.cfg.BaseURL, "/") + path
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+b.cfg.APIKey)
	resp, err := b.hc.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode/100 != 2 {
		return nil, fmt.Errorf("OpenRouter voice: %s", voiceBridgeErr(raw))
	}
	return raw, nil
}

func voiceBridgeErr(body []byte) string {
	var e struct {
		Error struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if json.Unmarshal(body, &e) == nil && e.Error.Message != "" {
		return e.Error.Message
	}
	if s := strings.TrimSpace(string(body)); s != "" {
		return s
	}
	return "voice request failed"
}

func voiceSettings(path string) bot.VoiceSettings {
	b, err := os.ReadFile(path)
	if err != nil {
		return bot.VoiceSettings{}
	}
	var s struct {
		TranscribeIncoming bool   `json:"transcribe_incoming"`
		ReplyMode          string `json:"reply_mode"`
		Voice              string `json:"voice"`
		MaxReplyChars      int    `json:"max_reply_chars"`
	}
	if json.Unmarshal(b, &s) != nil {
		return bot.VoiceSettings{}
	}
	return bot.VoiceSettings{
		TranscribeIncoming: s.TranscribeIncoming,
		ReplyMode:          s.ReplyMode,
		Voice:              s.Voice,
		MaxReplyChars:      s.MaxReplyChars,
	}
}
