package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/charmbracelet/huh"

	"github.com/TONresistor/gocoon-agent/internal/config"
	"github.com/TONresistor/gocoon-agent/internal/runner"
)

var runnerBaseURL = "http://127.0.0.1:10000"

func ensureGocoonExtracted() (string, error) {
	dataDir := config.DefaultDir()
	if _, err := runner.Extract(dataDir); err != nil {
		return "", err
	}
	return runner.GocoonPath(dataDir), nil
}

func cocoonPaths() (walletPath, clientConfigPath, tonConfigPath string, err error) {
	cfg, err := config.Load(config.DefaultPath())
	if err != nil {
		return "", "", "", err
	}
	dir, err := config.ExpandHome(cfg.CocoonDataDir)
	if err != nil {
		return "", "", "", err
	}
	return cocoonFilePaths(dir)
}

func cocoonFilePaths(dir string) (walletPath, clientConfigPath, tonConfigPath string, err error) {
	if strings.TrimSpace(dir) == "" {
		return "", "", "", errors.New("COCOON data directory is empty")
	}
	return filepath.Join(dir, "wallet.json"),
		filepath.Join(dir, "client-config.json"),
		filepath.Join(dir, "ton-config.json"), nil
}

func runForeground(ctx context.Context, gocoonBin string, args ...string) error {
	cmd := exec.CommandContext(ctx, gocoonBin, args...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

func fetchClientSC(ctx context.Context, baseURL string) (string, error) {
	cctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(cctx, http.MethodGet, strings.TrimRight(baseURL, "/")+"/jsonstats", nil)
	if err != nil {
		return "", err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("can't reach runner at %s (is `gocoon-agent start` active?)", baseURL)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("runner /jsonstats returned %d", resp.StatusCode)
	}
	var s struct {
		Proxies []struct {
			SCAddress string `json:"sc_address"`
		} `json:"proxies"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&s); err != nil {
		return "", fmt.Errorf("decode /jsonstats: %w", err)
	}
	if len(s.Proxies) == 0 {
		return "", fmt.Errorf("runner has no proxies registered yet; wait for discovery and retry")
	}
	addr := strings.TrimSpace(s.Proxies[0].SCAddress)
	if addr == "" {
		return "", fmt.Errorf("runner's first proxy has no client_sc address yet")
	}
	return addr, nil
}

func confirm(title, body, affirm string) (bool, error) {
	var ack bool
	err := setupForm(
		huh.NewConfirm().
			Title(title).
			Description(body).
			Affirmative(affirm).
			Negative("Cancel").
			Value(&ack),
	).Run()
	return ack, err
}
