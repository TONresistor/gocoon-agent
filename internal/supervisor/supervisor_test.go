package supervisor

import (
	"context"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func buildFakeRunner(t *testing.T, listenAddr string) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("fakerunner test skipped on windows")
	}
	src := fmt.Sprintf(`package main
import (
  "encoding/json"
  "flag"
  "net/http"
  "os"
)
func main() {
  cfg := flag.String("config", "", "")
  flag.Parse()
  if *cfg == "" { os.Exit(2) }
  http.HandleFunc("/v1/models", func(w http.ResponseWriter, r *http.Request) {
    w.Header().Set("Content-Type", "application/json")
    _ = json.NewEncoder(w).Encode(map[string]any{
      "data": []map[string]string{{"id": "Qwen/Qwen3-32B"}},
    })
  })
  _ = http.ListenAndServe(%q, nil)
}
`, listenAddr)
	dir := t.TempDir()
	srcPath := filepath.Join(dir, "main.go")
	require.NoError(t, os.WriteFile(srcPath, []byte(src), 0o644))
	binPath := filepath.Join(dir, "fakerunner")
	cmd := exec.Command("go", "build", "-o", binPath, srcPath)
	cmd.Stderr = os.Stderr
	require.NoError(t, cmd.Run())
	return binPath
}

func TestSupervisorStartStop(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	listenAddr := ln.Addr().String()
	require.NoError(t, ln.Close())
	bin := buildFakeRunner(t, listenAddr)
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "client-config.json")
	require.NoError(t, os.WriteFile(cfgPath, []byte("{}"), 0o600))

	s := New(Config{
		BinaryPath: bin,
		ConfigPath: cfgPath,
		HealthURL:  "http://" + listenAddr + "/v1/models",
		StartGrace: 5 * time.Second,
	})

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	require.NoError(t, s.Start(ctx))
	require.True(t, s.IsRunning())
	s.Stop()
	require.False(t, s.IsRunning())
}

func TestSupervisorRejectsHealthEndpointAlreadyInUse(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	listenAddr := ln.Addr().String()
	require.NoError(t, ln.Close())
	bin := buildFakeRunner(t, listenAddr)
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "client-config.json")
	require.NoError(t, os.WriteFile(cfgPath, []byte("{}"), 0o600))

	existing := exec.Command(bin, "--config", cfgPath)
	existing.Stdout = io.Discard
	existing.Stderr = io.Discard
	require.NoError(t, existing.Start())
	t.Cleanup(func() {
		_ = existing.Process.Kill()
		_, _ = existing.Process.Wait()
	})

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	require.NoError(t, WaitReady(ctx, "http://"+listenAddr+"/v1/models", 5*time.Second))

	s := New(Config{
		BinaryPath: bin,
		ConfigPath: cfgPath,
		HealthURL:  "http://" + listenAddr + "/v1/models",
		StartGrace: 5 * time.Second,
	})
	err = s.Start(ctx)
	if err == nil {
		s.Stop()
	}
	require.ErrorContains(t, err, "already in use")
	require.False(t, s.IsRunning())
}
