package cli

import (
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/stretchr/testify/require"
)

func TestSetupQRCodeIsDistinctAndFitsTheFrame(t *testing.T) {
	const width = setupFrameWidth - 2
	first := setupQRCode("UQAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAJKZ", width)
	second := setupQRCode("UQBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBFKZ", width)

	require.NotEmpty(t, first)
	require.NotEqual(t, first, second)
	for _, line := range strings.Split(first, "\n") {
		require.Equal(t, width, lipgloss.Width(line))
	}
}

func TestFundingBoxOrdersAndCentersContent(t *testing.T) {
	const address = "UQAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAJKZ"
	lines := fundingBoxContent("20", address)
	addressIndex := -1
	for i, line := range lines {
		require.LessOrEqual(t, lipgloss.Width(line), setupFrameWidth-2)
		if strings.TrimSpace(line) == address {
			addressIndex = i
		}
	}
	require.Greater(t, addressIndex, 2, "QR must appear before the address")
	require.Equal(t, setupFrameWidth-2, lipgloss.Width(lines[addressIndex]))
	require.Equal(t, "(then press Enter to wait for confirmation)", strings.TrimSpace(lines[len(lines)-1]))
}

func TestCLIBannerFitsSetupFrame(t *testing.T) {
	rawLines := strings.Split(cliBanner, "\n")
	lines := strings.Split(centeredCLIBanner(), "\n")
	require.Len(t, lines, len(rawLines))
	maxWidth := 0
	for _, line := range rawLines {
		maxWidth = max(maxWidth, lipgloss.Width(line))
	}
	leftPadding := strings.Repeat(" ", (setupFrameWidth-maxWidth)/2)
	for i, line := range lines {
		require.Equal(t, setupFrameWidth, lipgloss.Width(line))
		require.Equal(t, leftPadding+rawLines[i], strings.TrimRight(line, " "))
	}
}

func TestSetupFrameDoesNotRepeatLegacyHeader(t *testing.T) {
	frame := setupFrame(0)
	require.NotContains(t, frame, "gocoon-agent setup")
	require.NotContains(t, frame, "Telegram AI agent powered by COCOON inference over TON")
	require.NotContains(t, frame, "╠")
}

func TestProgressLineUsesStepCountWithoutPercentage(t *testing.T) {
	line := progressLine(3)
	require.Contains(t, line, "step 4 of 8")
	require.NotContains(t, line, "%")
}

func TestClearScreenAlsoClearsScrollback(t *testing.T) {
	require.Contains(t, clearScreenSequence, "\033[2J")
	require.Contains(t, clearScreenSequence, "\033[3J")
}

func TestSetupThemeUsesBlueForEveryInteractiveAccent(t *testing.T) {
	theme := setupTheme()
	foregrounds := []lipgloss.TerminalColor{
		theme.Focused.Title.GetForeground(),
		theme.Focused.NoteTitle.GetForeground(),
		theme.Focused.Directory.GetForeground(),
		theme.Focused.SelectSelector.GetForeground(),
		theme.Focused.NextIndicator.GetForeground(),
		theme.Focused.PrevIndicator.GetForeground(),
		theme.Focused.MultiSelectSelector.GetForeground(),
		theme.Focused.SelectedOption.GetForeground(),
		theme.Focused.SelectedPrefix.GetForeground(),
		theme.Focused.TextInput.Prompt.GetForeground(),
		theme.Focused.TextInput.Cursor.GetForeground(),
	}
	for _, foreground := range foregrounds {
		require.Equal(t, setupBlue, foreground)
	}
	require.Equal(t, setupBlue, theme.Focused.FocusedButton.GetBackground())
	require.Equal(t, lipgloss.HiddenBorder(), theme.Focused.Base.GetBorderStyle())
}
