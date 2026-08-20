package runner

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/require"
)

func requireAssets(t *testing.T) {
	t.Helper()
	if len(runnerBin) == 0 || len(gocoonBin) == 0 {
		t.Skip("release assets have not been fetched")
	}
}

func TestExtractWritesBinaries(t *testing.T) {
	requireAssets(t)
	dir := t.TempDir()
	p, err := Extract(dir)
	require.NoError(t, err)
	require.FileExists(t, p)
	st, err := os.Stat(p)
	require.NoError(t, err)
	if runtime.GOOS != "windows" {
		require.Equal(t, os.FileMode(0o755), st.Mode().Perm())
	}
	_, err = os.Stat(filepath.Join(BinDir(dir), sentinelFile))
	require.NoError(t, err)
}

func TestExtractIsIdempotent(t *testing.T) {
	requireAssets(t)
	dir := t.TempDir()
	_, err := Extract(dir)
	require.NoError(t, err)
	mt1, err := os.Stat(RunnerPath(dir))
	require.NoError(t, err)
	_, err = Extract(dir)
	require.NoError(t, err)
	mt2, err := os.Stat(RunnerPath(dir))
	require.NoError(t, err)
	require.Equal(t, mt1.ModTime(), mt2.ModTime(), "should not re-write when sentinel matches")
}
