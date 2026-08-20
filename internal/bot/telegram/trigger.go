package telegram

import (
	"sort"
	"strings"
	"unicode/utf16"

	"github.com/go-telegram/bot/models"
)

type triggerInfo struct {
	mentioned       bool
	repliedToBotMsg bool
	cleanedText     string
}

func extractTrigger(msg *models.Message, botID int64, botUsername string) triggerInfo {
	text := msg.Text
	entities := msg.Entities
	if text == "" && msg.Caption != "" {
		text = msg.Caption
		entities = msg.CaptionEntities
	}
	out := triggerInfo{cleanedText: text}

	if msg.ReplyToMessage != nil && msg.ReplyToMessage.From != nil &&
		msg.ReplyToMessage.From.ID == botID {
		out.repliedToBotMsg = true
	}

	if botUsername == "" {
		return out
	}
	botTag := "@" + botUsername

	text16 := utf16.Encode([]rune(text))
	var strips []stripRange

	for _, e := range entities {
		if e.Offset < 0 || e.Length <= 0 || e.Offset+e.Length > len(text16) {
			continue
		}
		mid := string(utf16.Decode(text16[e.Offset : e.Offset+e.Length]))
		switch e.Type {
		case models.MessageEntityTypeMention:
			if strings.EqualFold(mid, botTag) {
				out.mentioned = true
				strips = append(strips, stripRange{Offset: e.Offset, Length: e.Length})
			}
		case models.MessageEntityTypeBotCommand:

			if i := strings.LastIndex(mid, "@"); i >= 0 && strings.EqualFold(mid[i:], botTag) {
				out.mentioned = true

				suffixLen := len(mid) - i
				strips = append(strips, stripRange{
					Offset: e.Offset + e.Length - suffixLen,
					Length: suffixLen,
				})
			}
		}
	}

	if len(strips) == 0 {
		return out
	}

	sort.Slice(strips, func(i, j int) bool { return strips[i].Offset < strips[j].Offset })

	var result []uint16
	cursor := 0
	for _, s := range strips {
		if s.Offset > cursor {
			result = append(result, text16[cursor:s.Offset]...)
		}
		cursor = s.Offset + s.Length
	}
	if cursor < len(text16) {
		result = append(result, text16[cursor:]...)
	}

	cleaned := string(utf16.Decode(result))

	cleaned = strings.Join(strings.Fields(cleaned), " ")
	out.cleanedText = cleaned
	return out
}

type stripRange struct {
	Offset int
	Length int
}
