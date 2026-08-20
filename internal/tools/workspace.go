package tools

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/sashabaranov/go-openai"

	"github.com/TONresistor/gocoon-agent/internal/workspace"
)

type WorkspaceList struct{ s *workspace.Store }

func NewWorkspaceList(s *workspace.Store) *WorkspaceList { return &WorkspaceList{s: s} }

func (WorkspaceList) Name() string   { return "workspace_list" }
func (WorkspaceList) Tags() []string { return []string{"workspace"} }

func (WorkspaceList) Spec() openai.Tool {
	return openai.Tool{
		Type: openai.ToolTypeFunction,
		Function: &openai.FunctionDefinition{
			Name:        "workspace_list",
			Description: "List every file in the agent's persistent workspace (a sandbox directory only this agent can read or write). Returns paths relative to the workspace root, sorted. Hidden files starting with '.' are not listed.",
			Parameters: map[string]any{
				"type":       "object",
				"properties": map[string]any{},
			},
		},
	}
}

func (t *WorkspaceList) Execute(_ context.Context, _ json.RawMessage) (string, error) {
	files, err := t.s.List()
	if err != nil {
		return "", fmt.Errorf("workspace_list: %w", err)
	}
	out, _ := json.Marshal(map[string]any{"files": files})
	return string(out), nil
}

type WorkspaceRead struct{ s *workspace.Store }

func NewWorkspaceRead(s *workspace.Store) *WorkspaceRead { return &WorkspaceRead{s: s} }

func (WorkspaceRead) Name() string   { return "workspace_read" }
func (WorkspaceRead) Tags() []string { return []string{"workspace"} }

func (WorkspaceRead) Spec() openai.Tool {
	return openai.Tool{
		Type: openai.ToolTypeFunction,
		Function: &openai.FunctionDefinition{
			Name:        "workspace_read",
			Description: "Read a file from the agent's workspace. Path is relative to the workspace root (e.g. 'HEARTBEAT.md', 'notes/today.md'). Returns the file content as text. Errors clearly if the file does not exist.",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"path": map[string]any{
						"type":        "string",
						"description": "Relative path inside the workspace.",
					},
				},
				"required": []string{"path"},
			},
		},
	}
}

func (t *WorkspaceRead) Execute(_ context.Context, args json.RawMessage) (string, error) {
	var p struct {
		Path string `json:"path"`
	}
	if err := json.Unmarshal(args, &p); err != nil {
		return "", fmt.Errorf("workspace_read: invalid arguments: %w", err)
	}
	b, err := t.s.Read(p.Path)
	if err != nil {
		return "", fmt.Errorf("workspace_read: %w", err)
	}
	out, _ := json.Marshal(map[string]any{
		"path":    p.Path,
		"content": string(b),
		"bytes":   len(b),
	})
	return string(out), nil
}

type WorkspaceWrite struct{ s *workspace.Store }

func NewWorkspaceWrite(s *workspace.Store) *WorkspaceWrite { return &WorkspaceWrite{s: s} }

func (WorkspaceWrite) Name() string   { return "workspace_write" }
func (WorkspaceWrite) Tags() []string { return []string{"workspace", "write"} }

func (WorkspaceWrite) Spec() openai.Tool {
	return openai.Tool{
		Type: openai.ToolTypeFunction,
		Function: &openai.FunctionDefinition{
			Name:        "workspace_write",
			Description: "Write (or replace) a file in the agent's workspace. Path is relative to the workspace root. Creates parent directories as needed. Refuses content larger than 256 KB. Use for the heartbeat checklist, scratchpad notes, contact lists, or any persistent state the agent needs across ticks.",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"path": map[string]any{
						"type":        "string",
						"description": "Relative path inside the workspace.",
					},
					"content": map[string]any{
						"type":        "string",
						"description": "Full new file content. The previous content (if any) is overwritten.",
					},
				},
				"required": []string{"path", "content"},
			},
		},
	}
}

func (t *WorkspaceWrite) Execute(_ context.Context, args json.RawMessage) (string, error) {
	var p struct {
		Path    string `json:"path"`
		Content string `json:"content"`
	}
	if err := json.Unmarshal(args, &p); err != nil {
		return "", fmt.Errorf("workspace_write: invalid arguments: %w", err)
	}
	if err := t.s.Write(p.Path, []byte(p.Content)); err != nil {
		return "", fmt.Errorf("workspace_write: %w", err)
	}
	out, _ := json.Marshal(map[string]any{
		"path":  p.Path,
		"bytes": len(p.Content),
	})
	return string(out), nil
}
