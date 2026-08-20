package telegram

import (
	"strings"
	"testing"

	"github.com/go-telegram/bot/models"
	"github.com/stretchr/testify/require"
)

func TestFormatReplyEmpty(t *testing.T) {
	text, mode := formatReply("")
	require.Equal(t, "", text)
	require.Equal(t, models.ParseMode(""), mode)
}

func TestFormatReplyPlainText(t *testing.T) {
	text, mode := formatReply("hello world")
	require.Equal(t, "hello world", text)
	require.Equal(t, models.ParseModeHTML, mode)
}

func TestFormatReplyMarkdownConverted(t *testing.T) {

	in := "Hello **Pavel**, see [TON](https://ton.org)."
	text, mode := formatReply(in)
	require.Equal(t, models.ParseModeHTML, mode)
	require.Contains(t, text, "<b>Pavel</b>")
	require.Contains(t, text, `<a href="https://ton.org">TON</a>`)
}

func TestFormatReplyWithThink(t *testing.T) {
	raw := "<think>\nuser said hi, respond friendly\n</think>\n\nHi! How can I help?"
	text, mode := formatReply(raw)
	require.Equal(t, models.ParseModeHTML, mode)
	require.Contains(t, text, "<blockquote expandable>")
	require.Contains(t, text, "user said hi, respond friendly")
	require.Contains(t, text, "</blockquote>")
	require.Contains(t, text, "Hi! How can I help?")

	require.True(t, strings.Index(text, "Hi!") < strings.Index(text, "<blockquote"),
		"reply body should appear before the thinking blockquote")
}

func TestFormatReplyEmptyThink(t *testing.T) {
	text, mode := formatReply("<think></think>\n\nreply only")
	require.Equal(t, "reply only", text)
	require.Equal(t, models.ParseModeHTML, mode)
}

func TestFormatReplyThinkingEscapedBodyConverted(t *testing.T) {

	raw := "<think>x < 5 && y > 3</think>\n\nthe answer is **42**"
	text, mode := formatReply(raw)
	require.Equal(t, models.ParseModeHTML, mode)

	require.Contains(t, text, "<b>42</b>")

	require.Contains(t, text, "x &lt; 5 &amp;&amp; y &gt; 3")
}

func TestStripMarkupRemovesTags(t *testing.T) {
	in := "Hello <b>bold</b> and <a href=\"x\">link</a> and &amp; symbol"
	require.Equal(t, "Hello bold and link and & symbol", stripMarkup(in))
}

func TestStripMarkupOnPlainText(t *testing.T) {
	require.Equal(t, "no tags here", stripMarkup("no tags here"))
}
