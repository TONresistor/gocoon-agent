package cli

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestHasExistingInstallDetectsAnyLocalState(t *testing.T) {
	dataDir := t.TempDir()
	require.False(t, hasExistingInstall(dataDir))

	require.NoError(t, os.WriteFile(filepath.Join(dataDir, "access.json"), []byte("{}"), 0o600))
	require.True(t, hasExistingInstall(dataDir))
}

func TestWipeInstallRemovesAllStateAndArchivesWallets(t *testing.T) {
	dataDir := filepath.Join(t.TempDir(), "data")
	cocoonDir := filepath.Join(dataDir, "cocoon")
	require.NoError(t, os.MkdirAll(filepath.Join(dataDir, "logs"), 0o700))
	require.NoError(t, os.MkdirAll(cocoonDir, 0o700))

	files := map[string]string{
		"wallet.json":           "agent-secret",
		"cocoon/wallet.json":    "cocoon-secret",
		"access.json":           "{}",
		"allowlist.json":        "{}",
		"groups.json":           "{}",
		"moderation.json":       "{}",
		"voice.json":            "{}",
		"secretary.json":        "{}",
		"tools.json":            "{}",
		"history.db-wal":        "wal",
		"logs/gocoon-agent.log": "old log",
		"future-state-file.tmp": "future state",
	}
	for name, body := range files {
		path := filepath.Join(dataDir, name)
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o700))
		require.NoError(t, os.WriteFile(path, []byte(body), 0o600))
	}

	recoveryDir, err := wipeInstall(dataDir, cocoonDir)
	require.NoError(t, err)
	require.NotEmpty(t, recoveryDir)
	require.NoDirExists(t, dataDir)
	require.FileExists(t, filepath.Join(recoveryDir, "wallet.json"))
	require.FileExists(t, filepath.Join(recoveryDir, "cocoon", "wallet.json"))
}
