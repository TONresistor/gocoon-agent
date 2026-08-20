package inference

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sort"
	"strings"
	"time"

	"github.com/sashabaranov/go-openai"

	"github.com/TONresistor/gocoon-agent/internal/toolcontext"
	"github.com/TONresistor/gocoon-agent/internal/tools"
	"github.com/TONresistor/gocoon-agent/internal/tools/permissions"
	"github.com/TONresistor/gocoon-agent/internal/turnstatus"
)

const MaxToolResultBytes = 8 * 1024

type AgentConfig struct {
	MaxIterations int
	Logger        *slog.Logger

	Permissions *permissions.Registry
}

type Agent struct {
	cli      *Client
	registry *tools.Registry
	cfg      AgentConfig
}

func NewAgent(cli *Client, reg *tools.Registry, cfg AgentConfig) *Agent {
	if cfg.MaxIterations <= 0 {
		cfg.MaxIterations = 8
	}
	if cfg.Logger == nil {
		cfg.Logger = slog.Default()
	}
	return &Agent{cli: cli, registry: reg, cfg: cfg}
}

func (a *Agent) RunOneShot(ctx context.Context, perm permissions.Context, system, userText string) (string, error) {
	return a.Run(ctx, perm, system, []Message{{Role: RoleUser, Content: userText}})
}

func (a *Agent) Run(ctx context.Context, perm permissions.Context, system string, history []Message) (string, error) {
	msgs := buildOpenAIMessages(system, history)

	if a.registry == nil || a.registry.Empty() {
		req := openai.ChatCompletionRequest{Messages: msgs}
		resp, err := a.cli.CreateChatCompletion(ctx, req)
		if err != nil {
			return "", err
		}
		if len(resp.Choices) == 0 {
			return "", errors.New("inference: no choices in response")
		}
		a.logUsage(0, resp.Usage)
		return resp.Choices[0].Message.Content, nil
	}

	specs := a.permittedSpecs(perm)
	if len(specs) == 0 {

		req := openai.ChatCompletionRequest{Messages: msgs}
		resp, err := a.cli.CreateChatCompletion(ctx, req)
		if err != nil {
			return "", err
		}
		if len(resp.Choices) == 0 {
			return "", errors.New("inference: no choices in response")
		}
		a.logUsage(0, resp.Usage)
		return resp.Choices[0].Message.Content, nil
	}
	seenSignatures := make(map[string]struct{})

	for iter := 1; iter <= a.cfg.MaxIterations; iter++ {
		req := openai.ChatCompletionRequest{
			Messages: msgs,
			Tools:    specs,
		}
		resp, err := a.cli.CreateChatCompletion(ctx, req)
		if err != nil {
			return "", err
		}
		if len(resp.Choices) == 0 {
			return "", errors.New("inference: no choices in response")
		}
		a.logUsage(iter, resp.Usage)
		choice := resp.Choices[0]
		assistantMsg := choice.Message

		if cleanContent, recovered := recoverInlineToolCalls(assistantMsg.Content); len(recovered) > 0 {
			a.cfg.Logger.Info("agent: recovered inline tool calls",
				"iter", iter, "count", len(recovered))
			assistantMsg.Content = cleanContent
			assistantMsg.ToolCalls = append(assistantMsg.ToolCalls, recovered...)
		}

		if len(assistantMsg.ToolCalls) == 0 {
			a.cfg.Logger.Info("agent: done", "iter", iter, "max", a.cfg.MaxIterations)
			return assistantMsg.Content, nil
		}

		msgs = append(msgs, openai.ChatCompletionMessage{
			Role:      openai.ChatMessageRoleAssistant,
			Content:   assistantMsg.Content,
			ToolCalls: assistantMsg.ToolCalls,
		})

		iterSigs := make([]string, 0, len(assistantMsg.ToolCalls))
		allDuplicates := true
		toolNames := make([]string, 0, len(assistantMsg.ToolCalls))
		for _, tc := range assistantMsg.ToolCalls {
			sig := toolCallSignature(tc)
			iterSigs = append(iterSigs, sig)
			toolNames = append(toolNames, tc.Function.Name)
			if _, seen := seenSignatures[sig]; !seen {
				allDuplicates = false
			}
		}
		a.cfg.Logger.Info("agent: tool round",
			"iter", iter, "max", a.cfg.MaxIterations, "tools", toolNames)

		turnstatus.Report(ctx, toolNames)

		if allDuplicates && len(seenSignatures) > 0 {
			a.cfg.Logger.Warn("agent: stall detected — every tool call repeats a prior one, breaking")
			return assistantMsg.Content, nil
		}

		for i, tc := range assistantMsg.ToolCalls {
			seenSignatures[iterSigs[i]] = struct{}{}
			started := time.Now()
			result := a.executeAuthorized(ctx, perm, tc)
			rawSize := len(result)
			result = truncateToolResult(result, MaxToolResultBytes)
			a.cfg.Logger.Info("agent: tool exec",
				"name", tc.Function.Name,
				"dur_ms", time.Since(started).Milliseconds(),
				"size", rawSize,
				"truncated", len(result) != rawSize,
			)
			msgs = append(msgs, openai.ChatCompletionMessage{
				Role:       openai.ChatMessageRoleTool,
				ToolCallID: tc.ID,
				Content:    result,
			})
		}
	}

	a.cfg.Logger.Warn("agent: max iterations reached", "max", a.cfg.MaxIterations)

	msgs = append(msgs, openai.ChatCompletionMessage{
		Role: openai.ChatMessageRoleUser,
		Content: "You have reached the tool-call limit for this turn. " +
			"Do not request any more tools. Answer now with the best result " +
			"you have so far, and if any part of the task is still unfinished, " +
			"tell the user clearly what is incomplete and that they can ask " +
			"you to continue.",
	})
	req := openai.ChatCompletionRequest{Messages: msgs}
	resp, err := a.cli.CreateChatCompletion(ctx, req)
	if err != nil {
		return "", err
	}
	if len(resp.Choices) == 0 {
		return "", errors.New("inference: no choices in response")
	}
	a.logUsage(a.cfg.MaxIterations+1, resp.Usage)
	return resp.Choices[0].Message.Content, nil
}

func (a *Agent) permittedSpecs(perm permissions.Context) []openai.Tool {
	if a.cfg.Permissions == nil {
		return a.registry.Specs()
	}
	all := a.registry.Specs()
	out := make([]openai.Tool, 0, len(all))
	for _, s := range all {
		if s.Function == nil {
			continue
		}
		if a.cfg.Permissions.Allows(s.Function.Name, perm) {
			out = append(out, s)
		}
	}
	return out
}

func (a *Agent) executeAuthorized(ctx context.Context, perm permissions.Context, tc openai.ToolCall) string {
	name := tc.Function.Name
	ctx = toolcontext.WithPermission(ctx, perm)
	if a.cfg.Permissions != nil {
		allow := a.cfg.Permissions.Allows(name, perm)
		a.cfg.Logger.Info("agent: tool permission",
			"name", name,
			"surface", perm.Surface.String(),
			"is_owner", perm.IsOwner,
			"is_people", perm.IsPeople,
			"allow", allow,
			"args_sha", toolCallSignature(tc),
		)
		if !allow {
			payload, _ := json.Marshal(map[string]any{
				"error": "tool not allowed in this context",
				"tool":  name,
			})
			return string(payload)
		}
	}
	return executeOne(ctx, a.registry, tc)
}

func (a *Agent) logUsage(iter int, u openai.Usage) {
	a.cfg.Logger.Info("agent: usage",
		"iter", iter,
		"prompt_tokens", u.PromptTokens,
		"completion_tokens", u.CompletionTokens,
		"total_tokens", u.TotalTokens,
	)
}

func truncateToolResult(s string, max int) string {
	if max <= 0 || len(s) <= max {
		return s
	}
	return s[:max] + `…(tool result truncated; ask for a narrower call if you need more)`
}

func executeOne(ctx context.Context, reg *tools.Registry, tc openai.ToolCall) string {
	out, err := reg.Execute(ctx, tc.Function.Name, json.RawMessage(tc.Function.Arguments))
	if err != nil {

		js, _ := json.Marshal(map[string]any{"error": err.Error()})
		return string(js)
	}
	return out
}

func toolCallSignature(tc openai.ToolCall) string {
	canon := canonicalJSON(tc.Function.Arguments)
	h := sha256.Sum256([]byte(canon))
	return tc.Function.Name + ":" + hex.EncodeToString(h[:8])
}

func canonicalJSON(s string) string {
	var v any
	if err := json.Unmarshal([]byte(s), &v); err != nil {
		return s
	}
	return canonString(v)
}

func canonString(v any) string {
	switch t := v.(type) {
	case map[string]any:
		keys := make([]string, 0, len(t))
		for k := range t {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		var b []byte
		b = append(b, '{')
		for i, k := range keys {
			if i > 0 {
				b = append(b, ',')
			}
			kj, _ := json.Marshal(k)
			b = append(b, kj...)
			b = append(b, ':')
			b = append(b, canonString(t[k])...)
		}
		b = append(b, '}')
		return string(b)
	case []any:
		var b []byte
		b = append(b, '[')
		for i, e := range t {
			if i > 0 {
				b = append(b, ',')
			}
			b = append(b, canonString(e)...)
		}
		b = append(b, ']')
		return string(b)
	default:
		j, _ := json.Marshal(t)
		return string(j)
	}
}

func buildOpenAIMessages(system string, history []Message) []openai.ChatCompletionMessage {
	msgs := make([]openai.ChatCompletionMessage, 0, len(history)+1)
	if system != "" {
		msgs = append(msgs, openai.ChatCompletionMessage{
			Role:    openai.ChatMessageRoleSystem,
			Content: system,
		})
	}
	for _, m := range history {
		msgs = append(msgs, openai.ChatCompletionMessage{
			Role:    string(m.Role),
			Content: m.Content,
		})
	}
	return msgs
}

var ErrAgentTimeout = fmt.Errorf("agent: timeout")

func recoverInlineToolCalls(content string) (string, []openai.ToolCall) {
	const openTag, closeTag = "<tool_call>", "</tool_call>"
	if !strings.Contains(content, openTag) {
		return content, nil
	}
	var calls []openai.ToolCall
	var clean strings.Builder
	rest := content
	for {
		start := strings.Index(rest, openTag)
		if start < 0 {
			clean.WriteString(rest)
			break
		}
		clean.WriteString(rest[:start])
		rest = rest[start+len(openTag):]
		end := strings.Index(rest, closeTag)
		if end < 0 {

			clean.WriteString(openTag)
			clean.WriteString(rest)
			break
		}
		block := strings.TrimSpace(rest[:end])
		rest = rest[end+len(closeTag):]
		var parsed struct {
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
		}
		if err := json.Unmarshal([]byte(block), &parsed); err != nil || strings.TrimSpace(parsed.Name) == "" {

			clean.WriteString(openTag)
			clean.WriteString(block)
			clean.WriteString(closeTag)
			continue
		}
		calls = append(calls, openai.ToolCall{
			ID:   fmt.Sprintf("rec_%d", len(calls)+1),
			Type: openai.ToolTypeFunction,
			Function: openai.FunctionCall{
				Name:      parsed.Name,
				Arguments: string(normalizeToolArgs(parsed.Arguments)),
			},
		})
	}
	return strings.TrimSpace(clean.String()), calls
}

func normalizeToolArgs(raw json.RawMessage) []byte {
	s := strings.TrimSpace(string(raw))
	if s == "" || s == "null" {
		return []byte("{}")
	}
	if len(s) > 1 && s[0] == '"' && s[len(s)-1] == '"' {
		var unwrapped string
		if err := json.Unmarshal(raw, &unwrapped); err == nil {
			return []byte(strings.TrimSpace(unwrapped))
		}
	}
	return []byte(s)
}
