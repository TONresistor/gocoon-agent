package cli

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/TONresistor/gocoon-agent/internal/config"
)

func TestSetupDriverCocoonDirUsesSavedConfigWithoutSharedPointer(t *testing.T) {
	dataDir := filepath.Join(t.TempDir(), "data")
	customDir := filepath.Join(t.TempDir(), "custom-cocoon")
	cfg := config.Default()
	cfg.TelegramBotToken = "123:test"
	cfg.CocoonDataDir = customDir
	configPath := filepath.Join(t.TempDir(), "config.json")
	if err := config.Save(configPath, &cfg); err != nil {
		t.Fatal(err)
	}
	driver := newSetupDriver(dataDir, &cfg)
	driver.configPath = configPath

	got, err := driver.cocoonDir()
	if err != nil {
		t.Fatalf("cocoonDir: %v", err)
	}
	if got != customDir {
		t.Fatalf("cocoonDir = %q, want %q", got, customDir)
	}

	nextDir := filepath.Join(t.TempDir(), "next-cocoon")
	next := cfg
	next.CocoonDataDir = nextDir
	if err := config.Save(configPath, &next); err != nil {
		t.Fatal(err)
	}
	got, err = driver.cocoonDir()
	if err != nil {
		t.Fatalf("cocoonDir after config mutation: %v", err)
	}
	if got != nextDir {
		t.Fatalf("cocoonDir after config mutation = %q, want %q", got, nextDir)
	}
}

func TestSetupDriverCocoonDirFallsBackToDataDir(t *testing.T) {
	dataDir := filepath.Join(t.TempDir(), "data")
	driver := newSetupDriver(dataDir, nil)
	driver.configPath = filepath.Join(t.TempDir(), "missing-config.json")

	got, err := driver.cocoonDir()
	if err != nil {
		t.Fatalf("cocoonDir: %v", err)
	}
	want := filepath.Join(dataDir, "cocoon")
	if got != want {
		t.Fatalf("cocoonDir = %q, want %q", got, want)
	}
}

func TestSetupDriverCocoonDirConcurrentSavedConfigChanges(t *testing.T) {
	dataDir := filepath.Join(t.TempDir(), "data")
	configPath := filepath.Join(t.TempDir(), "config.json")
	dirs := []string{filepath.Join(t.TempDir(), "a"), filepath.Join(t.TempDir(), "b")}
	cfg := config.Default()
	cfg.TelegramBotToken = "123:test"
	cfg.CocoonDataDir = dirs[0]
	if err := config.Save(configPath, &cfg); err != nil {
		t.Fatal(err)
	}
	driver := newSetupDriver(dataDir, &cfg)
	driver.configPath = configPath

	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		for i := 0; i < 100; i++ {
			next := cfg
			next.CocoonDataDir = dirs[i%len(dirs)]
			if err := config.Save(configPath, &next); err != nil {
				t.Errorf("save config: %v", err)
				return
			}
		}
	}()
	go func() {
		defer wg.Done()
		for i := 0; i < 100; i++ {
			got, err := driver.cocoonDir()
			if err != nil {
				t.Errorf("cocoonDir: %v", err)
				return
			}
			if got != dirs[0] && got != dirs[1] {
				t.Errorf("unexpected cocoon dir %q", got)
				return
			}
		}
	}()
	wg.Wait()
}

func TestSetupDriverWipeBlocksFundedOrUnverifiableWallets(t *testing.T) {
	for _, tc := range []struct {
		name  string
		probe func(context.Context) (cocoonBalanceResult, error)
	}{
		{name: "funded", probe: func(context.Context) (cocoonBalanceResult, error) {
			return cocoonBalanceResult{BalanceNano: 1}, nil
		}},
		{name: "unverifiable", probe: func(context.Context) (cocoonBalanceResult, error) {
			return cocoonBalanceResult{}, errors.New("network unavailable")
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dataDir := filepath.Join(t.TempDir(), "data")
			requireWriteFile(t, filepath.Join(dataDir, "wallet.json"), []byte("secret"))
			d := setupDriver{
				dataDir:           dataDir,
				agentBalanceProbe: tc.probe,
				runnerUpProbe:     func(string) bool { return false },
			}

			_, err := d.Wipe(context.Background())
			if !errors.Is(err, errUnsafeWipe) {
				t.Fatalf("Wipe error = %v, want ErrUnsafeWipe", err)
			}
			if _, statErr := os.Stat(filepath.Join(dataDir, "wallet.json")); statErr != nil {
				t.Fatalf("wallet was removed after blocked wipe: %v", statErr)
			}
		})
	}
}

func TestSetupDriverWipeBlocksActiveCocoonChannel(t *testing.T) {
	dataDir := filepath.Join(t.TempDir(), "data")
	requireWriteFile(t, filepath.Join(dataDir, "cocoon", "wallet.json"), []byte("secret"))
	d := setupDriver{
		dataDir:       dataDir,
		runnerUpProbe: func(string) bool { return false },
		cocoonBalanceProbe: func(context.Context) (cocoonBalanceResult, error) {
			return cocoonBalanceResult{}, nil
		},
		activeChannelProbe: func(context.Context) (bool, error) { return true, nil },
	}

	_, err := d.Wipe(context.Background())
	if !errors.Is(err, errUnsafeWipe) {
		t.Fatalf("Wipe error = %v, want ErrUnsafeWipe", err)
	}
	if _, statErr := os.Stat(filepath.Join(dataDir, "cocoon", "wallet.json")); statErr != nil {
		t.Fatalf("COCOON wallet was removed after blocked wipe: %v", statErr)
	}
}

func TestSetupDriverWipeArchivesKeysAfterSafeChecks(t *testing.T) {
	dataDir := filepath.Join(t.TempDir(), "data")
	requireWriteFile(t, filepath.Join(dataDir, "wallet.json"), []byte("agent-secret"))
	requireWriteFile(t, filepath.Join(dataDir, "cocoon", "wallet.json"), []byte("cocoon-secret"))
	d := setupDriver{
		dataDir:       dataDir,
		runnerUpProbe: func(string) bool { return false },
		agentBalanceProbe: func(context.Context) (cocoonBalanceResult, error) {
			return cocoonBalanceResult{}, nil
		},
		cocoonBalanceProbe: func(context.Context) (cocoonBalanceResult, error) {
			return cocoonBalanceResult{}, nil
		},
		activeChannelProbe: func(context.Context) (bool, error) { return false, nil },
	}

	result, err := d.Wipe(context.Background())
	if err != nil {
		t.Fatalf("Wipe: %v", err)
	}
	if result.RecoveryDir == "" {
		t.Fatal("Wipe did not return the recovery directory")
	}
	if hasExistingInstall(dataDir) {
		t.Fatal("install artifacts remain after wipe")
	}
	recoveries, err := filepath.Glob(dataDir + "-recovery/wipe-*")
	if err != nil || len(recoveries) != 1 {
		t.Fatalf("recovery dirs = %v, err = %v", recoveries, err)
	}
	if _, err := os.Stat(filepath.Join(recoveries[0], "wallet.json")); err != nil {
		t.Fatalf("agent wallet not archived: %v", err)
	}
	if _, err := os.Stat(filepath.Join(recoveries[0], "cocoon", "wallet.json")); err != nil {
		t.Fatalf("COCOON wallet not archived: %v", err)
	}
}

func TestSetupDriverWipeArchivesCustomCocoonDirectory(t *testing.T) {
	dataDir := filepath.Join(t.TempDir(), "data")
	customDir := filepath.Join(t.TempDir(), "custom-cocoon")
	requireWriteFile(t, filepath.Join(customDir, "wallet.json"), []byte("custom-cocoon-secret"))
	d := setupDriver{
		dataDir:          dataDir,
		initialCocoonDir: customDir,
		runnerUpProbe:    func(string) bool { return false },
		cocoonBalanceProbe: func(context.Context) (cocoonBalanceResult, error) {
			return cocoonBalanceResult{}, nil
		},
		activeChannelProbe: func(context.Context) (bool, error) { return false, nil },
	}

	result, err := d.Wipe(context.Background())
	if err != nil {
		t.Fatalf("Wipe: %v", err)
	}
	if _, err := os.Stat(customDir); !os.IsNotExist(err) {
		t.Fatalf("custom COCOON directory still live: %v", err)
	}
	archived := filepath.Join(result.RecoveryDir, "cocoon", "wallet.json")
	if body, err := os.ReadFile(archived); err != nil || string(body) != "custom-cocoon-secret" {
		t.Fatalf("custom COCOON wallet archive = %q, err = %v", body, err)
	}
}

func TestSetupDriverWipeBlocksRunningRuntime(t *testing.T) {
	d := setupDriver{
		dataDir:       filepath.Join(t.TempDir(), "data"),
		runnerUpProbe: func(string) bool { return true },
	}

	_, err := d.Wipe(context.Background())
	if !errors.Is(err, errUnsafeWipe) || !strings.Contains(err.Error(), "runtime is running") {
		t.Fatalf("Wipe error = %v, want running-runtime refusal", err)
	}
}

func requireWriteFile(t *testing.T, path string, body []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, body, 0o600); err != nil {
		t.Fatal(err)
	}
}
