package telegram

import (
	"context"
	"encoding/json"
	"unicode/utf16"

	"github.com/go-telegram/bot/models"

	"github.com/TONresistor/gocoon-agent/internal/bot"
)

func (p *Poller) dispatchMessage(ctx context.Context, raw json.RawMessage) {
	p.logger.Debug("poller: message raw", "json", string(raw))

	var m models.Message
	if err := json.Unmarshal(raw, &m); err != nil {
		p.logger.Warn("poller: parse message failed", "err", err)
		return
	}
	if m.From == nil {

		if in, ok := senderChatIncoming(&m); ok {
			p.handler.OnSenderChatMessage(ctx, in)
		}
		return
	}
	tr := extractTrigger(&m, p.botID, p.botUsername)
	in := bot.Incoming{
		ChatID:          m.Chat.ID,
		UserID:          m.From.ID,
		ChatType:        bot.ChatType(string(m.Chat.Type)),
		MessageID:       m.ID,
		Text:            tr.cleanedText,
		BotMentioned:    tr.mentioned,
		RepliedToBotMsg: tr.repliedToBotMsg,
	}

	if in.Text == "" && m.Caption != "" {
		in.Text = m.Caption
	}

	in.MediaFileID = largestPhotoFileID(&m)

	switch {
	case m.Voice != nil:
		in.VoiceFileID = m.Voice.FileID
		in.VoiceDurationSec = m.Voice.Duration
	case m.Audio != nil:
		in.VoiceFileID = m.Audio.FileID
		in.VoiceDurationSec = m.Audio.Duration
	}
	fillModerationSignals(&in, &m)
	if err := p.handler.OnMessage(ctx, in); err != nil {
		p.logger.Error("poller: handler error",
			"err", err, "chat", m.Chat.ID, "user", m.From.ID)
	}
}

func (p *Poller) dispatchEditedMessage(ctx context.Context, raw json.RawMessage) {
	var m models.Message
	if err := json.Unmarshal(raw, &m); err != nil {
		p.logger.Warn("poller: parse edited message failed", "err", err)
		return
	}
	if m.From == nil {

		if in, ok := senderChatIncoming(&m); ok {
			p.handler.OnEditedMessage(ctx, in)
		}
		return
	}
	ct := bot.ChatType(string(m.Chat.Type))
	if ct != bot.ChatTypeGroup && ct != bot.ChatTypeSupergroup {
		return
	}
	in := bot.Incoming{
		ChatID:    m.Chat.ID,
		UserID:    m.From.ID,
		ChatType:  ct,
		MessageID: m.ID,
	}
	fillModerationSignals(&in, &m)
	p.handler.OnEditedMessage(ctx, in)
}

func senderChatIncoming(m *models.Message) (bot.Incoming, bool) {
	ct := bot.ChatType(string(m.Chat.Type))
	if ct != bot.ChatTypeGroup && ct != bot.ChatTypeSupergroup {
		return bot.Incoming{}, false
	}
	if m.SenderChat == nil || m.IsAutomaticForward {
		return bot.Incoming{}, false
	}
	in := bot.Incoming{
		ChatID:       m.Chat.ID,
		UserID:       m.SenderChat.ID,
		ChatType:     ct,
		MessageID:    m.ID,
		SenderChatID: m.SenderChat.ID,
	}
	fillModerationSignals(&in, m)
	return in, true
}

func largestPhotoFileID(m *models.Message) string {
	if len(m.Photo) == 0 {
		return ""
	}
	return m.Photo[len(m.Photo)-1].FileID
}

func fillModerationSignals(in *bot.Incoming, m *models.Message) {
	if in.ChatType != bot.ChatTypeGroup && in.ChatType != bot.ChatTypeSupergroup {
		return
	}
	raw := m.Text
	if raw == "" {
		raw = m.Caption
	}
	in.RawText = raw
	in.IsForward = m.ForwardOrigin != nil

	switch {
	case len(m.Photo) > 0:
		in.Media = "photo"
	case m.Video != nil:
		in.Media = "video"
	case m.VideoNote != nil:
		in.Media = "video_note"
	case m.Animation != nil:
		in.Media = "gif"
	case m.Sticker != nil:
		in.Media = "sticker"
	case m.Document != nil:
		in.Media = "document"
	case m.Voice != nil:
		in.Media = "voice"
	case m.Audio != nil:
		in.Media = "audio"
	}

	ents := m.Entities
	if len(ents) == 0 {
		ents = m.CaptionEntities
	}
	for _, e := range ents {
		switch e.Type {
		case models.MessageEntityTypeMention, models.MessageEntityTypeTextMention:
			in.MentionCount++
		case models.MessageEntityTypeURL:
			if u := entitySlice(raw, e); u != "" {
				in.URLs = append(in.URLs, u)
			}
		case models.MessageEntityTypeTextLink:
			if e.URL != "" {
				in.URLs = append(in.URLs, e.URL)
			}
		}
	}
}

func entitySlice(text string, e models.MessageEntity) string {
	u16 := utf16.Encode([]rune(text))
	if e.Offset < 0 || e.Offset+e.Length > len(u16) {
		return ""
	}
	return string(utf16.Decode(u16[e.Offset : e.Offset+e.Length]))
}
