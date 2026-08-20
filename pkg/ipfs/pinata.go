package ipfs

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"time"
)

const pinFileURL = "https://api.pinata.cloud/pinning/pinFileToIPFS"

type Pinner struct {
	jwt    string
	client *http.Client
}

func NewPinner(jwt string) *Pinner {
	return &Pinner{jwt: jwt, client: &http.Client{Timeout: 30 * time.Second}}
}

func (p *Pinner) Configured() bool { return p != nil && p.jwt != "" }

func (p *Pinner) PinFile(ctx context.Context, filename string, data []byte) (string, error) {
	if !p.Configured() {
		return "", fmt.Errorf("ipfs: no Pinata key configured")
	}
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	fw, err := mw.CreateFormFile("file", filename)
	if err != nil {
		return "", fmt.Errorf("ipfs: form: %w", err)
	}
	if _, err := fw.Write(data); err != nil {
		return "", fmt.Errorf("ipfs: write: %w", err)
	}
	if err := mw.Close(); err != nil {
		return "", fmt.Errorf("ipfs: close: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, pinFileURL, &body)
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+p.jwt)
	req.Header.Set("Content-Type", mw.FormDataContentType())

	resp, err := p.client.Do(req)
	if err != nil {
		return "", fmt.Errorf("ipfs: request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
	if resp.StatusCode/100 != 2 {
		return "", fmt.Errorf("ipfs: pin http %d: %s", resp.StatusCode, string(raw))
	}
	var out struct {
		IpfsHash string `json:"IpfsHash"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return "", fmt.Errorf("ipfs: decode: %w", err)
	}
	if out.IpfsHash == "" {
		return "", fmt.Errorf("ipfs: empty IpfsHash in response")
	}
	return out.IpfsHash, nil
}

func (p *Pinner) PinJSON(ctx context.Context, filename string, v any) (string, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return "", fmt.Errorf("ipfs: marshal json: %w", err)
	}
	return p.PinFile(ctx, filename, b)
}
