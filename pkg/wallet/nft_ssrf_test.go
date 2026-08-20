package wallet

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
)

type metadataRedirectTransport struct{ calls int }

func (t *metadataRedirectTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	t.calls++
	return &http.Response{
		StatusCode: http.StatusFound,
		Header:     http.Header{"Location": []string{"http://127.0.0.1/latest/meta-data"}},
		Body:       io.NopCloser(strings.NewReader("")),
		Request:    req,
	}, nil
}

func TestFetchNFTMetaRejectsDirectPrivateDestination(t *testing.T) {
	if got := fetchNFTMeta(context.Background(), "http://127.0.0.1/metadata.json"); got != nil {
		t.Fatalf("private metadata fetch returned %+v", got)
	}
}

func TestNFTMetaClientRejectsRedirectToPrivateDestination(t *testing.T) {
	transport := &metadataRedirectTransport{}
	client := newNFTMetaHTTPClient(transport)
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, "https://1.1.1.1/metadata.json", nil)
	if err != nil {
		t.Fatal(err)
	}
	_, err = client.Do(req)
	if err == nil || !strings.Contains(err.Error(), "not public") {
		t.Fatalf("redirect error = %v, want private destination refusal", err)
	}
	if transport.calls != 1 {
		t.Fatalf("transport called %d times; private redirect must not be followed", transport.calls)
	}
}
