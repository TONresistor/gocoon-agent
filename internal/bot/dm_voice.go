package bot

import (
	"context"
	"strings"
)

const (
	voiceReplyOff    = "off"
	voiceReplyMirror = "mirror"
	voiceReplyAlways = "always"
)

const maxVoiceInputSeconds = 60

func (h *Handler) voiceSettings() VoiceSettings {
	if h.cfg.VoiceSettings == nil {
		return VoiceSettings{}
	}
	return h.cfg.VoiceSettings()
}

func (h *Handler) voiceTranscribeEnabled() bool {
	return h.cfg.Transcriber != nil && h.voiceSettings().TranscribeIncoming
}

func (h *Handler) transcribeVoice(ctx context.Context, in Incoming) (string, bool) {
	if in.VoiceDurationSec > maxVoiceInputSeconds {
		_ = h.reply(ctx, in, "That voice message is a bit long for me — keep it under a minute and I'll listen.")
		return "", false
	}
	text, err := h.cfg.Transcriber.Transcribe(ctx, in.VoiceFileID)
	if err != nil {
		h.cfg.Logger.Warn("bot: transcription failed", "chat", in.ChatID, "err", err)
		_ = h.reply(ctx, in, "Sorry, I couldn't make out that voice message.")
		return "", false
	}
	if text = strings.TrimSpace(text); text == "" {
		_ = h.reply(ctx, in, "Sorry, I couldn't make out that voice message.")
		return "", false
	}
	return text, true
}

func (h *Handler) deliverReply(ctx context.Context, in Incoming, reply string) error {
	if h.wantVoiceReply(in, reply) {
		vs := h.voiceSettings()
		if err := h.cfg.VoiceReplier.SendVoiceReply(ctx, in.ChatID, reply, vs.Voice, in.MessageID); err == nil {
			return nil
		} else {
			h.cfg.Logger.Warn("bot: voice reply failed, falling back to text", "chat", in.ChatID, "err", err)
		}
	}
	return h.reply(ctx, in, reply)
}

func (h *Handler) wantVoiceReply(in Incoming, reply string) bool {
	if h.cfg.VoiceReplier == nil || in.IsGuest {
		return false
	}
	vs := h.voiceSettings()
	switch vs.ReplyMode {
	case voiceReplyAlways:

	case voiceReplyMirror:
		if in.VoiceFileID == "" {
			return false
		}
	default:
		return false
	}
	max := vs.MaxReplyChars
	if max <= 0 {
		max = 600
	}
	return len([]rune(reply)) <= max
}
