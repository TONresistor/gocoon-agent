package cli

import (
	"encoding/json"
	"errors"
	"sort"
	"strconv"
	"strings"

	"github.com/charmbracelet/huh"

	"github.com/TONresistor/gocoon-agent/internal/config"
	"github.com/TONresistor/gocoon-agent/internal/localsettings"
	"github.com/TONresistor/gocoon-agent/internal/moderation"
)

func editModerationForm() error {
	settings, err := localsettings.Load(config.DefaultDir())
	if err != nil {
		return err
	}
	groupOptions := moderationGroupOptions(settings)
	if len(groupOptions) == 0 {
		return errors.New("no Telegram groups are known yet")
	}
	groupID := groupOptions[0].Value
	if err := setupForm(huh.NewSelect[string]().Title("Group to moderate").Options(groupOptions...).Value(&groupID)).Run(); err != nil {
		return err
	}
	group := settings.Moderation.Groups[groupID]
	if group == nil {
		group = &moderation.Group{Mode: moderation.ModeShadow, ExemptAdmins: true}
	}
	section := "general"
	if err := setupForm(huh.NewSelect[string]().Title("Moderation section").Options(
		huh.NewOption("General", "general"),
		huh.NewOption("Blocked words", moderation.MatchKeyword),
		huh.NewOption("Links", moderation.MatchLink),
		huh.NewOption("Message flood", moderation.MatchFlood),
		huh.NewOption("Repeated messages", moderation.MatchRepeat),
		huh.NewOption("Forwarded messages", moderation.MatchForward),
		huh.NewOption("Media", moderation.MatchMedia),
		huh.NewOption("Mention flood", moderation.MatchMentionFlood),
		huh.NewOption("Message length", moderation.MatchLength),
	).Value(&section)).Run(); err != nil {
		return err
	}
	switch section {
	case "general":
		err = editModerationGeneral(group)
	case moderation.MatchKeyword:
		err = editModerationKeywords(group)
	case moderation.MatchLink:
		err = editModerationLinks(group)
	case moderation.MatchFlood:
		err = editModerationFlood(group)
	case moderation.MatchRepeat:
		err = editModerationRepeat(group)
	case moderation.MatchForward:
		err = editModerationForward(group)
	case moderation.MatchMedia:
		err = editModerationMedia(group)
	case moderation.MatchMentionFlood:
		err = editModerationMentionFlood(group)
	case moderation.MatchLength:
		err = editModerationLength(group)
	}
	if err != nil {
		return err
	}
	settings.Moderation.Groups[groupID] = group
	return localsettings.Save(config.DefaultDir(), &settings)
}

func editModerationGeneral(group *moderation.Group) error {
	enabled := group.Enabled
	mode := group.Mode
	if mode == "" {
		mode = moderation.ModeShadow
	}
	exemptAdmins := group.ExemptAdmins
	if err := setupForm(
		huh.NewConfirm().Title("Group moderation enabled").Value(&enabled),
		huh.NewSelect[string]().Title("Enforcement").Options(huh.NewOption("Test only", moderation.ModeShadow), huh.NewOption("Active", moderation.ModeActive)).Value(&mode),
		huh.NewConfirm().Title("Protect group admins").Value(&exemptAdmins),
	).Run(); err != nil {
		return err
	}
	group.Enabled = enabled
	group.Mode = mode
	group.ExemptAdmins = exemptAdmins
	return nil
}

func editModerationKeywords(group *moderation.Group) error {
	words, regex, caseSensitive, actionType, ruleIndex := moderationKeywordState(group)
	wordText := strings.Join(words, "\n")
	form := setupForm(
		huh.NewText().Title("Blocked words or phrases").Description("One entry per line. Empty lines and duplicates are removed.").Lines(14).Value(&wordText),
		huh.NewConfirm().Title("Treat entries as regular expressions").Value(&regex),
		huh.NewConfirm().Title("Case sensitive matching").Value(&caseSensitive),
		huh.NewSelect[string]().Title("Action").Options(moderationActionOptions()...).Value(&actionType),
	)
	if err := form.Run(); err != nil {
		return err
	}
	wordList := uniqueLines(wordText)
	params, _ := json.Marshal(map[string]any{"words": wordList, "regex": regex, "case_sensitive": caseSensitive})
	putModerationRule(group, ruleIndex, "blocked_words", moderation.MatchKeyword, len(wordList) > 0, params, actionType)
	return nil
}

func editModerationLinks(group *moderation.Group) error {
	rule, index := moderationRule(group, moderation.MatchLink)
	enabled := rule != nil && rule.Enabled
	blockAll, blockInvites := true, false
	var blocked, allowed []string
	if rule != nil {
		var params struct {
			BlockDomains []string `json:"block_domains"`
			AllowDomains []string `json:"allow_domains"`
			BlockAll     bool     `json:"block_all"`
			BlockInvites bool     `json:"block_invites"`
		}
		_ = json.Unmarshal(rule.Match.Params, &params)
		blockAll, blockInvites = params.BlockAll, params.BlockInvites
		blocked, allowed = params.BlockDomains, params.AllowDomains
	}
	blockedText, allowedText := strings.Join(blocked, "\n"), strings.Join(allowed, "\n")
	actionType := moderationRuleAction(rule)
	if err := setupForm(
		huh.NewConfirm().Title("Link moderation enabled").Value(&enabled),
		huh.NewConfirm().Title("Block all external links").Value(&blockAll),
		huh.NewConfirm().Title("Block Telegram invite links").Value(&blockInvites),
		huh.NewText().Title("Blocked domains").Description("One domain per line.").Lines(8).Value(&blockedText),
		huh.NewText().Title("Allowed domains").Description("When present, other domains are blocked.").Lines(8).Value(&allowedText),
		huh.NewSelect[string]().Title("Action").Options(moderationActionOptions()...).Value(&actionType),
	).Run(); err != nil {
		return err
	}
	params, _ := json.Marshal(map[string]any{
		"block_domains": uniqueLines(blockedText), "allow_domains": uniqueLines(allowedText),
		"block_all": blockAll, "block_invites": blockInvites,
	})
	putModerationRule(group, index, "links", moderation.MatchLink, enabled, params, actionType)
	return nil
}

func editModerationFlood(group *moderation.Group) error {
	rule, index := moderationRule(group, moderation.MatchFlood)
	enabled := rule != nil && rule.Enabled
	maxMessages, perSeconds := 3, 10
	if rule != nil {
		var params struct {
			MaxMessages int `json:"max_msgs"`
			PerSeconds  int `json:"per_seconds"`
		}
		_ = json.Unmarshal(rule.Match.Params, &params)
		if params.MaxMessages > 0 {
			maxMessages = params.MaxMessages
		}
		if params.PerSeconds > 0 {
			perSeconds = params.PerSeconds
		}
	}
	maxRaw, secondsRaw := strconv.Itoa(maxMessages), strconv.Itoa(perSeconds)
	actionType := moderationRuleAction(rule)
	if err := setupForm(
		huh.NewConfirm().Title("Message flood protection enabled").Value(&enabled),
		huh.NewInput().Title("Maximum messages").Value(&maxRaw).Validate(validatePositiveInt),
		huh.NewInput().Title("Window in seconds").Value(&secondsRaw).Validate(validatePositiveInt),
		huh.NewSelect[string]().Title("Action").Options(moderationActionOptions()...).Value(&actionType),
	).Run(); err != nil {
		return err
	}
	maxMessages, _ = strconv.Atoi(maxRaw)
	perSeconds, _ = strconv.Atoi(secondsRaw)
	params, _ := json.Marshal(map[string]any{"max_msgs": maxMessages, "per_seconds": perSeconds})
	putModerationRule(group, index, "message_flood", moderation.MatchFlood, enabled, params, actionType)
	return nil
}

func editModerationRepeat(group *moderation.Group) error {
	rule, index := moderationRule(group, moderation.MatchRepeat)
	enabled, count := rule != nil && rule.Enabled, 3
	if rule != nil {
		var params struct {
			Count int `json:"count"`
		}
		_ = json.Unmarshal(rule.Match.Params, &params)
		if params.Count > 1 {
			count = params.Count
		}
	}
	countRaw := strconv.Itoa(count)
	actionType := moderationRuleAction(rule)
	if err := setupForm(
		huh.NewConfirm().Title("Repeated message protection enabled").Value(&enabled),
		huh.NewInput().Title("Repeated message count").Value(&countRaw).Validate(func(value string) error {
			if err := validatePositiveInt(value); err != nil {
				return err
			}
			n, _ := strconv.Atoi(value)
			if n < 2 {
				return errors.New("must be at least 2")
			}
			return nil
		}),
		huh.NewSelect[string]().Title("Action").Options(moderationActionOptions()...).Value(&actionType),
	).Run(); err != nil {
		return err
	}
	count, _ = strconv.Atoi(countRaw)
	params, _ := json.Marshal(map[string]any{"count": count})
	putModerationRule(group, index, "repeated_messages", moderation.MatchRepeat, enabled, params, actionType)
	return nil
}

func editModerationForward(group *moderation.Group) error {
	rule, index := moderationRule(group, moderation.MatchForward)
	enabled := rule != nil && rule.Enabled
	actionType := moderationRuleAction(rule)
	if err := setupForm(
		huh.NewConfirm().Title("Forwarded message protection enabled").Value(&enabled),
		huh.NewSelect[string]().Title("Action").Options(moderationActionOptions()...).Value(&actionType),
	).Run(); err != nil {
		return err
	}
	putModerationRule(group, index, "forwarded_messages", moderation.MatchForward, enabled, nil, actionType)
	return nil
}

func editModerationMedia(group *moderation.Group) error {
	rule, index := moderationRule(group, moderation.MatchMedia)
	enabled := rule != nil && rule.Enabled
	var mediaTypes []string
	if rule != nil {
		var params struct {
			Types []string `json:"types"`
		}
		_ = json.Unmarshal(rule.Match.Params, &params)
		mediaTypes = params.Types
	}
	actionType := moderationRuleAction(rule)
	if err := setupForm(
		huh.NewConfirm().Title("Media protection enabled").Value(&enabled),
		huh.NewMultiSelect[string]().Title("Blocked media types").Options(
			huh.NewOption("Photos", "photo"), huh.NewOption("Videos", "video"), huh.NewOption("Stickers", "sticker"),
			huh.NewOption("Voice", "voice"), huh.NewOption("Audio", "audio"), huh.NewOption("Files", "document"),
		).Value(&mediaTypes),
		huh.NewSelect[string]().Title("Action").Options(moderationActionOptions()...).Value(&actionType),
	).Run(); err != nil {
		return err
	}
	params, _ := json.Marshal(map[string]any{"types": mediaTypes})
	putModerationRule(group, index, "media", moderation.MatchMedia, enabled, params, actionType)
	return nil
}

func editModerationMentionFlood(group *moderation.Group) error {
	rule, index := moderationRule(group, moderation.MatchMentionFlood)
	enabled, maximum := rule != nil && rule.Enabled, 5
	if rule != nil {
		var params struct {
			Maximum int `json:"max"`
		}
		_ = json.Unmarshal(rule.Match.Params, &params)
		if params.Maximum > 0 {
			maximum = params.Maximum
		}
	}
	maximumRaw := strconv.Itoa(maximum)
	actionType := moderationRuleAction(rule)
	if err := setupForm(
		huh.NewConfirm().Title("Mention flood protection enabled").Value(&enabled),
		huh.NewInput().Title("Maximum mentions per message").Value(&maximumRaw).Validate(validatePositiveInt),
		huh.NewSelect[string]().Title("Action").Options(moderationActionOptions()...).Value(&actionType),
	).Run(); err != nil {
		return err
	}
	maximum, _ = strconv.Atoi(maximumRaw)
	params, _ := json.Marshal(map[string]any{"max": maximum})
	putModerationRule(group, index, "mention_flood", moderation.MatchMentionFlood, enabled, params, actionType)
	return nil
}

func editModerationLength(group *moderation.Group) error {
	rule, index := moderationRule(group, moderation.MatchLength)
	enabled, maximum := rule != nil && rule.Enabled, 4000
	if rule != nil {
		var params struct {
			Maximum int `json:"max_chars"`
		}
		_ = json.Unmarshal(rule.Match.Params, &params)
		if params.Maximum > 0 {
			maximum = params.Maximum
		}
	}
	maximumRaw := strconv.Itoa(maximum)
	actionType := moderationRuleAction(rule)
	if err := setupForm(
		huh.NewConfirm().Title("Message length protection enabled").Value(&enabled),
		huh.NewInput().Title("Maximum characters").Value(&maximumRaw).Validate(validatePositiveInt),
		huh.NewSelect[string]().Title("Action").Options(moderationActionOptions()...).Value(&actionType),
	).Run(); err != nil {
		return err
	}
	maximum, _ = strconv.Atoi(maximumRaw)
	params, _ := json.Marshal(map[string]any{"max_chars": maximum})
	putModerationRule(group, index, "message_length", moderation.MatchLength, enabled, params, actionType)
	return nil
}

func moderationGroupOptions(settings localsettings.Settings) []huh.Option[string] {
	labels := map[string]string{}
	for _, group := range settings.Groups {
		id := strconv.FormatInt(group.ChatID, 10)
		label := strings.TrimSpace(group.Title)
		if label == "" {
			label = id
		} else {
			label += " · " + id
		}
		labels[id] = label
	}
	for _, chatID := range settings.Access.Group.Groups {
		id := strconv.FormatInt(chatID, 10)
		if _, ok := labels[id]; !ok {
			labels[id] = id
		}
	}
	for id := range settings.Moderation.Groups {
		if _, ok := labels[id]; !ok {
			labels[id] = id
		}
	}
	ids := make([]string, 0, len(labels))
	for id := range labels {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	options := make([]huh.Option[string], 0, len(ids))
	for _, id := range ids {
		options = append(options, huh.NewOption(labels[id], id))
	}
	return options
}

func moderationKeywordState(group *moderation.Group) ([]string, bool, bool, string, int) {
	actionType := moderation.ActionDelete
	for index, rule := range group.Rules {
		if rule.Match.Type != moderation.MatchKeyword {
			continue
		}
		var params struct {
			Words         []string `json:"words"`
			Regex         bool     `json:"regex"`
			CaseSensitive bool     `json:"case_sensitive"`
		}
		_ = json.Unmarshal(rule.Match.Params, &params)
		if rule.Action.Type != "" {
			actionType = rule.Action.Type
		}
		return params.Words, params.Regex, params.CaseSensitive, actionType, index
	}
	return nil, false, false, actionType, -1
}

func moderationRule(group *moderation.Group, matchType string) (*moderation.Rule, int) {
	for index := range group.Rules {
		if group.Rules[index].Match.Type == matchType {
			return &group.Rules[index], index
		}
	}
	return nil, -1
}

func moderationRuleAction(rule *moderation.Rule) string {
	if rule != nil && rule.Action.Type != "" {
		return rule.Action.Type
	}
	return moderation.ActionDelete
}

func moderationActionOptions() []huh.Option[string] {
	return []huh.Option[string]{
		huh.NewOption("Log only", moderation.ActionNothing),
		huh.NewOption("Delete message", moderation.ActionDelete),
		huh.NewOption("Mute user", moderation.ActionMute),
		huh.NewOption("Kick user", moderation.ActionKick),
		huh.NewOption("Ban user", moderation.ActionBan),
		huh.NewOption("AI prompt", moderation.ActionPrompt),
	}
}

func putModerationRule(group *moderation.Group, index int, id, matchType string, enabled bool, params json.RawMessage, actionType string) {
	rule := moderation.Rule{
		ID: id, Enabled: enabled,
		Match:  moderation.Match{Type: matchType, Params: params},
		Action: moderation.Action{Type: actionType},
	}
	if index >= 0 {
		old := group.Rules[index]
		if old.ID != "" {
			rule.ID = old.ID
		}
		if old.Action.Type == actionType {
			rule.Action.Params = old.Action.Params
		}
		group.Rules[index] = rule
		return
	}
	group.Rules = append(group.Rules, rule)
}
