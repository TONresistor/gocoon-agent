package cli

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestTonapiAccountBalance(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"active","balance":1234567890}`))
	}))
	defer server.Close()
	previous := tonapiBaseURL
	tonapiBaseURL = server.URL
	t.Cleanup(func() { tonapiBaseURL = previous })

	balance, err := tonapiAccountBalance(context.Background(), "address")
	require.NoError(t, err)
	require.Equal(t, uint64(1234567890), balance)
}

func TestParseClosedCocoonChannelInfo(t *testing.T) {
	info, err := parseCocoonChannelInfo(`{"state":2,"state_name":"closed"}`)
	require.NoError(t, err)
	require.Equal(t, cocoonChannelClosed, info.State)
	require.Equal(t, "closed", info.StateName)
	require.False(t, info.active())
	require.True(t, cocoonChannelInfo{State: cocoonChannelActive}.active())
	require.True(t, cocoonChannelInfo{State: cocoonChannelClosing}.active())
}
