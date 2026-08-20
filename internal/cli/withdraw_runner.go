package cli

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/TONresistor/gocoon-agent/internal/config"
	"github.com/TONresistor/gocoon-agent/internal/runner"
)

func isRunnerUp(baseURL string) bool {
	host := strings.TrimPrefix(strings.TrimPrefix(baseURL, "https://"), "http://")
	host = strings.TrimRight(host, "/")
	conn, err := net.DialTimeout("tcp", host, 500*time.Millisecond)
	if err != nil {
		return false
	}
	_ = conn.Close()
	return true
}

func spawnTransientRunner(ctx context.Context, clientCfgPath string) (*os.Process, error) {
	dataDir := config.DefaultDir()
	runnerPath, err := runner.Extract(dataDir)
	if err != nil {
		return nil, fmt.Errorf("extract runner: %w", err)
	}
	logPath := "/tmp/gocoon-agent-withdraw.log"
	logFile, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return nil, fmt.Errorf("open log: %w", err)
	}
	cmd := exec.Command(runnerPath, "--config", clientCfgPath)
	cmd.Stdout = logFile
	cmd.Stderr = logFile
	if err := cmd.Start(); err != nil {
		_ = logFile.Close()
		return nil, fmt.Errorf("start: %w", err)
	}
	return cmd.Process, nil
}

func waitRunnerControlPlaneReady(ctx context.Context, baseURL string, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	var lastErr error
	for time.Now().Before(deadline) {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}
		if err := probeRunnerControlPlane(ctx, baseURL); err == nil {
			return nil
		} else {
			lastErr = err
		}
		time.Sleep(1 * time.Second)
	}
	if lastErr != nil {
		return fmt.Errorf("control plane not reachable within %s: %w — see /tmp/gocoon-agent-withdraw.log", timeout, lastErr)
	}
	return fmt.Errorf("control plane not reachable within %s — see /tmp/gocoon-agent-withdraw.log", timeout)
}

func probeRunnerControlPlane(ctx context.Context, baseURL string) error {
	cctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(cctx, http.MethodGet, strings.TrimRight(baseURL, "/")+"/jsonstats", nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	_, _ = io.Copy(io.Discard, resp.Body)
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("/jsonstats returned %d", resp.StatusCode)
	}
	return nil
}

func killRunner(p *os.Process) {
	if p == nil {
		return
	}
	_ = p.Signal(os.Interrupt)

	done := make(chan struct{})
	go func() {
		_, _ = p.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		_ = p.Kill()
	}
}
