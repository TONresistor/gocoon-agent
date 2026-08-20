package inference

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/sashabaranov/go-openai"
	"github.com/stretchr/testify/require"

	"github.com/TONresistor/gocoon-agent/internal/tools"
	"github.com/TONresistor/gocoon-agent/internal/tools/permissions"
)

var testPerm = permissions.Context{Surface: permissions.WhereDM, IsOwner: true}

type stubTool struct {
	name string
	out  string
}

func (s stubTool) Name() string   { return s.name }
func (s stubTool) Tags() []string { return nil }
func (s stubTool) Spec() openai.Tool {
	return openai.Tool{Type: openai.ToolTypeFunction, Function: &openai.FunctionDefinition{Name: s.name}}
}
func (s stubTool) Execute(_ context.Context, _ json.RawMessage) (string, error) {
	return s.out, nil
}

func TestTruncateToolResult(t *testing.T) {
	if got := truncateToolResult("short", 100); got != "short" {
		t.Errorf("short string should pass through, got %q", got)
	}
	in := strings.Repeat("x", 100)
	got := truncateToolResult(in, 10)
	if len(got) <= 10 {
		t.Errorf("truncated length must be > max because of suffix, got %d", len(got))
	}
	if !strings.HasPrefix(got, "xxxxxxxxxx") || !strings.Contains(got, "truncated") {
		t.Errorf("unexpected truncation: %q", got)
	}
}

type scriptedServer struct {
	*httptest.Server
	responses []openai.ChatCompletionResponse
	idx       int
	requests  []openai.ChatCompletionRequest
}

func newScriptedServer(t *testing.T, responses []openai.ChatCompletionResponse) *scriptedServer {
	t.Helper()
	s := &scriptedServer{responses: responses}
	mux := http.NewServeMux()
	mux.HandleFunc("/chat/completions", func(w http.ResponseWriter, r *http.Request) {
		body, _ := readAll(r)
		var req openai.ChatCompletionRequest
		_ = json.Unmarshal(body, &req)
		s.requests = append(s.requests, req)
		if s.idx >= len(s.responses) {
			http.Error(w, "no more scripted responses", http.StatusInternalServerError)
			return
		}
		resp := s.responses[s.idx]
		s.idx++
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(resp)
	})
	s.Server = httptest.NewServer(mux)
	return s
}

func readAll(r *http.Request) ([]byte, error) {
	defer func() { _ = r.Body.Close() }()
	buf := make([]byte, 0, 1024)
	tmp := make([]byte, 1024)
	for {
		n, err := r.Body.Read(tmp)
		if n > 0 {
			buf = append(buf, tmp[:n]...)
		}
		if err != nil {
			return buf, nil
		}
	}
}

func newClientFor(s *scriptedServer) *Client {
	return New(Config{
		BaseURL:    s.URL,
		Model:      "test-model",
		Retries503: 0,
	})
}

func TestAgent_NoToolsFallsThroughToSingleChat(t *testing.T) {
	srv := newScriptedServer(t, []openai.ChatCompletionResponse{
		{Choices: []openai.ChatCompletionChoice{{Message: openai.ChatCompletionMessage{Role: "assistant", Content: "hello"}}}},
	})
	defer srv.Close()
	a := NewAgent(newClientFor(srv), tools.NewRegistry(), AgentConfig{})
	out, err := a.Run(context.Background(), testPerm, "sys", []Message{{Role: RoleUser, Content: "hi"}})
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	if out != "hello" {
		t.Errorf("got %q, want hello", out)
	}
	if len(srv.requests) != 1 {
		t.Errorf("expected 1 request, got %d", len(srv.requests))
	}
	if len(srv.requests[0].Tools) != 0 {
		t.Errorf("no-tools registry should not advertise tools")
	}
}

func TestAgent_DirectAnswerNoToolCalls(t *testing.T) {
	srv := newScriptedServer(t, []openai.ChatCompletionResponse{
		{Choices: []openai.ChatCompletionChoice{{Message: openai.ChatCompletionMessage{Role: "assistant", Content: "42"}}}},
	})
	defer srv.Close()
	r := tools.NewRegistry()
	r.Register(stubTool{name: "datetime_now", out: `{"time":"2026-01-01T00:00:00Z"}`})
	a := NewAgent(newClientFor(srv), r, AgentConfig{})
	out, err := a.Run(context.Background(), testPerm, "", []Message{{Role: RoleUser, Content: "what's 6*7?"}})
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	if out != "42" {
		t.Errorf("got %q, want 42", out)
	}
	if len(srv.requests[0].Tools) == 0 {
		t.Errorf("registry has tools — must be advertised")
	}
}

func TestAgent_OneToolCallThenAnswer(t *testing.T) {
	srv := newScriptedServer(t, []openai.ChatCompletionResponse{
		{Choices: []openai.ChatCompletionChoice{{Message: openai.ChatCompletionMessage{
			Role: "assistant",
			ToolCalls: []openai.ToolCall{{
				ID:   "call_1",
				Type: openai.ToolTypeFunction,
				Function: openai.FunctionCall{
					Name:      "datetime_now",
					Arguments: `{"timezone":"UTC"}`,
				},
			}},
		}}}},
		{Choices: []openai.ChatCompletionChoice{{Message: openai.ChatCompletionMessage{
			Role:    "assistant",
			Content: "It's currently UTC.",
		}}}},
	})
	defer srv.Close()
	r := tools.NewRegistry()
	r.Register(stubTool{name: "datetime_now", out: `{"time":"2026-01-01T00:00:00Z"}`})
	a := NewAgent(newClientFor(srv), r, AgentConfig{})
	out, err := a.Run(context.Background(), testPerm, "", []Message{{Role: RoleUser, Content: "what time?"}})
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	if !strings.Contains(out, "UTC") {
		t.Errorf("final reply unexpected: %q", out)
	}
	if len(srv.requests) != 2 {
		t.Errorf("expected 2 requests, got %d", len(srv.requests))
	}

	last := srv.requests[1].Messages[len(srv.requests[1].Messages)-1]
	if last.Role != "tool" {
		t.Errorf("last msg role = %q, want tool", last.Role)
	}
	if last.ToolCallID != "call_1" {
		t.Errorf("ToolCallID = %q, want call_1", last.ToolCallID)
	}
}

func TestAgent_StallDetectionBreaksOnRepeatedSignature(t *testing.T) {
	makeCall := func() openai.ChatCompletionResponse {
		return openai.ChatCompletionResponse{Choices: []openai.ChatCompletionChoice{{Message: openai.ChatCompletionMessage{
			Role: "assistant",
			ToolCalls: []openai.ToolCall{{
				ID:       "call_x",
				Type:     openai.ToolTypeFunction,
				Function: openai.FunctionCall{Name: "datetime_now", Arguments: `{"timezone":"UTC"}`},
			}},
			Content: "hmm",
		}}}}
	}
	srv := newScriptedServer(t, []openai.ChatCompletionResponse{makeCall(), makeCall(), makeCall(), makeCall()})
	defer srv.Close()
	r := tools.NewRegistry()
	r.Register(stubTool{name: "datetime_now", out: `{"time":"2026-01-01T00:00:00Z"}`})
	a := NewAgent(newClientFor(srv), r, AgentConfig{MaxIterations: 5})
	out, err := a.Run(context.Background(), testPerm, "", []Message{{Role: RoleUser, Content: "stall?"}})
	if err != nil {
		t.Fatalf("err: %v", err)
	}

	if len(srv.requests) > 2 {
		t.Errorf("stall detection should have broken after 2 iterations; got %d", len(srv.requests))
	}
	if !strings.Contains(out, "hmm") {
		t.Errorf("expected fallback content, got %q", out)
	}
}

func TestAgent_UnknownToolErrorBecomesToolResult(t *testing.T) {
	srv := newScriptedServer(t, []openai.ChatCompletionResponse{
		{Choices: []openai.ChatCompletionChoice{{Message: openai.ChatCompletionMessage{
			Role: "assistant",
			ToolCalls: []openai.ToolCall{{
				ID:       "call_1",
				Type:     openai.ToolTypeFunction,
				Function: openai.FunctionCall{Name: "ghost_tool", Arguments: `{}`},
			}},
		}}}},
		{Choices: []openai.ChatCompletionChoice{{Message: openai.ChatCompletionMessage{
			Role: "assistant", Content: "I'll try a different approach.",
		}}}},
	})
	defer srv.Close()
	r := tools.NewRegistry()
	r.Register(stubTool{name: "datetime_now", out: `{"time":"2026-01-01T00:00:00Z"}`})
	a := NewAgent(newClientFor(srv), r, AgentConfig{})
	out, err := a.Run(context.Background(), testPerm, "", []Message{{Role: RoleUser, Content: "go"}})
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	if !strings.Contains(out, "different approach") {
		t.Errorf("unexpected reply: %q", out)
	}

	last := srv.requests[1].Messages[len(srv.requests[1].Messages)-1]
	if last.Role != "tool" || !strings.Contains(last.Content, "unknown tool") {
		t.Errorf("unexpected tool result message: %+v", last)
	}
}

func buildPermsFor(t *testing.T, allowed map[string]permissions.Permission) *permissions.Registry {
	t.Helper()
	r := permissions.NewFromDefaults()
	for name := range permissions.Defaults {
		if p, ok := allowed[name]; ok {
			require.NoError(t, r.Set(name, p))
		} else {
			p := permissions.Defaults[name]
			p.Enabled = false
			require.NoError(t, r.Set(name, p))
		}
	}
	return r
}

func TestAgent_PermissionsFilterSpecsBeforeCompletion(t *testing.T) {
	srv := newScriptedServer(t, []openai.ChatCompletionResponse{
		{Choices: []openai.ChatCompletionChoice{{Message: openai.ChatCompletionMessage{
			Role: "assistant", Content: "answer with no tool calls",
		}}}},
	})
	defer srv.Close()
	r := tools.NewRegistry()

	r.Register(stubTool{name: "memory_get", out: "x"})
	r.Register(stubTool{name: "ton_send", out: "x"})

	perms := buildPermsFor(t, map[string]permissions.Permission{
		"memory_get": {Enabled: true, Admin: permissions.WhereAll, Anyone: permissions.WhereAll},
	})
	a := NewAgent(newClientFor(srv), r, AgentConfig{Permissions: perms})
	_, err := a.Run(context.Background(), testPerm, "", []Message{{Role: RoleUser, Content: "x"}})
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	if len(srv.requests) != 1 {
		t.Fatalf("expected 1 request, got %d", len(srv.requests))
	}
	req := srv.requests[0]
	if len(req.Tools) != 1 {
		t.Fatalf("expected exactly 1 tool spec advertised, got %d", len(req.Tools))
	}
	if req.Tools[0].Function == nil || req.Tools[0].Function.Name != "memory_get" {
		t.Errorf("expected memory_get to be the only advertised tool, got %+v", req.Tools[0].Function)
	}
}

func TestAgent_PermissionsDeniedExecuteReportsErrorToModel(t *testing.T) {

	srv := newScriptedServer(t, []openai.ChatCompletionResponse{
		{Choices: []openai.ChatCompletionChoice{{Message: openai.ChatCompletionMessage{
			Role: "assistant",
			ToolCalls: []openai.ToolCall{{
				ID:       "call_1",
				Type:     openai.ToolTypeFunction,
				Function: openai.FunctionCall{Name: "ton_send", Arguments: `{}`},
			}},
		}}}},
		{Choices: []openai.ChatCompletionChoice{{Message: openai.ChatCompletionMessage{
			Role: "assistant", Content: "OK, I'll back off.",
		}}}},
	})
	defer srv.Close()
	r := tools.NewRegistry()

	r.Register(stubTool{name: "web_search", out: "x"})
	r.Register(stubTool{name: "ton_send", out: "should-never-execute"})

	perms := permissions.NewFromDefaults()
	a := NewAgent(newClientFor(srv), r, AgentConfig{Permissions: perms})
	guestPerm := permissions.Context{Surface: permissions.WhereGroup, IsOwner: false}
	out, err := a.Run(context.Background(), guestPerm, "", []Message{{Role: RoleUser, Content: "send"}})
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	if !strings.Contains(out, "back off") {
		t.Errorf("expected fallback reply, got %q", out)
	}
	last := srv.requests[1].Messages[len(srv.requests[1].Messages)-1]
	if last.Role != "tool" {
		t.Fatalf("last msg role = %q, want tool", last.Role)
	}
	if !strings.Contains(last.Content, "not allowed") {
		t.Errorf("tool result should explain the denial, got %s", last.Content)
	}
}

func TestAgent_PermissionsEmptyAllowlistFallsToSingleChat(t *testing.T) {
	srv := newScriptedServer(t, []openai.ChatCompletionResponse{
		{Choices: []openai.ChatCompletionChoice{{Message: openai.ChatCompletionMessage{
			Role: "assistant", Content: "no tools available",
		}}}},
	})
	defer srv.Close()
	r := tools.NewRegistry()
	r.Register(stubTool{name: "memory_get", out: ""})

	perms := buildPermsFor(t, nil)
	a := NewAgent(newClientFor(srv), r, AgentConfig{Permissions: perms})
	out, err := a.Run(context.Background(), testPerm, "", []Message{{Role: RoleUser, Content: "x"}})
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	if !strings.Contains(out, "no tools") {
		t.Errorf("expected single-chat reply, got %q", out)
	}
	if len(srv.requests) != 1 || len(srv.requests[0].Tools) != 0 {
		t.Errorf("expected 1 request with 0 tools, got %d requests / %d tools",
			len(srv.requests), len(srv.requests[0].Tools))
	}
}

func TestAgent_RecoversTextualToolCallEnvelope(t *testing.T) {

	textualCall := `<tool_call>` + "\n" +
		`{"name":"datetime_now","arguments":{"timezone":"UTC"}}` + "\n" +
		`</tool_call>`
	srv := newScriptedServer(t, []openai.ChatCompletionResponse{
		{Choices: []openai.ChatCompletionChoice{{Message: openai.ChatCompletionMessage{
			Role:    "assistant",
			Content: textualCall,
		}}}},
		{Choices: []openai.ChatCompletionChoice{{Message: openai.ChatCompletionMessage{
			Role:    "assistant",
			Content: "It's currently UTC.",
		}}}},
	})
	defer srv.Close()
	r := tools.NewRegistry()
	r.Register(stubTool{name: "datetime_now", out: `{"time":"2026-01-01T00:00:00Z"}`})
	a := NewAgent(newClientFor(srv), r, AgentConfig{})

	out, err := a.Run(context.Background(), testPerm, "", []Message{{Role: RoleUser, Content: "what time?"}})
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	if !strings.Contains(out, "UTC") {
		t.Errorf("expected loop to continue past the textual envelope, got final reply: %q", out)
	}
	if strings.Contains(out, "<tool_call>") {
		t.Errorf("textual envelope must be stripped, got: %q", out)
	}
	if len(srv.requests) != 2 {
		t.Fatalf("expected 2 round-trips (textual call recovered, then continuation), got %d", len(srv.requests))
	}

	last := srv.requests[1].Messages[len(srv.requests[1].Messages)-1]
	if last.Role != "tool" {
		t.Errorf("last msg role = %q, want tool — tool result wasn't fed back", last.Role)
	}
}

func TestRecoverInlineToolCalls_Basic(t *testing.T) {
	content := `Sure, calling now.
<tool_call>
{"name":"web_search","arguments":{"q":"ton wallet"}}
</tool_call>`
	clean, calls := recoverInlineToolCalls(content)
	if len(calls) != 1 {
		t.Fatalf("expected 1 call, got %d", len(calls))
	}
	if calls[0].Function.Name != "web_search" {
		t.Errorf("name = %q, want web_search", calls[0].Function.Name)
	}
	if !strings.Contains(calls[0].Function.Arguments, `"q":"ton wallet"`) {
		t.Errorf("args = %q", calls[0].Function.Arguments)
	}
	if strings.Contains(clean, "<tool_call>") || strings.Contains(clean, "web_search") {
		t.Errorf("clean content should not retain the envelope, got: %q", clean)
	}
	if !strings.Contains(clean, "Sure, calling now") {
		t.Errorf("clean content should preserve surrounding prose, got: %q", clean)
	}
}

func TestRecoverInlineToolCalls_MultipleAndStringArgs(t *testing.T) {

	content := `<tool_call>{"name":"a","arguments":{"x":1}}</tool_call>` +
		`<tool_call>{"name":"b","arguments":"{\"y\":2}"}</tool_call>`
	clean, calls := recoverInlineToolCalls(content)
	if len(calls) != 2 {
		t.Fatalf("expected 2 calls, got %d", len(calls))
	}
	if calls[0].Function.Arguments != `{"x":1}` {
		t.Errorf("call[0].args = %q", calls[0].Function.Arguments)
	}
	if calls[1].Function.Arguments != `{"y":2}` {
		t.Errorf("call[1].args should be unwrapped from string, got %q", calls[1].Function.Arguments)
	}
	if calls[0].ID == calls[1].ID || calls[0].ID == "" {
		t.Errorf("recovered calls need unique non-empty IDs, got %q / %q", calls[0].ID, calls[1].ID)
	}
	if clean != "" {
		t.Errorf("two adjacent envelopes should leave empty clean content, got %q", clean)
	}
}

func TestRecoverInlineToolCalls_NoEnvelopeIsNoop(t *testing.T) {
	clean, calls := recoverInlineToolCalls("just a normal reply")
	if len(calls) != 0 {
		t.Errorf("expected zero recovered calls, got %d", len(calls))
	}
	if clean != "just a normal reply" {
		t.Errorf("content must pass through unchanged, got %q", clean)
	}
}

func TestRecoverInlineToolCalls_MalformedEnvelopeLeaksBack(t *testing.T) {

	content := `<tool_call>not json</tool_call>`
	clean, calls := recoverInlineToolCalls(content)
	if len(calls) != 0 {
		t.Errorf("malformed envelope must produce zero calls, got %d", len(calls))
	}
	if !strings.Contains(clean, "<tool_call>") || !strings.Contains(clean, "not json") {
		t.Errorf("malformed envelope must leak back into content, got %q", clean)
	}
}

func TestCanonicalJSONSortsKeys(t *testing.T) {
	a := canonicalJSON(`{"b":2,"a":1}`)
	b := canonicalJSON(`{"a":1,"b":2}`)
	if a != b {
		t.Errorf("canonical JSON should be order-independent: %q vs %q", a, b)
	}
}
