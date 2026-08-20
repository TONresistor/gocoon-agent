package telegram

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	tgb "github.com/go-telegram/bot"
	"github.com/stretchr/testify/require"
)

type redirectTransport struct {
	target *url.URL
	base   http.RoundTripper
}

func (t redirectTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	clone := req.Clone(req.Context())
	clone.URL.Scheme = t.target.Scheme
	clone.URL.Host = t.target.Host
	return t.base.RoundTrip(clone)
}

func TestCompleteGuestImageCachesEditsAndDeletes(t *testing.T) {
	var mu sync.Mutex
	var methods []string
	var editedMedia map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		method := r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:]
		mu.Lock()
		methods = append(methods, method)
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		switch method {
		case "sendPhoto":
			_, _ = io.WriteString(w, `{"ok":true,"result":{"message_id":42,"photo":[{"file_id":"cached-photo"}]}}`)
		case "editMessageMedia":
			var body struct {
				InlineMessageID string         `json:"inline_message_id"`
				Media           map[string]any `json:"media"`
			}
			require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
			require.Equal(t, "inline-1", body.InlineMessageID)
			editedMedia = body.Media
			_, _ = io.WriteString(w, `{"ok":true,"result":true}`)
		case "deleteMessage":
			_, _ = io.WriteString(w, `{"ok":true,"result":true}`)
		default:
			t.Fatalf("unexpected Telegram method %q", method)
		}
	}))
	defer srv.Close()

	target, err := url.Parse(srv.URL)
	require.NoError(t, err)
	httpClient := &http.Client{Transport: redirectTransport{target: target, base: http.DefaultTransport}}
	tg, err := tgb.New("123:test", tgb.WithSkipGetMe(), tgb.WithHTTPClient(time.Second, httpClient))
	require.NoError(t, err)
	adapter := &Adapter{
		tg:     tg,
		token:  "123:test",
		logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
		poller: &Poller{httpClient: httpClient},
	}

	err = adapter.CompleteGuestImage(context.Background(), "inline-1", 7, []byte("image"), "image.png", "done")
	require.NoError(t, err)
	require.Equal(t, []string{"sendPhoto", "editMessageMedia", "deleteMessage"}, methods)
	require.Equal(t, "photo", editedMedia["type"])
	require.Equal(t, "cached-photo", editedMedia["media"])
	require.Equal(t, "done", editedMedia["caption"])
}
