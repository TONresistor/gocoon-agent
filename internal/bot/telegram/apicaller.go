package telegram

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
)

func (a *Adapter) callAPI(ctx context.Context, method string, params map[string]any) ([]byte, error) {
	buf, _ := json.Marshal(params)
	endpoint := fmt.Sprintf("https://api.telegram.org/bot%s/%s",
		url.PathEscape(a.token), method)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(buf))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := a.poller.httpClient.Do(req)
	if err != nil {
		return nil, sanitizeTransportErr(method, err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1024*1024))
	if resp.StatusCode/100 != 2 {
		return nil, fmt.Errorf("%s http %d: %s", method, resp.StatusCode, string(body))
	}
	var env struct {
		OK     bool            `json:"ok"`
		Desc   string          `json:"description"`
		Result json.RawMessage `json:"result"`
	}
	if err := json.Unmarshal(body, &env); err != nil {
		return nil, fmt.Errorf("%s decode: %w", method, err)
	}
	if !env.OK {
		return nil, fmt.Errorf("%s: %s", method, env.Desc)
	}
	if len(env.Result) == 0 {
		return []byte(`true`), nil
	}
	return env.Result, nil
}

func (a *Adapter) CallBusiness(ctx context.Context, method string, params map[string]any) ([]byte, error) {
	return a.callAPI(ctx, method, params)
}

func (a *Adapter) CallAPI(ctx context.Context, method string, params map[string]any) ([]byte, error) {
	return a.callAPI(ctx, method, params)
}
