package tools

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/TONresistor/gocoon-agent/internal/toolcontext"
	"github.com/sashabaranov/go-openai"
)

type ImageSender interface {
	SendPhotoBytes(context.Context, int64, []byte, string, string) error
	DownloadFile(context.Context, string) ([]byte, error)
	BeginGuestImage(context.Context, string) (string, error)
	CompleteGuestImage(context.Context, string, int64, []byte, string, string) error
	FailGuestImage(context.Context, string, string) error
}

type imageParams struct {
	Prompt       string `json:"prompt"`
	ChatID       string `json:"chat_id"`
	GuestQueryID string `json:"guest_query_id"`
	FromImage    string `json:"from_image"`
	AspectRatio  string `json:"aspect_ratio"`
	Caption      string `json:"caption"`
}

type GenerateImage struct {
	toolName string
	model    string
	label    string
	note     string
	baseURL  string
	apiKey   string
	sender   ImageSender
	client   *http.Client
}

func NewGenerateImageFlux(baseURL, apiKey, model string, sender ImageSender) *GenerateImage {
	return newGenerateImage("generate_image_flux", "FLUX", "fast general-purpose image generation", baseURL, apiKey, model, sender)
}

func NewGenerateImageNano(baseURL, apiKey, model string, sender ImageSender) *GenerateImage {
	return newGenerateImage("generate_image_nano", "Nano", "high-detail generation and image editing", baseURL, apiKey, model, sender)
}

func newGenerateImage(name, label, note, baseURL, apiKey, model string, sender ImageSender) *GenerateImage {
	return &GenerateImage{
		toolName: name, label: label, note: note, model: model,
		baseURL: strings.TrimRight(baseURL, "/"), apiKey: apiKey, sender: sender,
		client: &http.Client{Timeout: 180 * time.Second},
	}
}

func (g *GenerateImage) Name() string   { return g.toolName }
func (g *GenerateImage) Tags() []string { return []string{"media"} }

func (g *GenerateImage) Spec() openai.Tool {
	return openai.Tool{Type: openai.ToolTypeFunction, Function: &openai.FunctionDefinition{
		Name: g.toolName,
		Description: fmt.Sprintf(
			"Create or edit an image with %s (%s) and send it to the current Telegram conversation. "+
				"Use this whenever the user asks for an image or asks to edit, transform, restyle, or color a photo they attached. "+
				"Pass the attached file_id as from_image; do not ask the user to resend it or provide its file_id. "+
				"For a regular conversation pass chat_id. In guest mode pass guest_query_id instead and omit chat_id. "+
				"If the tool returns reply_complete=true, end with empty content.",
			g.label, g.note),
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"prompt":  map[string]any{"type": "string", "description": "Image prompt or editing instruction."},
				"chat_id": map[string]any{"type": "string", "description": "Regular conversations only. Current numeric Telegram chat_id. Omit in guest mode."},
				"guest_query_id": map[string]any{
					"type":        "string",
					"description": "Guest mode only. Current guest_query_id. Omit chat_id when this is set.",
				},
				"from_image":   map[string]any{"type": "string", "description": "Optional Telegram file_id of a reference image."},
				"aspect_ratio": map[string]any{"type": "string", "description": "Optional ratio such as 1:1, 16:9, or 9:16."},
				"caption":      map[string]any{"type": "string", "description": "Optional Telegram caption."},
			},
			"required": []string{"prompt"},
		},
	}}
}

func (g *GenerateImage) Execute(ctx context.Context, args json.RawMessage) (string, error) {
	var p imageParams
	if err := json.Unmarshal(args, &p); err != nil {
		return "", fmt.Errorf("%s: invalid arguments: %w", g.toolName, err)
	}
	if strings.TrimSpace(p.Prompt) == "" {
		return "", fmt.Errorf("%s: prompt is required", g.toolName)
	}
	perm, ok := toolcontext.PermissionFrom(ctx)
	if !ok {
		return "", fmt.Errorf("%s: missing caller authorization context", g.toolName)
	}
	destination, hasDestination := toolcontext.TelegramDestinationFrom(ctx)
	guestMode := hasDestination && destination.Bound && destination.IsGuest
	if guestMode {
		if destination.GuestQueryID == "" || destination.UserID == 0 {
			return "", fmt.Errorf("%s: incomplete guest destination", g.toolName)
		}
		if got := strings.TrimSpace(p.GuestQueryID); got != "" && got != destination.GuestQueryID {
			return "", fmt.Errorf("%s: guest_query_id does not match the current conversation", g.toolName)
		}
		if strings.TrimSpace(p.ChatID) != "" {
			return "", fmt.Errorf("%s: omit chat_id in guest mode", g.toolName)
		}
		inlineID, err := g.sender.BeginGuestImage(ctx, destination.GuestQueryID)
		if err != nil {
			return "", fmt.Errorf("%s: start guest reply: %w", g.toolName, err)
		}
		imageBytes, filename, err := g.generate(ctx, p)
		if err != nil {
			return g.failGuest(ctx, inlineID, err)
		}
		if err := g.sender.CompleteGuestImage(ctx, inlineID, destination.UserID, imageBytes, filename, p.Caption); err != nil {
			return g.failGuest(ctx, inlineID, err)
		}
		return `{"sent":true,"reply_complete":true}`, nil
	}

	if strings.TrimSpace(p.GuestQueryID) != "" {
		return "", fmt.Errorf("%s: guest_query_id is valid only in guest mode", g.toolName)
	}
	chatID, err := strconv.ParseInt(strings.TrimSpace(p.ChatID), 10, 64)
	if err != nil || chatID == 0 {
		return "", fmt.Errorf("%s: invalid chat_id", g.toolName)
	}
	if !perm.IsOwner {
		if !hasDestination || !destination.Bound {
			return "", fmt.Errorf("%s: non-owner call is not bound to a current conversation", g.toolName)
		}
		if chatID != destination.ChatID {
			return "", fmt.Errorf("%s: non-owner may target only the current conversation", g.toolName)
		}
	}
	imageBytes, filename, err := g.generate(ctx, p)
	if err != nil {
		return "", err
	}
	if err := g.sender.SendPhotoBytes(ctx, chatID, imageBytes, filename, p.Caption); err != nil {
		return "", fmt.Errorf("%s: Telegram upload: %w", g.toolName, err)
	}
	return `{"sent":true}`, nil
}

func (g *GenerateImage) generate(ctx context.Context, p imageParams) ([]byte, string, error) {
	payload := map[string]any{"model": g.model, "prompt": p.Prompt, "n": 1}
	if ratio := strings.TrimSpace(p.AspectRatio); ratio != "" {
		payload["aspect_ratio"] = ratio
	}
	if fileID := strings.TrimSpace(p.FromImage); fileID != "" {
		imageBytes, err := g.sender.DownloadFile(ctx, fileID)
		if err != nil {
			return nil, "", fmt.Errorf("%s: download reference: %w", g.toolName, err)
		}
		mime := http.DetectContentType(imageBytes)
		if !strings.HasPrefix(mime, "image/") {
			return nil, "", fmt.Errorf("%s: reference is not an image", g.toolName)
		}
		payload["input_references"] = []any{map[string]any{
			"type":      "image_url",
			"image_url": map[string]string{"url": "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(imageBytes)},
		}}
	}
	body, _ := json.Marshal(payload)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, g.baseURL+"/images", bytes.NewReader(body))
	if err != nil {
		return nil, "", err
	}
	req.Header.Set("Authorization", "Bearer "+g.apiKey)
	req.Header.Set("Content-Type", "application/json")
	resp, err := g.client.Do(req)
	if err != nil {
		return nil, "", fmt.Errorf("%s: OpenRouter: %w", g.toolName, err)
	}
	defer func() { _ = resp.Body.Close() }()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
	if resp.StatusCode/100 != 2 {
		return nil, "", fmt.Errorf("%s: OpenRouter HTTP %d: %s", g.toolName, resp.StatusCode, providerError(raw))
	}
	var out struct {
		Data []struct {
			Base64    string `json:"b64_json"`
			MediaType string `json:"media_type"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &out); err != nil || len(out.Data) == 0 || out.Data[0].Base64 == "" {
		return nil, "", fmt.Errorf("%s: OpenRouter returned no image", g.toolName)
	}
	imageBytes, err := base64.StdEncoding.DecodeString(out.Data[0].Base64)
	if err != nil {
		return nil, "", fmt.Errorf("%s: decode image: %w", g.toolName, err)
	}
	filename := "generated.png"
	if out.Data[0].MediaType == "image/jpeg" {
		filename = "generated.jpg"
	} else if out.Data[0].MediaType == "image/webp" {
		filename = "generated.webp"
	}
	return imageBytes, filename, nil
}

func (g *GenerateImage) failGuest(ctx context.Context, inlineID string, cause error) (string, error) {
	if err := g.sender.FailGuestImage(ctx, inlineID, "Image generation failed. Please try again."); err != nil {
		return "", fmt.Errorf("%s; guest error delivery failed: %v", cause, err)
	}
	return `{"sent":true,"reply_complete":true,"failed":true}`, nil
}

func providerError(body []byte) string {
	var envelope struct {
		Error struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if json.Unmarshal(body, &envelope) == nil && envelope.Error.Message != "" {
		return envelope.Error.Message
	}
	if s := strings.TrimSpace(string(body)); s != "" {
		return s
	}
	return "request failed"
}
