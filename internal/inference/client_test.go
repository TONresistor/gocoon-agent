package inference

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestChatHappyPath(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "/chat/completions", r.URL.Path)
		require.Equal(t, "POST", r.Method)
		require.Equal(t, "application/json", r.Header.Get("Content-Type"))

		body, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		var req map[string]any
		require.NoError(t, json.Unmarshal(body, &req))
		require.Equal(t, "Qwen/Qwen3-32B", req["model"])
		msgs := req["messages"].([]any)
		require.Len(t, msgs, 4)

		_ = json.NewEncoder(w).Encode(map[string]any{
			"id":     "x",
			"object": "chat.completion",
			"choices": []map[string]any{{
				"index":         0,
				"message":       map[string]string{"role": "assistant", "content": "coin coin"},
				"finish_reason": "stop",
			}},
		})
	}))
	defer srv.Close()

	c := New(Config{
		BaseURL: srv.URL,
		Model:   "Qwen/Qwen3-32B",
		Timeout: 5 * time.Second,
	})
	reply, err := c.Chat(context.Background(), "you are a example", []Message{
		{Role: RoleUser, Content: "salut"},
		{Role: RoleAssistant, Content: "coin"},
		{Role: RoleUser, Content: "à manger ?"},
	})
	require.NoError(t, err)
	require.Equal(t, "coin coin", reply)
}

func TestChatHTTPError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "boom", http.StatusBadGateway)
	}))
	defer srv.Close()
	c := New(Config{BaseURL: srv.URL, Model: "x", Timeout: time.Second})
	_, err := c.Chat(context.Background(), "", []Message{{Role: RoleUser, Content: "hi"}})
	require.Error(t, err)
}

func TestChatTimeout(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(200 * time.Millisecond)
	}))
	defer srv.Close()
	c := New(Config{BaseURL: srv.URL, Model: "x", Timeout: 50 * time.Millisecond})
	_, err := c.Chat(context.Background(), "", []Message{{Role: RoleUser, Content: "hi"}})
	require.Error(t, err)
}

func TestChatEmptyChoicesFails(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{}})
	}))
	defer srv.Close()
	c := New(Config{BaseURL: srv.URL, Model: "x", Timeout: time.Second})
	_, err := c.Chat(context.Background(), "", []Message{{Role: RoleUser, Content: "hi"}})
	require.Error(t, err)
}

func TestChatRetriesOn503ThenSucceeds(t *testing.T) {
	var calls int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if calls < 2 {
			http.Error(w, "no ready proxy session yet", http.StatusServiceUnavailable)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{{
				"message": map[string]string{"role": "assistant", "content": "ok"},
			}},
		})
	}))
	defer srv.Close()
	c := New(Config{
		BaseURL:      srv.URL,
		Model:        "x",
		Timeout:      5 * time.Second,
		Retries503:   2,
		RetryWait503: 50 * time.Millisecond,
	})
	reply, err := c.Chat(context.Background(), "", []Message{{Role: RoleUser, Content: "hi"}})
	require.NoError(t, err)
	require.Equal(t, "ok", reply)
	require.Equal(t, 2, calls, "first 503 retried then succeeded")
}

func TestChatRetriesGiveUpAfterMax503(t *testing.T) {
	var calls int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		http.Error(w, "no ready proxy session yet", http.StatusServiceUnavailable)
	}))
	defer srv.Close()
	c := New(Config{
		BaseURL:      srv.URL,
		Model:        "x",
		Timeout:      5 * time.Second,
		Retries503:   2,
		RetryWait503: 10 * time.Millisecond,
	})
	_, err := c.Chat(context.Background(), "", []Message{{Role: RoleUser, Content: "hi"}})
	require.Error(t, err)
	require.Equal(t, 3, calls, "1 initial + 2 retries = 3 attempts")
}

func TestChatRetriesOnBadGateway(t *testing.T) {

	var calls int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		http.Error(w, "boom", http.StatusBadGateway)
	}))
	defer srv.Close()
	c := New(Config{
		BaseURL:      srv.URL,
		Model:        "x",
		Timeout:      5 * time.Second,
		Retries503:   2,
		RetryWait503: 10 * time.Millisecond,
	})
	_, err := c.Chat(context.Background(), "", []Message{{Role: RoleUser, Content: "hi"}})
	require.Error(t, err)
	require.Equal(t, 3, calls, "502 retried up to the budget (1 initial + 2 retries)")
}

func TestChatNoRetryOnClientError(t *testing.T) {

	var calls int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		http.Error(w, "bad request", http.StatusBadRequest)
	}))
	defer srv.Close()
	c := New(Config{
		BaseURL:      srv.URL,
		Model:        "x",
		Timeout:      5 * time.Second,
		Retries503:   3,
		RetryWait503: 10 * time.Millisecond,
	})
	_, err := c.Chat(context.Background(), "", []Message{{Role: RoleUser, Content: "hi"}})
	require.Error(t, err)
	require.Equal(t, 1, calls, "deterministic errors must not be retried")
}
