package cli

import (
	"path/filepath"
	"testing"
)

func TestCocoonFilePathsKeepCustomDirectory(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "custom-cocoon")
	walletPath, clientPath, tonPath, err := cocoonFilePaths(dir)
	if err != nil {
		t.Fatal(err)
	}
	if walletPath != filepath.Join(dir, "wallet.json") {
		t.Fatalf("wallet path = %q", walletPath)
	}
	if clientPath != filepath.Join(dir, "client-config.json") {
		t.Fatalf("client config path = %q", clientPath)
	}
	if tonPath != filepath.Join(dir, "ton-config.json") {
		t.Fatalf("TON config path = %q", tonPath)
	}
}
