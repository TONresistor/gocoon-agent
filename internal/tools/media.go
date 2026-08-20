package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"path"
	"strings"

	"github.com/sashabaranov/go-openai"
)

type MediaDownloader interface {
	DownloadFile(ctx context.Context, fileID string) ([]byte, error)
}

type MediaStore interface {
	WriteMedia(path string, content []byte) error
}

type SaveMedia struct {
	dl    MediaDownloader
	store MediaStore
}

func NewSaveMedia(dl MediaDownloader, store MediaStore) *SaveMedia {
	return &SaveMedia{dl: dl, store: store}
}

func (SaveMedia) Name() string   { return "save_media" }
func (SaveMedia) Tags() []string { return []string{"workspace", "write"} }

func (SaveMedia) Spec() openai.Tool {
	return openai.Tool{
		Type: openai.ToolTypeFunction,
		Function: &openai.FunctionDefinition{
			Name:        "save_media",
			Description: "Save an image the user just sent (by its file_id, shown in the 'Attached image' note) into the agent's workspace under media/<name>, so it can be reused later (for example as a memecoin logo). Give a short filename like \"example.png\". Use workspace_list to see saved media.",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"file_id": map[string]any{"type": "string", "description": "The Telegram file_id of the attached image (from the 'Attached image' note)."},
					"name":    map[string]any{"type": "string", "description": "Short filename to store it as, e.g. \"example.png\". No folders."},
				},
				"required": []string{"file_id", "name"},
			},
		},
	}
}

func (t *SaveMedia) Execute(ctx context.Context, args json.RawMessage) (string, error) {
	var p struct {
		FileID string `json:"file_id"`
		Name   string `json:"name"`
	}
	if err := json.Unmarshal(args, &p); err != nil {
		return "", fmt.Errorf("save_media: invalid arguments: %w", err)
	}
	if strings.TrimSpace(p.FileID) == "" {
		return "", fmt.Errorf("save_media: `file_id` is required")
	}
	name := sanitizeMediaName(p.Name)
	if name == "" {
		return "", fmt.Errorf("save_media: `name` is required")
	}
	b, err := t.dl.DownloadFile(ctx, strings.TrimSpace(p.FileID))
	if err != nil {
		return "", fmt.Errorf("save_media: download: %w", err)
	}
	rel := "media/" + name
	if err := t.store.WriteMedia(rel, b); err != nil {
		return "", fmt.Errorf("save_media: %w", err)
	}
	out, _ := json.Marshal(map[string]any{
		"saved": true,
		"path":  rel,
		"bytes": len(b),
	})
	return string(out), nil
}

func sanitizeMediaName(raw string) string {
	n := path.Base(strings.TrimSpace(strings.ReplaceAll(raw, "\\", "/")))
	if n == "." || n == "/" || n == "" {
		return ""
	}
	if !strings.Contains(n, ".") {
		n += ".jpg"
	}
	return n
}
