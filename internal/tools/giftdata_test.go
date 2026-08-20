package tools

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestGiftCollectionStatsFiltersRequestedCollection(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "/api/v1/gifts/get_gifts_collections_health_index", r.URL.Path)
		require.Equal(t, "local-key", r.Header.Get("x-api-token"))
		_, _ = w.Write([]byte(`[
			{"collection_name":"Evil Eye","health_index":12},
			{"collection_name":"Plush Pepe","health_index":91}
		]`))
	}))
	defer server.Close()

	tool := NewGiftCollectionStats(server.URL, "local-key")
	result, err := tool.Execute(context.Background(), []byte(`{"collection":"plush pepe"}`))
	require.NoError(t, err)
	require.JSONEq(t, `{"collection_name":"Plush Pepe","health_index":91}`, result)
	require.NotContains(t, result, "Evil Eye")
}

func TestGiftCollectionStatsReportsMissingCollection(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"data":[{"collection_name":"Evil Eye"}]}`))
	}))
	defer server.Close()

	tool := NewGiftCollectionStats(server.URL, "local-key")
	_, err := tool.Execute(context.Background(), []byte(`{"collection":"Plush Pepe"}`))
	require.ErrorContains(t, err, "not found")
}
