package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"time"
)

func hasExistingInstall(dataDir string) bool {
	entries, err := os.ReadDir(dataDir)
	return err == nil && len(entries) > 0
}

func wipeInstall(dataDir, cocoonDir string) (string, error) {
	recoveryDir, err := archiveRecoveryMaterial(dataDir, cocoonDir)
	if err != nil {
		return "", err
	}
	if err := os.RemoveAll(dataDir); err != nil {
		return recoveryDir, fmt.Errorf("remove install data %s: %w", dataDir, err)
	}
	return recoveryDir, nil
}

func archiveRecoveryMaterial(dataDir, cocoonDir string) (string, error) {
	type entry struct{ source, target string }
	entries := []entry{

		{cocoonDir, "cocoon"},
		{filepath.Join(dataDir, "wallet.json"), "wallet.json"},
	}
	if filepath.Clean(cocoonDir) == filepath.Clean(dataDir) {
		entries = entries[:1]
	}
	hasMaterial := false
	for _, e := range entries {
		if _, err := os.Stat(e.source); err == nil {
			hasMaterial = true
		} else if !os.IsNotExist(err) {
			return "", fmt.Errorf("inspect recovery material %s: %w", e.source, err)
		}
	}
	if !hasMaterial {
		return "", nil
	}
	recoveryRoot := dataDir + "-recovery"
	if err := os.MkdirAll(recoveryRoot, 0o700); err != nil {
		return "", fmt.Errorf("create recovery root: %w", err)
	}
	if err := os.Chmod(recoveryRoot, 0o700); err != nil {
		return "", fmt.Errorf("secure recovery root: %w", err)
	}
	recoveryDir, err := os.MkdirTemp(recoveryRoot, "wipe-"+time.Now().UTC().Format("20060102T150405Z")+"-")
	if err != nil {
		return "", fmt.Errorf("create recovery directory: %w", err)
	}
	if err := os.Chmod(recoveryDir, 0o700); err != nil {
		return recoveryDir, fmt.Errorf("secure recovery directory: %w", err)
	}
	for _, e := range entries {
		if _, err := os.Stat(e.source); os.IsNotExist(err) {
			continue
		} else if err != nil {
			return recoveryDir, fmt.Errorf("inspect %s for recovery: %w", e.source, err)
		}
		if err := os.Rename(e.source, filepath.Join(recoveryDir, e.target)); err != nil {
			return recoveryDir, fmt.Errorf("archive %s in %s: %w", e.source, recoveryDir, err)
		}
	}
	return recoveryDir, nil
}
