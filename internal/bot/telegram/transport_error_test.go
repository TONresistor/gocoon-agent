package telegram

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

type failingRoundTripper struct{}

func (failingRoundTripper) RoundTrip(*http.Request) (*http.Response, error) {
	return nil, errors.New("dial failed")
}

type getFileThenFailRoundTripper struct{ calls int }

func (t *getFileThenFailRoundTripper) RoundTrip(*http.Request) (*http.Response, error) {
	t.calls++
	if t.calls == 1 {
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     make(http.Header),
			Body:       io.NopCloser(strings.NewReader(`{"ok":true,"result":{"file_path":"photos/a.jpg"}}`)),
		}, nil
	}
	return nil, errors.New("download dial failed")
}

func TestTelegramTransportErrorsNeverExposeBotToken(t *testing.T) {
	const token = "123456789:VERY_SECRET_BOT_TOKEN"
	client := &http.Client{Transport: failingRoundTripper{}}
	p := NewPoller(token, nil, 0, "", nil, nil)
	p.httpClient = client
	a := &Adapter{token: token, poller: p}

	tests := []struct {
		name string
		call func() error
	}{
		{"callAPI", func() error { _, err := a.callAPI(context.Background(), "sendMessage", map[string]any{}); return err }},
		{"answerGuestQuery", func() error { _, err := p.answerGuestQuery(context.Background(), "q", "text", "", nil); return err }},
		{"getBusinessConnection", func() error { _, err := p.getBusinessConnection(context.Background(), "c"); return err }},
		{"answerPreCheckoutQuery", func() error { return p.answerPreCheckoutQuery(context.Background(), "q", true, "") }},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.call()
			if err == nil {
				t.Fatal("expected transport error")
			}
			if strings.Contains(err.Error(), token) {
				t.Fatalf("transport error leaked token: %v", err)
			}
		})
	}

	t.Run("DownloadFile", func(t *testing.T) {
		rt := &getFileThenFailRoundTripper{}
		p.httpClient = &http.Client{Transport: rt}
		_, err := a.DownloadFile(context.Background(), "file")
		if err == nil {
			t.Fatal("expected transport error")
		}
		if strings.Contains(err.Error(), token) {
			t.Fatalf("transport error leaked token: %v", err)
		}
	})
}
