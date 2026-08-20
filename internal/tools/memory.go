package tools

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/sashabaranov/go-openai"

	"github.com/TONresistor/gocoon-agent/internal/memory"
)

type MemoryStore interface {
	SetNote(ctx context.Context, key, value string, tags []string) error
	GetNote(ctx context.Context, key string) (memory.Note, bool, error)
	SearchNotes(ctx context.Context, query string, limit int) ([]memory.Note, error)
}

type MemorySet struct{ s MemoryStore }

func NewMemorySet(s MemoryStore) *MemorySet { return &MemorySet{s: s} }

func (MemorySet) Name() string   { return "memory_set" }
func (MemorySet) Tags() []string { return []string{"memory", "write"} }

func (MemorySet) Spec() openai.Tool {
	return openai.Tool{
		Type: openai.ToolTypeFunction,
		Function: &openai.FunctionDefinition{
			Name:        "memory_set",
			Description: "Save a fact you want to remember across conversations. Keys must be stable (e.g. 'admin_chat_id', 'user_alice_address'). Tags help recall — use a few short tags per entry (e.g. ['contacts', 'ton']). Re-saving the same key replaces the previous value.",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"key": map[string]any{
						"type":        "string",
						"description": "Stable identifier for this fact.",
					},
					"value": map[string]any{
						"type":        "string",
						"description": "The fact text. Plain text, any length up to ~32 KB.",
					},
					"tags": map[string]any{
						"type":        "array",
						"items":       map[string]any{"type": "string"},
						"description": "Optional short tags to help future search (lowercased and deduped).",
					},
				},
				"required": []string{"key", "value"},
			},
		},
	}
}

const memorySetMaxValueBytes = 64 * 1024

func (t *MemorySet) Execute(ctx context.Context, args json.RawMessage) (string, error) {
	var p struct {
		Key   string   `json:"key"`
		Value string   `json:"value"`
		Tags  []string `json:"tags"`
	}
	if err := json.Unmarshal(args, &p); err != nil {
		return "", fmt.Errorf("memory_set: invalid arguments: %w", err)
	}
	if len(p.Value) > memorySetMaxValueBytes {
		return "", fmt.Errorf("memory_set: value is %d bytes (cap is %d)", len(p.Value), memorySetMaxValueBytes)
	}
	if err := t.s.SetNote(ctx, p.Key, p.Value, p.Tags); err != nil {
		return "", fmt.Errorf("memory_set: %w", err)
	}
	out, _ := json.Marshal(map[string]any{
		"saved": true,
		"key":   p.Key,
	})
	return string(out), nil
}

type MemoryGet struct{ s MemoryStore }

func NewMemoryGet(s MemoryStore) *MemoryGet { return &MemoryGet{s: s} }

func (MemoryGet) Name() string   { return "memory_get" }
func (MemoryGet) Tags() []string { return []string{"memory"} }

func (MemoryGet) Spec() openai.Tool {
	return openai.Tool{
		Type: openai.ToolTypeFunction,
		Function: &openai.FunctionDefinition{
			Name:        "memory_get",
			Description: "Retrieve a previously saved fact by its exact key. Returns null when the key doesn't exist — use memory_search if you only know a topic, not the exact key.",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"key": map[string]any{
						"type":        "string",
						"description": "The exact key passed to memory_set previously.",
					},
				},
				"required": []string{"key"},
			},
		},
	}
}

func (t *MemoryGet) Execute(ctx context.Context, args json.RawMessage) (string, error) {
	var p struct {
		Key string `json:"key"`
	}
	if err := json.Unmarshal(args, &p); err != nil {
		return "", fmt.Errorf("memory_get: invalid arguments: %w", err)
	}
	n, ok, err := t.s.GetNote(ctx, p.Key)
	if err != nil {
		return "", fmt.Errorf("memory_get: %w", err)
	}
	if !ok {
		out, _ := json.Marshal(map[string]any{"key": p.Key, "found": false})
		return string(out), nil
	}
	out, _ := json.Marshal(map[string]any{
		"key":        n.Key,
		"value":      n.Value,
		"tags":       n.Tags,
		"updated_at": n.UpdatedAt.UTC().Format("2006-01-02T15:04:05Z"),
		"found":      true,
	})
	return string(out), nil
}

type MemorySearch struct{ s MemoryStore }

func NewMemorySearch(s MemoryStore) *MemorySearch { return &MemorySearch{s: s} }

func (MemorySearch) Name() string   { return "memory_search" }
func (MemorySearch) Tags() []string { return []string{"memory"} }

func (MemorySearch) Spec() openai.Tool {
	return openai.Tool{
		Type: openai.ToolTypeFunction,
		Function: &openai.FunctionDefinition{
			Name:        "memory_search",
			Description: "Search saved facts by substring (matches value, key, or whole-tag). Empty query returns the most recently updated entries. Use this to discover what you remember about a topic before asking the user.",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"query": map[string]any{
						"type":        "string",
						"description": "Substring to search for. Leave empty to list recent entries.",
					},
					"limit": map[string]any{
						"type":        "integer",
						"description": "Max results to return (default 10, max 50).",
					},
				},
			},
		},
	}
}

func (t *MemorySearch) Execute(ctx context.Context, args json.RawMessage) (string, error) {
	var p struct {
		Query string `json:"query"`
		Limit int    `json:"limit"`
	}
	if len(args) > 0 {
		_ = json.Unmarshal(args, &p)
	}
	if p.Limit > 50 {
		p.Limit = 50
	}
	notes, err := t.s.SearchNotes(ctx, p.Query, p.Limit)
	if err != nil {
		return "", fmt.Errorf("memory_search: %w", err)
	}
	type entry struct {
		Key       string   `json:"key"`
		Value     string   `json:"value"`
		Tags      []string `json:"tags,omitempty"`
		UpdatedAt string   `json:"updated_at"`
	}
	out := make([]entry, len(notes))
	for i, n := range notes {
		out[i] = entry{
			Key:       n.Key,
			Value:     n.Value,
			Tags:      n.Tags,
			UpdatedAt: n.UpdatedAt.UTC().Format("2006-01-02T15:04:05Z"),
		}
	}
	resp, _ := json.Marshal(map[string]any{
		"query":   p.Query,
		"matches": out,
	})
	return string(resp), nil
}
