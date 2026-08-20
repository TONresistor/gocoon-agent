package runner

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
)

var GocoonAgentVersion = "0.0.0-dev"

const sentinelFile = ".version"

func BinDir(dataDir string) string {
	return filepath.Join(dataDir, "bin")
}

func RunnerPath(dataDir string) string {
	return filepath.Join(BinDir(dataDir), exe("gocoon-runner"))
}

func GocoonPath(dataDir string) string {
	return filepath.Join(BinDir(dataDir), exe("gocoon"))
}

func exe(name string) string {
	if runtime.GOOS == "windows" {
		return name + ".exe"
	}
	return name
}

func Extract(dataDir string) (runnerPath string, err error) {
	binDir := BinDir(dataDir)
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		return "", fmt.Errorf("runner: mkdir: %w", err)
	}

	if upToDate(binDir) {
		return RunnerPath(dataDir), nil
	}

	if err := writeBin(RunnerPath(dataDir), runnerBin); err != nil {
		return "", err
	}
	if err := writeBin(GocoonPath(dataDir), gocoonBin); err != nil {
		return "", err
	}
	if err := os.WriteFile(filepath.Join(binDir, sentinelFile), []byte(GocoonAgentVersion+"\n"), 0o644); err != nil {
		return "", fmt.Errorf("runner: write sentinel: %w", err)
	}
	return RunnerPath(dataDir), nil
}

func upToDate(binDir string) bool {
	b, err := os.ReadFile(filepath.Join(binDir, sentinelFile))
	if err != nil {
		return false
	}
	got := string(b)
	want := GocoonAgentVersion + "\n"
	if got != want {
		return false
	}
	_, err = os.Stat(filepath.Join(binDir, exe("gocoon-runner")))
	return err == nil
}

func writeBin(path string, content []byte) error {
	if len(content) == 0 {
		return fmt.Errorf("runner: embedded binary empty (build with `make assets` first)")
	}
	if err := os.WriteFile(path, content, 0o755); err != nil {
		return fmt.Errorf("runner: write %s: %w", path, err)
	}
	return nil
}

func EmbeddedSHA256() (runnerSum, gocoonSum string) {
	rs := sha256.Sum256(runnerBin)
	gs := sha256.Sum256(gocoonBin)
	return hex.EncodeToString(rs[:]), hex.EncodeToString(gs[:])
}
