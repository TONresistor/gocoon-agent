package cli

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
)

type failingTelegramProbeTransport struct{}

func (failingTelegramProbeTransport) RoundTrip(*http.Request) (*http.Response, error) {
	return nil, errors.New("dial failed")
}

func TestProbeTelegramTokenTransportErrorDoesNotLeakToken(t *testing.T) {
	const token = "123456789:VERY_SECRET_BOT_TOKEN"
	client := &http.Client{Transport: failingTelegramProbeTransport{}}
	_, err := probeTelegramTokenWithClient(context.Background(), token, client)
	if err == nil {
		t.Fatal("expected transport error")
	}
	if strings.Contains(err.Error(), token) {
		t.Fatalf("transport error leaked token: %v", err)
	}
}
