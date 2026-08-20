package moderation

import (
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"time"
)

func compileMatch(m Match) (func(Message, evalState) bool, error) {
	switch m.Type {
	case MatchKeyword:
		return compileKeyword(m.Params)
	case MatchLink:
		return compileLink(m.Params)
	case MatchMedia:
		return compileMedia(m.Params)
	case MatchForward:
		return func(msg Message, _ evalState) bool { return msg.IsForward }, nil
	case MatchMentionFlood:
		return compileMentionFlood(m.Params)
	case MatchLength:
		return compileLength(m.Params)
	case MatchFlood:
		return compileFlood(m.Params)
	case MatchRepeat:
		return compileRepeat(m.Params)
	default:
		return nil, fmt.Errorf("unknown match type %q", m.Type)
	}
}

func compileKeyword(raw json.RawMessage) (func(Message, evalState) bool, error) {
	var p keywordParams
	if err := json.Unmarshal(raw, &p); err != nil {
		return nil, err
	}
	if len(p.Words) == 0 {
		return nil, fmt.Errorf("keyword: no words")
	}
	if p.Regex {
		res := make([]*regexp.Regexp, 0, len(p.Words))
		for _, w := range p.Words {
			pat := w
			if !p.CaseSensitive {
				pat = "(?i)" + pat
			}
			re, err := regexp.Compile(pat)
			if err != nil {
				return nil, fmt.Errorf("keyword regex %q: %w", w, err)
			}
			res = append(res, re)
		}
		return func(msg Message, _ evalState) bool {
			for _, re := range res {
				if re.MatchString(msg.Text) {
					return true
				}
			}
			return false
		}, nil
	}

	words := make([]string, len(p.Words))
	for i, w := range p.Words {
		if p.CaseSensitive {
			words[i] = w
		} else {
			words[i] = strings.ToLower(w)
		}
	}
	cs := p.CaseSensitive
	return func(msg Message, _ evalState) bool {
		hay := msg.Text
		if !cs {
			hay = strings.ToLower(hay)
		}
		for _, w := range words {
			if w != "" && strings.Contains(hay, w) {
				return true
			}
		}
		return false
	}, nil
}

func compileLink(raw json.RawMessage) (func(Message, evalState) bool, error) {
	var p linkParams
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &p); err != nil {
			return nil, err
		}
	}
	block := map[string]bool{}
	for _, d := range p.BlockDomains {
		block[normalizeHost(d)] = true
	}
	allow := map[string]bool{}
	for _, d := range p.AllowDomains {
		allow[normalizeHost(d)] = true
	}
	blockAll := p.BlockAll
	blockInvites := p.BlockInvites

	if !blockAll && !blockInvites && len(block) == 0 && len(allow) == 0 {
		blockAll = true
	}
	return func(msg Message, _ evalState) bool {
		for _, u := range collectURLs(msg) {
			host := hostOf(u)
			if host == "" {
				continue
			}
			if blockInvites && isTelegramInvite(u, host) {
				return true
			}
			if block[host] {
				return true
			}
			if len(allow) > 0 {

				if !allow[host] {
					return true
				}
				continue
			}
			if blockAll {
				return true
			}
		}
		return false
	}, nil
}

func collectURLs(msg Message) []string {
	out := make([]string, 0, len(msg.URLs)+2)
	out = append(out, msg.URLs...)
	out = append(out, extractTextURLs(msg.Text)...)
	return out
}

var urlInTextRe = regexp.MustCompile(`(?i)(?:https?://[^\s]+|(?:[a-z0-9](?:[a-z0-9-]*[a-z0-9])?\.)+[a-z]{2,}(?::\d+)?/[^\s]*)`)

func extractTextURLs(text string) []string {
	if text == "" {
		return nil
	}
	return urlInTextRe.FindAllString(text, -1)
}

func compileMedia(raw json.RawMessage) (func(Message, evalState) bool, error) {
	var p mediaParams
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &p); err != nil {
			return nil, err
		}
	}
	if len(p.Types) == 0 {

		return func(msg Message, _ evalState) bool { return msg.Media != "" }, nil
	}
	want := map[string]bool{}
	for _, t := range p.Types {
		want[strings.ToLower(strings.TrimSpace(t))] = true
	}
	return func(msg Message, _ evalState) bool {
		return msg.Media != "" && want[msg.Media]
	}, nil
}

func compileMentionFlood(raw json.RawMessage) (func(Message, evalState) bool, error) {
	var p mentionFloodParams
	if err := json.Unmarshal(raw, &p); err != nil {
		return nil, err
	}
	if p.Max <= 0 {
		return nil, fmt.Errorf("mention_flood: max must be > 0")
	}
	max := p.Max
	return func(msg Message, _ evalState) bool { return msg.MentionCount > max }, nil
}

func compileLength(raw json.RawMessage) (func(Message, evalState) bool, error) {
	var p lengthParams
	if err := json.Unmarshal(raw, &p); err != nil {
		return nil, err
	}
	if p.MaxChars <= 0 {
		return nil, fmt.Errorf("length: max_chars must be > 0")
	}
	max := p.MaxChars
	return func(msg Message, _ evalState) bool { return len([]rune(msg.Text)) > max }, nil
}

func compileFlood(raw json.RawMessage) (func(Message, evalState) bool, error) {
	var p floodParams
	if err := json.Unmarshal(raw, &p); err != nil {
		return nil, err
	}
	if p.MaxMsgs <= 0 || p.PerSeconds <= 0 {
		return nil, fmt.Errorf("flood: max_msgs and per_seconds must be > 0")
	}
	window := time.Duration(p.PerSeconds) * time.Second
	max := p.MaxMsgs
	return func(msg Message, st evalState) bool {
		cutoff := msg.Now.Add(-window)
		n := 0
		for _, ts := range st.windowTimes {
			if !ts.Before(cutoff) {
				n++
			}
		}
		return n >= max
	}, nil
}

func compileRepeat(raw json.RawMessage) (func(Message, evalState) bool, error) {
	var p repeatParams
	if err := json.Unmarshal(raw, &p); err != nil {
		return nil, err
	}
	if p.Count <= 1 {
		return nil, fmt.Errorf("repeat: count must be > 1")
	}
	count := p.Count
	return func(_ Message, st evalState) bool { return st.sameTextRun >= count }, nil
}

func hostOf(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	if !strings.Contains(s, "://") {
		s = "http://" + s
	}
	u, err := url.Parse(s)
	if err != nil {
		return ""
	}
	return normalizeHost(u.Host)
}

func normalizeHost(h string) string {
	h = strings.ToLower(strings.TrimSpace(h))
	if i := strings.IndexByte(h, ':'); i >= 0 {
		h = h[:i]
	}
	return strings.TrimPrefix(h, "www.")
}

func isTelegramInvite(raw, host string) bool {
	if host != "t.me" && host != "telegram.me" && host != "telegram.dog" {
		return false
	}
	low := strings.ToLower(raw)
	return strings.Contains(low, "t.me/+") ||
		strings.Contains(low, "telegram.me/+") ||
		strings.Contains(low, "/joinchat/")
}
