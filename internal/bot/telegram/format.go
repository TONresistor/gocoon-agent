package telegram

import (
	"regexp"
	"strings"

	"github.com/go-telegram/bot/models"
)

var thinkRe = regexp.MustCompile(`(?is)<think>(.*?)</think>\s*`)

func formatReply(raw string) (text string, parseMode models.ParseMode) {
	if raw == "" {
		return "", ""
	}

	var thinking strings.Builder
	body := thinkRe.ReplaceAllStringFunc(raw, func(match string) string {
		m := thinkRe.FindStringSubmatch(match)
		inner := strings.TrimSpace(m[1])
		if inner != "" {
			if thinking.Len() > 0 {
				thinking.WriteString("\n\n")
			}
			thinking.WriteString(inner)
		}
		return ""
	})
	body = strings.TrimSpace(body)
	thinkText := strings.TrimSpace(thinking.String())

	bodyHTML := markdownToTelegramHTML(body)

	if thinkText == "" {
		return bodyHTML, models.ParseModeHTML
	}

	var b strings.Builder
	if bodyHTML != "" {
		b.WriteString(bodyHTML)
		b.WriteString("\n\n")
	}
	b.WriteString("<blockquote expandable>")

	b.WriteString(markdownToTelegramHTML(thinkText))
	b.WriteString("</blockquote>")
	return b.String(), models.ParseModeHTML
}

func escapeHTML(s string) string {
	r := strings.NewReplacer(
		"&", "&amp;",
		"<", "&lt;",
		">", "&gt;",
	)
	return r.Replace(s)
}

func stripMarkup(s string) string {
	s = regexp.MustCompile(`<[^>]+>`).ReplaceAllString(s, "")

	s = strings.NewReplacer(
		"&amp;", "&",
		"&lt;", "<",
		"&gt;", ">",
	).Replace(s)
	return s
}
