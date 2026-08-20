package telegram

import (
	"fmt"
	"regexp"
	"strings"
)

func markdownToTelegramHTML(s string) string {
	if s == "" {
		return ""
	}

	type fenced struct{ lang, body string }
	var fences []fenced
	fenceRe := regexp.MustCompile("(?s)```([a-zA-Z0-9_+-]*)\\s*\\n?(.*?)```")
	s = fenceRe.ReplaceAllStringFunc(s, func(m string) string {
		parts := fenceRe.FindStringSubmatch(m)
		fences = append(fences, fenced{lang: parts[1], body: strings.Trim(parts[2], "\n")})
		return fmt.Sprintf("\x00FB%d\x00", len(fences)-1)
	})

	var spans []string
	spanRe := regexp.MustCompile("`([^`\n]+)`")
	s = spanRe.ReplaceAllStringFunc(s, func(m string) string {
		parts := spanRe.FindStringSubmatch(m)
		spans = append(spans, parts[1])
		return fmt.Sprintf("\x00IC%d\x00", len(spans)-1)
	})

	s = escapeHTML(s)

	s = regexp.MustCompile(`(?m)^#{1,6}\s+(.+?)\s*$`).ReplaceAllString(s, "<b>$1</b>")

	s = regexp.MustCompile(`\*\*([^*\n]+?)\*\*`).ReplaceAllString(s, "<b>$1</b>")
	s = regexp.MustCompile(`__([^_\n]+?)__`).ReplaceAllString(s, "<b>$1</b>")

	s = regexp.MustCompile(`(^|[^\*])\*([^*\n]+?)\*([^\*]|$)`).ReplaceAllString(s, "$1<i>$2</i>$3")

	s = regexp.MustCompile(`\[([^\]\n]+)\]\(([^)\s\n]+)\)`).ReplaceAllString(s, `<a href="$2">$1</a>`)

	s = regexp.MustCompile(`(?m)^([ \t]*)[-*]\s+`).ReplaceAllString(s, "$1• ")

	for i, body := range spans {
		ph := fmt.Sprintf("\x00IC%d\x00", i)
		s = strings.ReplaceAll(s, ph, "<code>"+escapeHTML(body)+"</code>")
	}

	for i, blk := range fences {
		ph := fmt.Sprintf("\x00FB%d\x00", i)
		var b strings.Builder
		b.WriteString("<pre>")
		if blk.lang != "" {
			b.WriteString(`<code class="language-` + escapeHTML(blk.lang) + `">`)
		} else {
			b.WriteString("<code>")
		}
		b.WriteString(escapeHTML(blk.body))
		b.WriteString("</code></pre>")
		s = strings.ReplaceAll(s, ph, b.String())
	}

	return s
}
