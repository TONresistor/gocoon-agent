package tools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/sashabaranov/go-openai"
)

type Tool interface {
	Name() string
	Spec() openai.Tool
	Tags() []string
	Execute(ctx context.Context, args json.RawMessage) (string, error)
}

type Info struct {
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Tags        []string `json:"tags,omitempty"`
}

var ErrUnknownTool = errors.New("unknown tool")

type Registry struct {
	byName map[string]Tool
	order  []string
}

func NewRegistry() *Registry {
	return &Registry{byName: make(map[string]Tool)}
}

func (r *Registry) Register(t Tool) {
	name := t.Name()
	if _, ok := r.byName[name]; ok {
		panic(fmt.Sprintf("tools: duplicate registration: %q", name))
	}
	r.byName[name] = t
	r.order = append(r.order, name)
}

func (r *Registry) Empty() bool { return len(r.order) == 0 }

func (r *Registry) Len() int { return len(r.order) }

func (r *Registry) Names() []string {
	out := make([]string, len(r.order))
	copy(out, r.order)
	return out
}

func (r *Registry) Specs() []openai.Tool {
	specs := make([]openai.Tool, 0, len(r.order))
	for _, name := range r.order {
		specs = append(specs, r.byName[name].Spec())
	}
	return specs
}

func (r *Registry) SpecsByTag(tag string) []openai.Tool {
	if tag == "" {
		return r.Specs()
	}
	specs := make([]openai.Tool, 0, len(r.order))
	for _, name := range r.order {
		t := r.byName[name]
		for _, tg := range t.Tags() {
			if tg == tag {
				specs = append(specs, t.Spec())
				break
			}
		}
	}
	return specs
}

func (r *Registry) Infos() []Info {
	out := make([]Info, 0, len(r.order))
	for _, name := range r.order {
		t := r.byName[name]
		desc := ""
		if fn := t.Spec().Function; fn != nil {
			desc = fn.Description
		}
		out = append(out, Info{
			Name:        name,
			Description: desc,
			Tags:        t.Tags(),
		})
	}
	return out
}

func (r *Registry) Filtered(excludeTags []string) *Registry {
	excl := make(map[string]struct{}, len(excludeTags))
	for _, t := range excludeTags {
		excl[t] = struct{}{}
	}
	out := NewRegistry()
	for _, name := range r.order {
		t := r.byName[name]
		skip := false
		for _, tg := range t.Tags() {
			if _, bad := excl[tg]; bad {
				skip = true
				break
			}
		}
		if !skip {
			out.Register(t)
		}
	}
	return out
}

func (r *Registry) FilterByNames(allowed []string) {
	if len(allowed) == 0 {
		return
	}
	allow := make(map[string]struct{}, len(allowed))
	for _, n := range allowed {
		allow[n] = struct{}{}
	}
	kept := make([]string, 0, len(r.order))
	for _, name := range r.order {
		if _, ok := allow[name]; ok {
			kept = append(kept, name)
		} else {
			delete(r.byName, name)
		}
	}
	r.order = kept
}

func (r *Registry) Execute(ctx context.Context, name string, args json.RawMessage) (string, error) {
	t, ok := r.byName[name]
	if !ok {
		return "", fmt.Errorf("%w: %q", ErrUnknownTool, name)
	}
	return t.Execute(ctx, args)
}
