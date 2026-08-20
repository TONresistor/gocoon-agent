package cli

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/huh"
	"github.com/charmbracelet/lipgloss"
	"github.com/mdp/qrterminal/v3"
)

const setupFrameWidth = 72
const clearScreenSequence = "\033[H\033[2J\033[3J"

const cliBanner = ` █▀▀▌                          ▐█▌                 ▐▌
▐▌    ▟█▙  ▟██▖ ▟█▙  ▟█▙ ▐▙██▖ ▐█▌  ▟█▟▌ ▟█▙ ▐▙██▖▐███
▐▌▗▄▖▐▛ ▜▌▐▛  ▘▐▛ ▜▌▐▛ ▜▌▐▛ ▐▌ █ █ ▐▛ ▜▌▐▙▄▟▌▐▛ ▐▌ ▐▌
▐▌▝▜▌▐▌ ▐▌▐▌   ▐▌ ▐▌▐▌ ▐▌▐▌ ▐▌ ███ ▐▌ ▐▌▐▛▀▀▘▐▌ ▐▌ ▐▌
 █▄▟▌▝█▄█▘▝█▄▄▌▝█▄█▘▝█▄█▘▐▌ ▐▌▗█ █▖▝█▄█▌▝█▄▄▌▐▌ ▐▌ ▐▙▄
  ▀▀  ▝▀▘  ▝▀▀  ▝▀▘  ▝▀▘ ▝▘ ▝▘▝▘ ▝▘ ▞▀▐▌ ▝▀▀ ▝▘ ▝▘  ▀▀
                                    ▜█▛▘`

var (
	setupBlue   = lipgloss.Color("#0098EA")
	setupGreen  = lipgloss.Color("#22C55E")
	setupYellow = lipgloss.Color("#F59E0B")
	setupRed    = lipgloss.Color("#EF4444")
	setupMuted  = lipgloss.Color("#6B7280")
	setupWhite  = lipgloss.Color("#F8FAFC")

	infoStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("#A0D8EF"))
	okStyle   = lipgloss.NewStyle().Foreground(setupGreen)
	warnStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("#FF8C42"))

	setupBorderStyle = lipgloss.NewStyle().Foreground(setupBlue)
	setupTitleStyle  = lipgloss.NewStyle().Bold(true).Foreground(setupBlue)
	setupDimStyle    = lipgloss.NewStyle().Foreground(setupMuted)
	setupOKStyle     = lipgloss.NewStyle().Foreground(setupGreen)
	setupWarnStyle   = lipgloss.NewStyle().Foreground(setupYellow)
	setupErrStyle    = lipgloss.NewStyle().Foreground(setupRed)
	setupWhiteStyle  = lipgloss.NewStyle().Foreground(setupWhite)
)

type setupStep struct {
	Label string
	Desc  string
	Value string
}

var setupSteps = []setupStep{
	{Label: "Bot", Desc: "Telegram token"},
	{Label: "Admin", Desc: "Telegram user ID"},
	{Label: "Web", Desc: "Optional search key"},
	{Label: "Wallet", Desc: "Agent TON wallet"},
	{Label: "Workspace", Desc: "Persistent files"},
	{Label: "Cocoon", Desc: "Inference wallet"},
	{Label: "Funding", Desc: "Send GRAM"},
	{Label: "Ready", Desc: "Config + database"},
}

func setupTheme() *huh.Theme {
	t := huh.ThemeCharm()
	t.Focused.Base = t.Focused.Base.BorderStyle(lipgloss.HiddenBorder())
	t.Focused.Card = t.Focused.Base
	t.Focused.Title = t.Focused.Title.Foreground(setupBlue).Bold(true)
	t.Focused.NoteTitle = t.Focused.NoteTitle.Foreground(setupBlue).Bold(true)
	t.Focused.Directory = t.Focused.Directory.Foreground(setupBlue)
	t.Focused.Description = t.Focused.Description.Foreground(setupMuted)
	t.Focused.SelectSelector = t.Focused.SelectSelector.Foreground(setupBlue)
	t.Focused.NextIndicator = t.Focused.NextIndicator.Foreground(setupBlue)
	t.Focused.PrevIndicator = t.Focused.PrevIndicator.Foreground(setupBlue)
	t.Focused.MultiSelectSelector = t.Focused.MultiSelectSelector.Foreground(setupBlue)
	t.Focused.SelectedOption = t.Focused.SelectedOption.Foreground(setupBlue)
	t.Focused.SelectedPrefix = t.Focused.SelectedPrefix.Foreground(setupBlue)
	t.Focused.TextInput.Prompt = t.Focused.TextInput.Prompt.Foreground(setupBlue)
	t.Focused.TextInput.Cursor = t.Focused.TextInput.Cursor.Foreground(setupBlue)
	t.Focused.FocusedButton = t.Focused.FocusedButton.Foreground(lipgloss.Color("#00111A")).Background(setupBlue).Bold(true)
	t.Focused.Next = t.Focused.FocusedButton
	t.Focused.BlurredButton = t.Focused.BlurredButton.Foreground(setupWhite).Background(lipgloss.Color("#1F2937"))
	t.Focused.ErrorIndicator = t.Focused.ErrorIndicator.Foreground(setupRed)
	t.Focused.ErrorMessage = t.Focused.ErrorMessage.Foreground(setupRed)
	t.Blurred = t.Focused
	t.Blurred.Base = t.Focused.Base.BorderStyle(lipgloss.HiddenBorder())
	t.Group.Title = t.Focused.Title
	t.Group.Description = t.Focused.Description
	return t
}

func wizardForm(fields ...huh.Field) *huh.Form {
	return huh.NewForm(huh.NewGroup(fields...)).WithTheme(setupTheme())
}

func setupForm(fields ...huh.Field) *huh.Form {
	page := make([]huh.Field, 0, len(fields)+1)
	page = append(page, huh.NewNote().Title(centeredCLIBanner()))
	page = append(page, fields...)
	return huh.NewForm(huh.NewGroup(page...)).
		WithTheme(setupTheme()).
		WithProgramOptions(tea.WithAltScreen())
}

func redrawSetup(current int) {
	clearScreen()
	fmt.Println()
	printCLIBanner()
	fmt.Println()
	fmt.Println(setupFrame(current))
	fmt.Println()
}

func printCLIBanner() {
	fmt.Println(setupTitleStyle.Render(centeredCLIBanner()))
}

func centeredCLIBanner() string {
	lines := strings.Split(cliBanner, "\n")
	maxWidth := 0
	for _, line := range lines {
		maxWidth = max(maxWidth, lipgloss.Width(line))
	}
	leftPadding := max(0, (setupFrameWidth-maxWidth)/2)
	for i, line := range lines {
		content := strings.Repeat(" ", leftPadding) + line
		lines[i] = content + strings.Repeat(" ", max(0, setupFrameWidth-lipgloss.Width(content)))
	}
	return strings.Join(lines, "\n")
}

func clearScreen() {
	fmt.Print(clearScreenSequence)
}

func setSetupStepValue(index int, value string) {
	if index < 0 || index >= len(setupSteps) {
		return
	}
	setupSteps[index].Value = value
}

func setupFrame(current int) string {
	if current < 0 {
		current = 0
	}
	if current > len(setupSteps) {
		current = len(setupSteps)
	}

	var out []string
	out = append(out, topBorder("═"))
	out = append(out, frameRow(""))

	const labelWidth = 11
	for i, step := range setupSteps {
		var marker, label, suffix string
		switch {
		case i < current:
			marker = setupOKStyle.Render("✓")
			label = setupWhiteStyle.Render(padVisible(step.Label, labelWidth))
			suffix = setupOKStyle.Render(valueOrDone(step.Value))
		case i == current && current < len(setupSteps):
			marker = setupTitleStyle.Render("▸")
			label = setupTitleStyle.Render(padVisible(step.Label, labelWidth))
			suffix = setupDimStyle.Render(step.Desc)
		default:
			marker = setupDimStyle.Render("○")
			label = setupDimStyle.Render(padVisible(step.Label, labelWidth))
			suffix = setupDimStyle.Render(step.Desc)
		}
		out = append(out, frameRow("  "+marker+" "+label+suffix))
	}

	out = append(out, frameRow(""))
	out = append(out, frameRow(progressLine(current)))
	out = append(out, frameRow(""))
	out = append(out, bottomBorder("═"))
	return strings.Join(out, "\n")
}

func valueOrDone(s string) string {
	if strings.TrimSpace(s) == "" {
		return "done"
	}
	return s
}

func progressLine(current int) string {
	total := len(setupSteps)
	if total == 0 {
		return ""
	}
	barLen := 28
	filled := current * barLen / total
	if current == total {
		filled = barLen
	}
	bar := setupTitleStyle.Render(strings.Repeat("█", filled)) +
		setupDimStyle.Render(strings.Repeat("░", barLen-filled))
	return "  " + bar + "  " + setupDimStyle.Render(fmt.Sprintf("step %d of %d", min(current+1, total), total))
}

func setupNoteBox(title, body string, foreground lipgloss.TerminalColor) {
	style := lipgloss.NewStyle().Foreground(foreground)
	titleStyle := lipgloss.NewStyle().Foreground(foreground).Bold(true)
	fmt.Println(noteBorderTop(title, style, titleStyle))
	for _, line := range strings.Split(body, "\n") {
		for _, wrapped := range wrapNoteLine(line) {
			fmt.Println(noteRow(wrapped, style))
		}
	}
	fmt.Println(noteBorderBottom(style))
	fmt.Println()
}

func setupFundingBox(amount, address string) {
	style := lipgloss.NewStyle().Foreground(setupYellow)
	titleStyle := lipgloss.NewStyle().Foreground(setupYellow).Bold(true)
	fmt.Println(noteBorderTop("Fund COCOON wallet", style, titleStyle))
	for _, line := range fundingBoxContent(amount, address) {
		fmt.Println(noteRow(line, style))
	}
	fmt.Println(noteBorderBottom(style))
	fmt.Println()
}

func fundingBoxContent(amount, address string) []string {
	const contentWidth = setupFrameWidth - 2
	lines := []string{
		center("Send "+amount+" GRAM to:", contentWidth),
		"",
	}
	lines = append(lines, strings.Split(setupQRCode(address, contentWidth), "\n")...)
	lines = append(lines,
		"",
		center(address, contentWidth),
		"",
		center("(then press Enter to wait for confirmation)", contentWidth),
	)
	return lines
}

func setupFinalSummary(configPath, dbPath, workspacePath string) {
	body := strings.Join([]string{
		setupOKStyle.Render("✓") + " Config saved: " + setupWhiteStyle.Render(configPath),
		setupOKStyle.Render("✓") + " History DB:   " + setupWhiteStyle.Render(dbPath),
		setupOKStyle.Render("✓") + " Workspace:    " + setupWhiteStyle.Render(workspacePath),
		"",
		setupTitleStyle.Render("Next:") + " " + setupWhiteStyle.Render("gocoon-agent start"),
	}, "\n")
	setupNoteBox("Setup complete", body, setupGreen)
}

func setupQRCode(text string, width int) string {
	var qr strings.Builder
	qrterminal.GenerateWithConfig(strings.TrimSpace(text), qrterminal.Config{
		Level:      qrterminal.M,
		Writer:     &qr,
		HalfBlocks: true,
		QuietZone:  qrterminal.QUIET_ZONE,
	})

	lines := strings.Split(strings.TrimRight(qr.String(), "\n"), "\n")
	for i, line := range lines {
		lines[i] = center(line, width)
	}
	return strings.Join(lines, "\n")
}

func setupStatusOK(message string) {
	fmt.Println("  " + setupOKStyle.Render("✓") + " " + message)
}

func setupStatusInfo(message string) {
	fmt.Println("  " + setupTitleStyle.Render("›") + " " + setupDimStyle.Render(message))
}

func setupStatusWarn(message string) {
	fmt.Println("  " + setupWarnStyle.Render("!") + " " + setupWarnStyle.Render(message))
}

func topBorder(fill string) string {
	return "  " + setupBorderStyle.Render("╔"+strings.Repeat(fill, setupFrameWidth)+"╗")
}

func bottomBorder(fill string) string {
	return "  " + setupBorderStyle.Render("╚"+strings.Repeat(fill, setupFrameWidth)+"╝")
}

func frameRow(content string) string {
	pad := setupFrameWidth - lipgloss.Width(content)
	if pad < 0 {
		pad = 0
	}
	return "  " + setupBorderStyle.Render("║") + content + strings.Repeat(" ", pad) + setupBorderStyle.Render("║")
}

func noteBorderTop(title string, style, titleStyle lipgloss.Style) string {
	title = " " + title + " "
	pad := setupFrameWidth - lipgloss.Width(title) - 1
	if pad < 0 {
		pad = 0
	}
	return "  " + style.Render("┌─") + titleStyle.Render(title) + style.Render(strings.Repeat("─", pad)+"┐")
}

func noteBorderBottom(style lipgloss.Style) string {
	return "  " + style.Render("└"+strings.Repeat("─", setupFrameWidth)+"┘")
}

func noteRow(content string, style lipgloss.Style) string {
	pad := setupFrameWidth - lipgloss.Width(content) - 2
	if pad < 0 {
		pad = 0
	}
	return "  " + style.Render("│") + "  " + content + strings.Repeat(" ", pad) + style.Render("│")
}

func wrapNoteLine(line string) []string {
	const maxWidth = setupFrameWidth - 6
	if strings.TrimSpace(line) == "" || lipgloss.Width(line) <= maxWidth {
		return []string{line}
	}

	indent := line[:len(line)-len(strings.TrimLeft(line, " "))]
	words := strings.Fields(strings.TrimSpace(line))
	if len(words) == 0 {
		return []string{line}
	}

	var out []string
	cur := indent
	for _, word := range words {
		candidate := word
		if strings.TrimSpace(cur) != "" {
			candidate = cur + " " + word
		} else if indent != "" {
			candidate = indent + word
		}
		if lipgloss.Width(candidate) <= maxWidth {
			cur = candidate
			continue
		}
		if strings.TrimSpace(cur) != "" {
			out = append(out, cur)
			cur = indent + word
			continue
		}
		out = append(out, hardWrapWord(indent, word, maxWidth)...)
		cur = indent
	}
	if strings.TrimSpace(cur) != "" {
		out = append(out, cur)
	}
	if len(out) == 0 {
		return []string{line}
	}
	return out
}

func hardWrapWord(indent, word string, maxWidth int) []string {
	var out []string
	var cur strings.Builder
	cur.WriteString(indent)
	for _, r := range word {
		next := cur.String() + string(r)
		if lipgloss.Width(next) > maxWidth && lipgloss.Width(cur.String()) > lipgloss.Width(indent) {
			out = append(out, cur.String())
			cur.Reset()
			cur.WriteString(indent)
		}
		cur.WriteRune(r)
	}
	if strings.TrimSpace(cur.String()) != "" {
		out = append(out, cur.String())
	}
	return out
}

func center(s string, width int) string {
	pad := width - lipgloss.Width(s)
	if pad <= 0 {
		return s
	}
	left := pad / 2
	right := pad - left
	return strings.Repeat(" ", left) + s + strings.Repeat(" ", right)
}

func padVisible(s string, width int) string {
	pad := width - lipgloss.Width(s)
	if pad <= 0 {
		return s
	}
	return s + strings.Repeat(" ", pad)
}

func setupShortValue(s string) string {
	if lipgloss.Width(s) <= 24 {
		return s
	}
	r := []rune(s)
	if len(r) <= 18 {
		return s
	}
	return string(r[:10]) + "…" + string(r[len(r)-7:])
}

func setupMnemonicBlock(words []string) string {
	const perRow = 4
	var rows []string
	for i := 0; i < len(words); i += perRow {
		var cols []string
		for j := 0; j < perRow && i+j < len(words); j++ {
			cols = append(cols, fmt.Sprintf("%02d %-11s", i+j+1, words[i+j]))
		}
		rows = append(rows, "  "+strings.Join(cols, " "))
	}
	return strings.Join(rows, "\n")
}
