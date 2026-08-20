package cli

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestFetchClientSCHappyPath(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "/jsonstats", r.URL.Path)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"proxies": [
				{"sc_address": "UQAaaa", "state": 0},
				{"sc_address": "UQBbbb", "state": 1}
			]
		}`))
	}))
	defer srv.Close()
	got, err := fetchClientSC(context.Background(), srv.URL)
	require.NoError(t, err)
	require.Equal(t, "UQAaaa", got, "first proxy regardless of state — gocoon channel close works on connecting sessions too")
}

func TestFetchClientSCNoProxies(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"proxies": []}`))
	}))
	defer srv.Close()
	_, err := fetchClientSC(context.Background(), srv.URL)
	require.Error(t, err)
	require.Contains(t, err.Error(), "no proxies registered")
}

func TestFetchClientSCEmptyAddress(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"proxies":[{"sc_address":""}]}`))
	}))
	defer srv.Close()
	_, err := fetchClientSC(context.Background(), srv.URL)
	require.Error(t, err)
	require.Contains(t, err.Error(), "no client_sc address")
}

func TestFetchClientSCRunnerDown(t *testing.T) {

	_, err := fetchClientSC(context.Background(), "http://127.0.0.1:1")
	require.Error(t, err)
	require.Contains(t, err.Error(), "can't reach runner")
}

func TestFetchClientSCNon200(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "down", http.StatusServiceUnavailable)
	}))
	defer srv.Close()
	_, err := fetchClientSC(context.Background(), srv.URL)
	require.Error(t, err)
	require.Contains(t, err.Error(), "503")
}

func TestTonToNano(t *testing.T) {
	cases := []struct {
		in, want string
		bad      bool
	}{
		{"1", "1000000000", false},
		{"0", "0", false},
		{"5", "5000000000", false},
		{"0.5", "500000000", false},
		{"0.000000001", "1", false},
		{"20", "20000000000", false},
		{"1.5", "1500000000", false},
		{"123.456789012", "123456789012", false},
		{"1.0000000001", "", true},
		{"", "", true},
		{"abc", "", true},
		{"-1", "", true},
	}
	for _, c := range cases {
		got, err := tonToNano(c.in)
		if c.bad {
			require.Error(t, err, "input=%q", c.in)
			continue
		}
		require.NoError(t, err, "input=%q", c.in)
		require.Equal(t, c.want, got, "input=%q", c.in)
	}
}
