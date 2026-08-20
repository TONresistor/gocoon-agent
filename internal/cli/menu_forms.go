package cli

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/charmbracelet/huh"

	"github.com/TONresistor/gocoon-agent/internal/access"
	"github.com/TONresistor/gocoon-agent/internal/config"
	"github.com/TONresistor/gocoon-agent/internal/localsettings"
	"github.com/TONresistor/gocoon-agent/internal/memory"
	"github.com/TONresistor/gocoon-agent/internal/tools/permissions"
	"github.com/TONresistor/gocoon-agent/pkg/allowlist"
)

func editConfigForm() error {
	path := config.DefaultPath()
	cfg, err := config.Load(path)
	if err != nil {
		return err
	}
	model := cfg.Model
	systemPrompt := cfg.SystemPrompt
	temperature := strconv.FormatFloat(float64(cfg.Generation.Temperature), 'f', -1, 32)
	history := strconv.Itoa(cfg.HistoryMaxMessages)
	iterations := strconv.Itoa(cfg.MaxToolIterations)
	heartbeat := cfg.Heartbeat.Enabled
	intervalMinutes := strconv.Itoa(max(1, cfg.Heartbeat.IntervalMs/60000))
	timeoutSeconds := strconv.Itoa(max(1, cfg.Heartbeat.TimeoutMs/1000))
	var telegramToken, tavilyKey, openRouterKey string
	adminID, _, _ := probeAdminChatID(context.Background(), config.DefaultDir())
	admin := ""
	if adminID != 0 {
		admin = strconv.FormatInt(adminID, 10)
	}

	form := setupForm(
		huh.NewInput().Title("Model").Value(&model),
		huh.NewText().Title("System prompt").Lines(5).CharLimit(12000).Value(&systemPrompt),
		huh.NewInput().Title("Temperature").Value(&temperature).Validate(validateFloat32),
		huh.NewInput().Title("History messages").Value(&history).Validate(validatePositiveInt),
		huh.NewInput().Title("Maximum tool iterations").Value(&iterations).Validate(validatePositiveInt),
		huh.NewInput().Title("Admin Telegram user ID").Value(&admin).Validate(func(value string) error { _, err := parseAdminChatID(value); return err }),
		huh.NewConfirm().Title("Heartbeat enabled").Value(&heartbeat),
		huh.NewInput().Title("Heartbeat interval in minutes").Value(&intervalMinutes).Validate(validatePositiveInt),
		huh.NewInput().Title("Heartbeat timeout in seconds").Value(&timeoutSeconds).Validate(validatePositiveInt),
		huh.NewInput().Title("New Telegram bot token").Description("Leave blank to keep the current token.").EchoMode(huh.EchoModePassword).Value(&telegramToken),
		huh.NewInput().Title("New Tavily API key").Description("Leave blank to keep the current key.").EchoMode(huh.EchoModePassword).Value(&tavilyKey),
		huh.NewInput().Title("New OpenRouter API key").Description("Leave blank to keep the current key.").EchoMode(huh.EchoModePassword).Value(&openRouterKey),
	)
	if err := form.Run(); err != nil {
		return err
	}
	parsedTemperature, _ := strconv.ParseFloat(temperature, 32)
	parsedHistory, _ := strconv.Atoi(history)
	parsedIterations, _ := strconv.Atoi(iterations)
	parsedInterval, _ := strconv.Atoi(intervalMinutes)
	parsedTimeout, _ := strconv.Atoi(timeoutSeconds)
	parsedAdmin, err := parseAdminChatID(admin)
	if err != nil {
		return err
	}
	next := cfg.Clone()
	next.Model = strings.TrimSpace(model)
	next.SystemPrompt = strings.TrimSpace(systemPrompt)
	next.Generation.Temperature = float32(parsedTemperature)
	next.HistoryMaxMessages = parsedHistory
	next.MaxToolIterations = parsedIterations
	next.Heartbeat.Enabled = heartbeat
	next.Heartbeat.IntervalMs = parsedInterval * 60000
	next.Heartbeat.TimeoutMs = parsedTimeout * 1000
	if strings.TrimSpace(telegramToken) != "" {
		next.SetTelegramBotToken(strings.TrimSpace(telegramToken))
	}
	if strings.TrimSpace(tavilyKey) != "" {
		next.SetTavilyAPIKey(strings.TrimSpace(tavilyKey))
	}
	if strings.TrimSpace(openRouterKey) != "" {
		next.SetOpenRouterAPIKey(strings.TrimSpace(openRouterKey))
	}
	if err := next.Validate(); err != nil {
		return err
	}
	if err := config.Save(path, &next); err != nil {
		return err
	}
	mem, err := memory.Open(filepath.Join(config.DefaultDir(), "history.db"))
	if err != nil {
		return err
	}
	defer func() { _ = mem.Close() }()
	return mem.SetAdminChatID(context.Background(), parsedAdmin)
}

func editAccessForm() error {
	settings, err := localsettings.Load(config.DefaultDir())
	if err != nil {
		return err
	}
	dmMode := settings.Access.DM.Mode
	groupMode := settings.Access.Group.Mode
	rate := strconv.Itoa(settings.Access.Rate.PerUserHour)
	groups := joinInt64(settings.Access.Group.Groups)
	modeOptions := []huh.Option[string]{
		huh.NewOption("Admin only", access.ModeOff),
		huh.NewOption("Allowlist", access.ModeAllowlist),
		huh.NewOption("Everyone", access.ModeAll),
	}
	form := setupForm(
		huh.NewSelect[string]().Title("Direct messages").Options(modeOptions...).Value(&dmMode),
		huh.NewSelect[string]().Title("Groups").Options(modeOptions...).Value(&groupMode),
		huh.NewInput().Title("Requests per user per hour").Value(&rate).Validate(validateNonNegativeInt),
		huh.NewText().Title("Allowed group IDs").Description("One numeric Telegram chat ID per line.").Lines(6).Value(&groups).Validate(validateInt64Lines),
	)
	if err := form.Run(); err != nil {
		return err
	}
	parsedRate, _ := strconv.Atoi(rate)
	parsedGroups, err := parseInt64Lines(groups)
	if err != nil {
		return err
	}
	settings.Access.DM.Mode = dmMode
	settings.Access.Group.Mode = groupMode
	settings.Access.Group.Groups = parsedGroups
	settings.Access.Rate.PerUserHour = parsedRate
	return localsettings.Save(config.DefaultDir(), &settings)
}

func editTrustedUsersForm() error {
	settings, err := localsettings.Load(config.DefaultDir())
	if err != nil {
		return err
	}
	var lines []string
	for _, user := range settings.TrustedUsers {
		lines = append(lines, strconv.FormatInt(user.ID, 10))
	}
	raw := strings.Join(lines, "\n")
	if err := setupForm(huh.NewText().Title("Trusted Telegram users").Description("One numeric user ID per line. Paste as many as needed.").Lines(12).Value(&raw).Validate(validateInt64Lines)).Run(); err != nil {
		return err
	}
	ids, err := parseInt64Lines(raw)
	if err != nil {
		return err
	}
	existing := map[int64]allowlist.User{}
	for _, user := range settings.TrustedUsers {
		existing[user.ID] = user
	}
	settings.TrustedUsers = make([]allowlist.User, 0, len(ids))
	for _, id := range ids {
		user := existing[id]
		user.ID = id
		if user.AddedAt == "" {
			user.AddedAt = time.Now().UTC().Format(time.RFC3339)
		}
		settings.TrustedUsers = append(settings.TrustedUsers, user)
	}
	return localsettings.Save(config.DefaultDir(), &settings)
}

func editToolForm(name string) error {
	registry, err := permissions.Load(toolsJSONPath())
	if err != nil {
		return err
	}
	perm, ok := registry.Effective(name)
	if !ok {
		return fmt.Errorf("unknown tool %q", name)
	}
	enabled := perm.Enabled
	if permissions.IsOwnerDMOnly(name) {
		if err := setupForm(
			huh.NewConfirm().Title(name).Description("Restricted to admin DMs for safety.").Value(&enabled),
		).Run(); err != nil {
			return err
		}
		perm.Enabled = enabled
		if err := registry.Set(name, perm); err != nil {
			return err
		}
		return registry.Save(toolsJSONPath())
	}

	dmAccess := toolAccessLevel(perm, permissions.WhereDM)
	groupAccess := toolAccessLevel(perm, permissions.WhereGroup)
	accessOptions := []huh.Option[string]{
		huh.NewOption("Admin only", toolAccessAdmin),
		huh.NewOption("Trusted users", toolAccessTrusted),
		huh.NewOption("All", toolAccessAll),
	}
	if err := setupForm(
		huh.NewConfirm().Title(name).Description("Enable this tool").Value(&enabled),
		huh.NewSelect[string]().Title("DM access").Options(accessOptions...).Value(&dmAccess),
		huh.NewSelect[string]().Title("Group access").Options(accessOptions...).Value(&groupAccess),
	).Run(); err != nil {
		return err
	}
	perm.Enabled = enabled
	if err := setToolAccessLevel(&perm, permissions.WhereDM, dmAccess); err != nil {
		return err
	}
	if err := setToolAccessLevel(&perm, permissions.WhereGroup, groupAccess); err != nil {
		return err
	}
	if err := registry.Set(name, perm); err != nil {
		return err
	}
	return registry.Save(toolsJSONPath())
}

const (
	toolAccessAdmin   = "admin"
	toolAccessTrusted = "trusted"
	toolAccessAll     = "all"
)

func toolAccessLevel(perm permissions.Permission, surface permissions.Where) string {
	switch {
	case perm.Anyone.Allows(surface):
		return toolAccessAll
	case perm.Trusted.Allows(surface):
		return toolAccessTrusted
	default:
		return toolAccessAdmin
	}
}

func setToolAccessLevel(perm *permissions.Permission, surface permissions.Where, level string) error {
	perm.Admin |= surface
	perm.Trusted &^= surface
	perm.Anyone &^= surface
	switch level {
	case toolAccessAdmin:
		return nil
	case toolAccessTrusted:
		perm.Trusted |= surface
		return nil
	case toolAccessAll:
		perm.Anyone |= surface
		return nil
	default:
		return fmt.Errorf("unknown tool access level %q", level)
	}
}

func editVoiceForm() error {
	settings, err := localsettings.Load(config.DefaultDir())
	if err != nil {
		return err
	}
	transcribe := settings.Voice.TranscribeIncoming
	replyMode := settings.Voice.ReplyMode
	voice := settings.Voice.Voice
	maxChars := strconv.Itoa(settings.Voice.MaxReplyChars)
	form := setupForm(
		huh.NewConfirm().Title("Understand incoming voice messages").Value(&transcribe),
		huh.NewSelect[string]().Title("Reply with voice").Options(
			huh.NewOption("Never", "off"), huh.NewOption("When received", "mirror"), huh.NewOption("Always", "always"),
		).Value(&replyMode),
		huh.NewInput().Title("Voice").Description("OpenRouter voice identifier, for example af_heart.").Value(&voice),
		huh.NewInput().Title("Maximum reply characters").Value(&maxChars).Validate(validateNonNegativeInt),
	)
	if err := form.Run(); err != nil {
		return err
	}
	parsedMax, _ := strconv.Atoi(maxChars)
	settings.Voice.TranscribeIncoming = transcribe
	settings.Voice.ReplyMode = replyMode
	settings.Voice.Voice = strings.TrimSpace(voice)
	settings.Voice.MaxReplyChars = parsedMax
	return localsettings.Save(config.DefaultDir(), &settings)
}

func editSecretaryForm() error {
	settings, err := localsettings.Load(config.DefaultDir())
	if err != nil {
		return err
	}
	enabled := settings.Secretary.Enabled
	instructions := settings.Secretary.Instructions
	form := setupForm(
		huh.NewConfirm().Title("Secretary mode").Description("Let the agent reply through Telegram Business on your behalf.").Value(&enabled),
		huh.NewText().Title("Instructions").Description("How the agent should represent you.").Lines(12).CharLimit(8192).Value(&instructions),
	)
	if err := form.Run(); err != nil {
		return err
	}
	settings.Secretary.Enabled = enabled
	settings.Secretary.Instructions = strings.TrimSpace(instructions)
	return localsettings.Save(config.DefaultDir(), &settings)
}

func topupForm(ctx context.Context) error {
	var amount string
	var confirmed bool
	form := setupForm(
		huh.NewInput().Title("GRAM amount").Description("Amount added to the active COCOON payment channel.").Value(&amount).Validate(func(value string) error { _, err := tonToNano(value); return err }),
		huh.NewConfirm().Title("Submit this on-chain top-up?").Affirmative("Top up").Negative("Cancel").Value(&confirmed),
	)
	if err := form.Run(); err != nil {
		return err
	}
	if !confirmed {
		return nil
	}
	nano, err := tonToNano(amount)
	if err != nil {
		return err
	}
	gocoonBin, err := ensureGocoonExtracted()
	if err != nil {
		return err
	}
	clientSC, err := fetchClientSC(ctx, runnerBaseURL)
	if err != nil {
		return err
	}
	if err := runForeground(ctx, gocoonBin, "channel", "topup", "--amount", nano, "--client-sc", clientSC); err != nil {
		return err
	}
	waitForEnter()
	return nil
}

func withdrawForm(ctx context.Context) error {
	var destination string
	var phrase string
	form := setupForm(
		huh.NewInput().Title("Destination wallet").Description("TON address or .ton domain owned by you.").Value(&destination).Validate(func(value string) error {
			if strings.TrimSpace(value) == "" {
				return errors.New("destination is required")
			}
			return nil
		}),
		huh.NewInput().Title("Type WITHDRAW EVERYTHING to confirm").Description("This closes the COCOON channel and withdraws both wallets. It is irreversible.").Value(&phrase).Validate(func(value string) error {
			if value != "WITHDRAW EVERYTHING" {
				return errors.New("confirmation phrase does not match")
			}
			return nil
		}),
	)
	if err := form.Run(); err != nil {
		return err
	}
	if err := runWithdrawAll(ctx, strings.TrimSpace(destination), true, cliWithdrawProgress); err != nil {
		return err
	}
	waitForEnter()
	return nil
}

func validateFloat32(value string) error {
	_, err := strconv.ParseFloat(strings.TrimSpace(value), 32)
	return err
}

func validatePositiveInt(value string) error {
	n, err := strconv.Atoi(strings.TrimSpace(value))
	if err != nil {
		return err
	}
	if n <= 0 {
		return errors.New("must be greater than zero")
	}
	return nil
}

func validateNonNegativeInt(value string) error {
	n, err := strconv.Atoi(strings.TrimSpace(value))
	if err != nil {
		return err
	}
	if n < 0 {
		return errors.New("must not be negative")
	}
	return nil
}

func validateInt64Lines(value string) error {
	_, err := parseInt64Lines(value)
	return err
}

func parseInt64Lines(value string) ([]int64, error) {
	seen := map[int64]bool{}
	var out []int64
	for _, raw := range strings.FieldsFunc(value, func(r rune) bool { return r == '\n' || r == '\r' || r == ',' || r == ' ' || r == '\t' }) {
		id, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
		if err != nil || id == 0 {
			return nil, fmt.Errorf("invalid Telegram ID %q", raw)
		}
		if !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out, nil
}

func joinInt64(values []int64) string {
	lines := make([]string, 0, len(values))
	for _, value := range values {
		lines = append(lines, strconv.FormatInt(value, 10))
	}
	return strings.Join(lines, "\n")
}

func uniqueLines(value string) []string {
	seen := map[string]bool{}
	var out []string
	for _, line := range strings.Split(value, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || seen[line] {
			continue
		}
		seen[line] = true
		out = append(out, line)
	}
	return out
}

func waitForEnter() {
	fmt.Print("\nPress Enter to return to gocoon-agent...")
	_, _ = bufio.NewReader(os.Stdin).ReadString('\n')
}
