package tools

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/TONresistor/gocoon-agent/internal/toolcontext"
	"github.com/TONresistor/gocoon-agent/internal/tools/permissions"
	"github.com/stretchr/testify/require"
)

type fakeImageSender struct {
	chatID          int64
	data            []byte
	filename        string
	caption         string
	beginQueryID    string
	guestInlineID   string
	guestCacheChat  int64
	guestCompleted  bool
	guestFailureMsg string
}

func (f *fakeImageSender) SendPhotoBytes(_ context.Context, chatID int64, data []byte, filename, caption string) error {
	f.chatID, f.data, f.filename, f.caption = chatID, data, filename, caption
	return nil
}
func (*fakeImageSender) DownloadFile(context.Context, string) ([]byte, error) {
	return []byte("\x89PNG\r\n\x1a\nreference"), nil
}
func (f *fakeImageSender) BeginGuestImage(_ context.Context, queryID string) (string, error) {
	f.beginQueryID = queryID
	return "inline-guest-1", nil
}
func (f *fakeImageSender) CompleteGuestImage(_ context.Context, inlineID string, cacheChatID int64, data []byte, filename, caption string) error {
	f.guestInlineID = inlineID
	f.guestCacheChat = cacheChatID
	f.data = data
	f.filename = filename
	f.caption = caption
	f.guestCompleted = true
	return nil
}
func (f *fakeImageSender) FailGuestImage(_ context.Context, _ string, text string) error {
	f.guestFailureMsg = text
	return nil
}

func TestGenerateImageCallsOpenRouterAndUploadsToTelegram(t *testing.T) {
	wantImage := []byte{0x89, 0x50, 0x4e, 0x47}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/images" || r.Header.Get("Authorization") != "Bearer local-key" {
			t.Fatalf("unexpected request: %s auth=%q", r.URL.Path, r.Header.Get("Authorization"))
		}
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		if body["model"] != "image-model" || body["prompt"] != "a example" {
			t.Fatalf("body=%v", body)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"data": []any{map[string]any{"b64_json": base64.StdEncoding.EncodeToString(wantImage)}}})
	}))
	defer server.Close()
	sender := &fakeImageSender{}
	tool := NewGenerateImageFlux(server.URL, "local-key", "image-model", sender)
	ctx := toolcontext.WithPermission(context.Background(), permissions.Context{Surface: permissions.WhereDM, IsOwner: true})
	result, err := tool.Execute(ctx, json.RawMessage(`{"prompt":"a example","chat_id":"42","caption":"made locally"}`))
	if err != nil {
		t.Fatal(err)
	}
	if result != `{"sent":true}` || sender.chatID != 42 || string(sender.data) != string(wantImage) || sender.filename != "generated.png" || sender.caption != "made locally" {
		t.Fatalf("result=%s sender=%+v", result, sender)
	}
}

func TestGenerateImageNonOwnerIsBoundToCurrentChat(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"data": []any{map[string]any{
			"b64_json": base64.StdEncoding.EncodeToString([]byte("image")),
		}}})
	}))
	defer server.Close()
	sender := &fakeImageSender{}
	tool := NewGenerateImageFlux(server.URL, "key", "model", sender)
	ctx := toolcontext.WithPermission(context.Background(), permissions.Context{Surface: permissions.WhereGroup, IsPeople: true})
	ctx = toolcontext.WithTelegramDestination(ctx, toolcontext.TelegramDestination{ChatID: -100, Bound: true})

	_, err := tool.Execute(ctx, json.RawMessage(`{"prompt":"example","chat_id":"42"}`))
	require.ErrorContains(t, err, "current conversation")
	require.Zero(t, sender.chatID)

	_, err = tool.Execute(ctx, json.RawMessage(`{"prompt":"example","chat_id":"-100"}`))
	require.NoError(t, err)
	require.Equal(t, int64(-100), sender.chatID)

}

func TestGenerateImageDeliversGuestPhoto(t *testing.T) {
	wantImage := []byte{0x89, 0x50, 0x4e, 0x47}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		require.Equal(t, "Colorize the image naturally", body["prompt"])
		require.NotNil(t, body["input_references"])
		_ = json.NewEncoder(w).Encode(map[string]any{"data": []any{map[string]any{
			"b64_json": base64.StdEncoding.EncodeToString(wantImage),
		}}})
	}))
	defer server.Close()

	sender := &fakeImageSender{}
	tool := NewGenerateImageFlux(server.URL, "key", "model", sender)
	ctx := toolcontext.WithPermission(context.Background(), permissions.Context{Surface: permissions.WhereGroup, IsOwner: true})
	ctx = toolcontext.WithTelegramDestination(ctx, toolcontext.TelegramDestination{
		UserID: 7, IsGuest: true, GuestQueryID: "guest-q", Bound: true,
	})

	result, err := tool.Execute(ctx, json.RawMessage(`{
		"prompt":"Colorize the image naturally",
		"guest_query_id":"guest-q",
		"from_image":"photo-file-id",
		"caption":"done"
	}`))
	require.NoError(t, err)
	require.JSONEq(t, `{"sent":true,"reply_complete":true}`, result)
	require.Equal(t, "guest-q", sender.beginQueryID)
	require.True(t, sender.guestCompleted)
	require.Equal(t, "inline-guest-1", sender.guestInlineID)
	require.Equal(t, int64(7), sender.guestCacheChat)
	require.Equal(t, wantImage, sender.data)
	require.Equal(t, "done", sender.caption)
	require.Zero(t, sender.chatID)
}

func TestGenerateImageDeliversGuestFailureInPlace(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "provider unavailable", http.StatusBadGateway)
	}))
	defer server.Close()

	sender := &fakeImageSender{}
	tool := NewGenerateImageFlux(server.URL, "key", "model", sender)
	ctx := toolcontext.WithPermission(context.Background(), permissions.Context{Surface: permissions.WhereGroup, IsOwner: true})
	ctx = toolcontext.WithTelegramDestination(ctx, toolcontext.TelegramDestination{
		UserID: 7, IsGuest: true, GuestQueryID: "guest-q", Bound: true,
	})

	result, err := tool.Execute(ctx, json.RawMessage(`{"prompt":"example","guest_query_id":"guest-q"}`))
	require.NoError(t, err)
	require.JSONEq(t, `{"sent":true,"reply_complete":true,"failed":true}`, result)
	require.Contains(t, sender.guestFailureMsg, "failed")
	require.False(t, sender.guestCompleted)
}
