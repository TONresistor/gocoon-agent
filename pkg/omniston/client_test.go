package omniston

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/stretchr/testify/require"
)

func TestTrackSwapWaitsForTerminalProgress(t *testing.T) {
	requestSeen := make(chan rpcOut, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ws, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer ws.CloseNow()
		_, raw, err := ws.Read(r.Context())
		if err != nil {
			return
		}
		var request rpcOut
		if json.Unmarshal(raw, &request) != nil {
			return
		}
		requestSeen <- request
		for _, status := range []int{0, 1} {
			frame := map[string]any{
				"jsonrpc": "2.0",
				"method":  methodTrackSwap,
				"params": map[string]any{
					"subscription": 7,
					"result": map[string]any{
						"progress": map[string]any{
							"status":           status,
							"outgoing_tx_hash": "outgoing",
						},
					},
				},
			}
			raw, _ := json.Marshal(frame)
			if ws.Write(r.Context(), websocket.MessageText, raw) != nil {
				return
			}
		}
		_, _, _ = ws.Read(r.Context())
	}))
	defer server.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	client := New("ws" + strings.TrimPrefix(server.URL, "http"))
	conn, err := client.Dial(ctx)
	require.NoError(t, err)
	defer conn.Close()

	progress, err := conn.TrackSwap(ctx, &TrackSwapRequest{
		QuoteId:         "quote-1",
		TraderAddress:   *TonAddr("wallet"),
		OutgoingTxQuery: "abc123",
	})
	require.NoError(t, err)
	require.Equal(t, TradeFullyFilled, progress.Status)
	require.Equal(t, "outgoing", progress.OutgoingTxHash)

	request := <-requestSeen
	require.Equal(t, methodTrackSwap, request.Method)
	raw, err := json.Marshal(request.Params)
	require.NoError(t, err)
	require.Contains(t, string(raw), `"quote_id":"quote-1"`)
	require.Contains(t, string(raw), `"outgoing_tx_query":"abc123"`)
}
