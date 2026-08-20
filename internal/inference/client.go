package inference

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"syscall"
	"time"

	"github.com/sashabaranov/go-openai"
)

type Role string

const (
	RoleUser      Role = "user"
	RoleAssistant Role = "assistant"
	RoleSystem    Role = "system"
)

type Message struct {
	Role    Role
	Content string
}

type Config struct {
	BaseURL string
	Model   string
	Timeout time.Duration
	APIKey  string

	Retries503   int
	RetryWait503 time.Duration

	TempProvider func() float32
}

type Client struct {
	cfg Config
	cli *openai.Client
}

func New(cfg Config) *Client {
	if cfg.Timeout == 0 {

		cfg.Timeout = 2 * time.Minute
	}
	if cfg.APIKey == "" {
		cfg.APIKey = "ignored-by-gocoon"
	}
	if cfg.Retries503 == 0 {

		cfg.Retries503 = 4
	}
	if cfg.RetryWait503 == 0 {
		cfg.RetryWait503 = 5 * time.Second
	}
	c := openai.DefaultConfig(cfg.APIKey)
	c.BaseURL = cfg.BaseURL
	return &Client{cfg: cfg, cli: openai.NewClientWithConfig(c)}
}

func (c *Client) Chat(ctx context.Context, system string, history []Message) (string, error) {
	msgs := make([]openai.ChatCompletionMessage, 0, len(history)+1)
	if system != "" {
		msgs = append(msgs, openai.ChatCompletionMessage{Role: openai.ChatMessageRoleSystem, Content: system})
	}
	for _, m := range history {
		msgs = append(msgs, openai.ChatCompletionMessage{Role: string(m.Role), Content: m.Content})
	}

	cctx, cancel := context.WithTimeout(ctx, c.cfg.Timeout)
	defer cancel()

	req := openai.ChatCompletionRequest{Model: c.cfg.Model, Messages: msgs}
	c.applyQwenSampling(&req)

	var resp openai.ChatCompletionResponse
	var err error
	for attempt := 0; attempt <= c.cfg.Retries503; attempt++ {
		resp, err = c.cli.CreateChatCompletion(cctx, req)
		if err == nil {
			break
		}
		if !isRetryable(err) {
			break
		}

		if attempt == c.cfg.Retries503 {
			break
		}
		select {
		case <-cctx.Done():
			return "", fmt.Errorf("inference: %w", cctx.Err())
		case <-time.After(c.cfg.RetryWait503):
		}
	}
	if err != nil {
		return "", fmt.Errorf("inference: %w", err)
	}
	if len(resp.Choices) == 0 {
		return "", errors.New("inference: no choices in response")
	}
	return resp.Choices[0].Message.Content, nil
}

func (c *Client) CreateChatCompletion(ctx context.Context, req openai.ChatCompletionRequest) (openai.ChatCompletionResponse, error) {
	if req.Model == "" {
		req.Model = c.cfg.Model
	}
	c.applyQwenSampling(&req)
	cctx, cancel := context.WithTimeout(ctx, c.cfg.Timeout)
	defer cancel()
	var resp openai.ChatCompletionResponse
	var err error
	for attempt := 0; attempt <= c.cfg.Retries503; attempt++ {
		resp, err = c.cli.CreateChatCompletion(cctx, req)
		if err == nil {
			break
		}
		if !isRetryable(err) {
			break
		}
		if attempt == c.cfg.Retries503 {
			break
		}
		select {
		case <-cctx.Done():
			return openai.ChatCompletionResponse{}, fmt.Errorf("inference: %w", cctx.Err())
		case <-time.After(c.cfg.RetryWait503):
		}
	}
	if err != nil {
		return openai.ChatCompletionResponse{}, fmt.Errorf("inference: %w", err)
	}
	return resp, nil
}

func isRetryable(err error) bool {
	if err == nil {
		return false
	}

	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return false
	}
	var apiErr *openai.APIError
	if errors.As(err, &apiErr) && retryableStatus(apiErr.HTTPStatusCode) {
		return true
	}
	var reqErr *openai.RequestError
	if errors.As(err, &reqErr) && retryableStatus(reqErr.HTTPStatusCode) {
		return true
	}

	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) ||
		errors.Is(err, syscall.ECONNRESET) || errors.Is(err, syscall.ECONNREFUSED) {
		return true
	}
	return false
}

func retryableStatus(code int) bool {
	switch code {
	case http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
		return true
	}
	return false
}

func (c *Client) applyQwenSampling(req *openai.ChatCompletionRequest) {
	if req.Temperature == 0 {
		req.Temperature = 0.6
		if c.cfg.TempProvider != nil {
			if t := c.cfg.TempProvider(); t > 0 {
				req.Temperature = t
			}
		}
	}
	if req.TopP == 0 {
		req.TopP = 0.95
	}
}
