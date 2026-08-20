package telegram

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
)

const maxDownloadBytes = 5 * 1024 * 1024

func (a *Adapter) DownloadFile(ctx context.Context, fileID string) ([]byte, error) {
	raw, err := a.callAPI(ctx, "getFile", map[string]any{"file_id": fileID})
	if err != nil {
		return nil, fmt.Errorf("getFile: %w", err)
	}
	var f struct {
		FilePath string `json:"file_path"`
	}
	if err := json.Unmarshal(raw, &f); err != nil {
		return nil, fmt.Errorf("getFile decode: %w", err)
	}
	if f.FilePath == "" {
		return nil, fmt.Errorf("getFile: empty file_path")
	}

	endpoint := fmt.Sprintf("https://api.telegram.org/file/bot%s/%s", a.token, f.FilePath)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	resp, err := a.poller.httpClient.Do(req)
	if err != nil {
		return nil, sanitizeTransportErr("download", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode/100 != 2 {
		return nil, fmt.Errorf("download http %d", resp.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, maxDownloadBytes+1))
	if err != nil {
		return nil, fmt.Errorf("download read: %w", err)
	}
	if len(b) > maxDownloadBytes {
		return nil, fmt.Errorf("file exceeds %d bytes", maxDownloadBytes)
	}
	return b, nil
}
