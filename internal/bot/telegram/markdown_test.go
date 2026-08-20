package telegram

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestMarkdownPlainText(t *testing.T) {
	require.Equal(t, "hello world", markdownToTelegramHTML("hello world"))
}

func TestMarkdownEmpty(t *testing.T) {
	require.Equal(t, "", markdownToTelegramHTML(""))
}

func TestMarkdownBold(t *testing.T) {
	require.Equal(t, "<b>Pavel Durov</b>", markdownToTelegramHTML("**Pavel Durov**"))
	require.Equal(t,
		"Hello <b>world</b> and <b>peace</b>",
		markdownToTelegramHTML("Hello **world** and **peace**"))
}

func TestMarkdownBoldUnderscore(t *testing.T) {
	require.Equal(t, "<b>strong</b>", markdownToTelegramHTML("__strong__"))
}

func TestMarkdownItalic(t *testing.T) {
	require.Equal(t, "this is <i>italic</i> here", markdownToTelegramHTML("this is *italic* here"))
}

func TestMarkdownItalicNotMatchedInsideBold(t *testing.T) {

	require.Equal(t, "<b>bold</b>", markdownToTelegramHTML("**bold**"))
}

func TestMarkdownInlineCode(t *testing.T) {
	require.Equal(t, "use <code>fmt.Println</code> here",
		markdownToTelegramHTML("use `fmt.Println` here"))
}

func TestMarkdownInlineCodePreservesAsterisks(t *testing.T) {

	require.Equal(t, "<code>**not bold**</code>",
		markdownToTelegramHTML("`**not bold**`"))
}

func TestMarkdownFencedBlock(t *testing.T) {
	in := "```go\nfunc main() {}\n```"
	out := markdownToTelegramHTML(in)
	require.Contains(t, out, `<pre><code class="language-go">`)
	require.Contains(t, out, "func main() {}")
	require.Contains(t, out, "</code></pre>")
}

func TestMarkdownFencedBlockNoLang(t *testing.T) {
	in := "```\nplain code\n```"
	out := markdownToTelegramHTML(in)
	require.Contains(t, out, "<pre><code>plain code</code></pre>")
}

func TestMarkdownFencedBlockEscapesContent(t *testing.T) {
	in := "```\nif (x < 5) { /* y > 3 */ }\n```"
	out := markdownToTelegramHTML(in)
	require.Contains(t, out, "if (x &lt; 5) { /* y &gt; 3 */ }")
}

func TestMarkdownLink(t *testing.T) {
	require.Equal(t,
		`see <a href="https://ton.org">TON</a>`,
		markdownToTelegramHTML("see [TON](https://ton.org)"))
}

func TestMarkdownHeading(t *testing.T) {
	require.Equal(t, "<b>Key Features</b>", markdownToTelegramHTML("### Key Features"))
	require.Equal(t, "<b>Big Title</b>", markdownToTelegramHTML("# Big Title"))
}

func TestMarkdownBulletList(t *testing.T) {
	in := "- first item\n- second item\n- third"
	out := markdownToTelegramHTML(in)
	require.Equal(t, "• first item\n• second item\n• third", out)
}

func TestMarkdownNumberedListPreserved(t *testing.T) {
	in := "1. first\n2. second"
	out := markdownToTelegramHTML(in)
	require.Equal(t, "1. first\n2. second", out)
}

func TestMarkdownBoldInsideList(t *testing.T) {
	in := "- **High Scalability**: 30k+ TPS\n- **Low fees**"
	out := markdownToTelegramHTML(in)
	require.Equal(t, "• <b>High Scalability</b>: 30k+ TPS\n• <b>Low fees</b>", out)
}

func TestMarkdownEscapesHTMLOutsideCode(t *testing.T) {
	in := "if x < 5 then **boom**"
	out := markdownToTelegramHTML(in)
	require.Equal(t, "if x &lt; 5 then <b>boom</b>", out)
}

func TestMarkdownComplexExample(t *testing.T) {
	in := `### Key Features

- **High Scalability**: 30,000+ TPS
- **Smart Contracts**: in ` + "`FunC`" + ` and ` + "`Tact`" + `

See [docs](https://ton.org).`
	out := markdownToTelegramHTML(in)
	require.Contains(t, out, "<b>Key Features</b>")
	require.Contains(t, out, "<b>High Scalability</b>")
	require.Contains(t, out, "<code>FunC</code>")
	require.Contains(t, out, "<code>Tact</code>")
	require.Contains(t, out, `<a href="https://ton.org">docs</a>`)
	require.Contains(t, out, "• <b>High Scalability</b>")
	require.Contains(t, out, "• <b>Smart Contracts</b>")
}
