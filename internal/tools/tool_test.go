package tools

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/sashabaranov/go-openai"
)

type fakeTool struct {
	name string
	out  string
	err  error
	tags []string
}

func (f fakeTool) Name() string   { return f.name }
func (f fakeTool) Tags() []string { return f.tags }
func (f fakeTool) Spec() openai.Tool {
	return openai.Tool{Type: openai.ToolTypeFunction, Function: &openai.FunctionDefinition{
		Name:        f.name,
		Description: "fake " + f.name,
	}}
}
func (f fakeTool) Execute(_ context.Context, _ json.RawMessage) (string, error) {
	return f.out, f.err
}

func TestRegistry_RegisterAndExecute(t *testing.T) {
	r := NewRegistry()
	if !r.Empty() {
		t.Fatal("new registry should be empty")
	}
	r.Register(fakeTool{name: "a", out: "A"})
	r.Register(fakeTool{name: "b", out: "B"})
	if r.Len() != 2 {
		t.Fatalf("len=%d, want 2", r.Len())
	}
	if got := r.Names(); got[0] != "a" || got[1] != "b" {
		t.Fatalf("names = %v, want [a b]", got)
	}
	got, err := r.Execute(context.Background(), "a", json.RawMessage(`{}`))
	if err != nil || got != "A" {
		t.Fatalf("execute a: got=%q err=%v", got, err)
	}
}

func TestRegistry_DuplicatePanics(t *testing.T) {
	r := NewRegistry()
	r.Register(fakeTool{name: "x"})
	defer func() {
		if recover() == nil {
			t.Fatal("expected panic on duplicate registration")
		}
	}()
	r.Register(fakeTool{name: "x"})
}

func TestRegistry_UnknownToolError(t *testing.T) {
	r := NewRegistry()
	r.Register(fakeTool{name: "real"})
	_, err := r.Execute(context.Background(), "ghost", json.RawMessage(`{}`))
	if !errors.Is(err, ErrUnknownTool) {
		t.Fatalf("expected ErrUnknownTool, got %v", err)
	}
}

func TestRegistry_SpecsByTag(t *testing.T) {
	r := NewRegistry()
	r.Register(fakeTool{name: "a", tags: []string{"web"}})
	r.Register(fakeTool{name: "b", tags: []string{"ton"}})
	r.Register(fakeTool{name: "c", tags: []string{"web", "ton"}})
	if got := r.SpecsByTag("web"); len(got) != 2 {
		t.Errorf("web tag: got %d, want 2", len(got))
	}
	if got := r.SpecsByTag("ton"); len(got) != 2 {
		t.Errorf("ton tag: got %d, want 2", len(got))
	}
	if got := r.SpecsByTag("missing"); len(got) != 0 {
		t.Errorf("missing tag: got %d, want 0", len(got))
	}
	if got := r.SpecsByTag(""); len(got) != 3 {
		t.Errorf("empty tag should return all, got %d", len(got))
	}
}

func TestRegistry_FilterByNames(t *testing.T) {
	r := NewRegistry()
	r.Register(fakeTool{name: "keep_a"})
	r.Register(fakeTool{name: "drop_b"})
	r.Register(fakeTool{name: "keep_c"})
	r.FilterByNames([]string{"keep_a", "keep_c"})
	got := r.Names()
	if len(got) != 2 || got[0] != "keep_a" || got[1] != "keep_c" {
		t.Errorf("FilterByNames result: %v", got)
	}

	r2 := NewRegistry()
	r2.Register(fakeTool{name: "x"})
	r2.FilterByNames(nil)
	if r2.Len() != 1 {
		t.Errorf("nil allowlist should keep all tools, got len=%d", r2.Len())
	}
}

func TestRegistry_Filtered(t *testing.T) {
	r := NewRegistry()
	r.Register(fakeTool{name: "safe_read", tags: []string{"web"}, out: "OK"})
	r.Register(fakeTool{name: "writer", tags: []string{"workspace", "write"}, out: "OK"})
	r.Register(fakeTool{name: "sender", tags: []string{"ton", "wallet", "write"}, out: "OK"})
	r.Register(fakeTool{name: "reader", tags: []string{"memory"}, out: "OK"})

	view := r.Filtered([]string{"write", "ton", "wallet"})
	if view.Len() != 2 {
		t.Fatalf("Filtered len = %d, want 2", view.Len())
	}
	names := view.Names()
	if names[0] != "safe_read" || names[1] != "reader" {
		t.Errorf("Filtered names = %v, want [safe_read reader]", names)
	}

	if _, err := view.Execute(context.Background(), "writer", json.RawMessage(`{}`)); !errors.Is(err, ErrUnknownTool) {
		t.Errorf("excluded tool should not be executable, got err=%v", err)
	}

	if r.Len() != 4 {
		t.Errorf("parent registry was mutated: len=%d", r.Len())
	}

	if r.Filtered(nil).Len() != 4 {
		t.Errorf("nil excludeTags should keep everything")
	}
}

func TestRegistry_Infos(t *testing.T) {
	r := NewRegistry()
	r.Register(fakeTool{name: "a", tags: []string{"x"}})
	infos := r.Infos()
	if len(infos) != 1 {
		t.Fatalf("len=%d, want 1", len(infos))
	}
	if infos[0].Name != "a" || infos[0].Description != "fake a" {
		t.Errorf("info mismatch: %+v", infos[0])
	}
	if len(infos[0].Tags) != 1 || infos[0].Tags[0] != "x" {
		t.Errorf("tags mismatch: %+v", infos[0].Tags)
	}
}

func TestWebToolsHaveExpectedShape(t *testing.T) {
	r := NewRegistry()
	r.Register(NewWebSearch("k"))
	r.Register(NewWebFetch("k"))
	specs := r.Specs()
	if len(specs) != 2 {
		t.Fatalf("expected 2 specs, got %d", len(specs))
	}
	for _, s := range specs {
		if s.Type != openai.ToolTypeFunction {
			t.Errorf("spec %s has wrong type %v", s.Function.Name, s.Type)
		}
		if s.Function.Name == "" || s.Function.Description == "" {
			t.Errorf("spec missing name/description: %+v", s.Function)
		}
		if s.Function.Parameters == nil {
			t.Errorf("spec %s has nil parameters", s.Function.Name)
		}
	}
}
