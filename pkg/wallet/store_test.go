package wallet

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func TestGenerateProducesValidStored(t *testing.T) {
	s, err := Generate(MainnetGlobalID)
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	if len(s.Mnemonic) != 24 {
		t.Fatalf("expected 24 words, got %d", len(s.Mnemonic))
	}
	if s.Version != "v5r1" {
		t.Errorf("version = %q", s.Version)
	}
	if !strings.HasPrefix(s.Address, "EQ") {
		t.Errorf("expected bounceable EQ... address, got %q", s.Address)
	}
	if len(s.PublicKey) != 64 {
		t.Errorf("pubkey hex length = %d, want 64", len(s.PublicKey))
	}
	if s.Imported {
		t.Errorf("Generate should set Imported=false")
	}
}

func TestSaveLoadRoundtrip(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "wallet.json")
	original, err := Generate(MainnetGlobalID)
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	if err := Save(path, original); err != nil {
		t.Fatalf("Save: %v", err)
	}
	loaded, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if loaded.Address != original.Address || loaded.PublicKey != original.PublicKey {
		t.Errorf("roundtrip mismatch")
	}
	if strings.Join(loaded.Mnemonic, " ") != strings.Join(original.Mnemonic, " ") {
		t.Errorf("mnemonic mismatch")
	}
}

func TestSaveNewConcurrentHasExactlyOneMatchingWinner(t *testing.T) {
	path := filepath.Join(t.TempDir(), "wallet.json")
	first, err := Generate(MainnetGlobalID)
	if err != nil {
		t.Fatal(err)
	}
	second, err := Generate(MainnetGlobalID)
	if err != nil {
		t.Fatal(err)
	}
	candidates := []*Stored{first, second}
	type result struct {
		stored *Stored
		err    error
	}
	start := make(chan struct{})
	results := make(chan result, len(candidates))
	var wg sync.WaitGroup
	for _, candidate := range candidates {
		candidate := candidate
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			results <- result{stored: candidate, err: SaveNew(path, candidate)}
		}()
	}
	close(start)
	wg.Wait()
	close(results)

	var winner *Stored
	losers := 0
	for got := range results {
		if got.err == nil {
			if winner != nil {
				t.Fatal("more than one SaveNew call succeeded")
			}
			winner = got.stored
			continue
		}
		if !errors.Is(got.err, os.ErrExist) {
			t.Fatalf("loser error = %v, want os.ErrExist", got.err)
		}
		losers++
	}
	if winner == nil || losers != 1 {
		t.Fatalf("winner=%v losers=%d", winner, losers)
	}
	loaded, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Address != winner.Address || strings.Join(loaded.Mnemonic, " ") != strings.Join(winner.Mnemonic, " ") {
		t.Fatal("stored wallet does not match the successful SaveNew caller")
	}
}

func TestLoadNotFound(t *testing.T) {
	_, err := Load(filepath.Join(t.TempDir(), "missing.json"))
	if err != ErrNotFound {
		t.Errorf("expected ErrNotFound, got %v", err)
	}
}

func TestImportValidatesWordCount(t *testing.T) {
	_, err := Import([]string{"foo", "bar"}, MainnetGlobalID)
	if err == nil {
		t.Fatal("expected error for 2-word mnemonic")
	}
}

func TestImportSameSeedGivesSameAddress(t *testing.T) {
	a, err := Generate(MainnetGlobalID)
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	b, err := Import(a.Mnemonic, MainnetGlobalID)
	if err != nil {
		t.Fatalf("Import: %v", err)
	}
	if a.Address != b.Address {
		t.Errorf("same seed must give same address: %s vs %s", a.Address, b.Address)
	}
	if !b.Imported {
		t.Error("Import should set Imported=true")
	}
}

func TestRedactedDoesNotLeakMnemonic(t *testing.T) {
	s, _ := Generate(MainnetGlobalID)
	r := s.Redacted()

	full := strings.Join(s.Mnemonic, " ")
	if strings.Contains(r, full) {
		t.Fatalf("Redacted leaks the full mnemonic phrase: %s", r)
	}

	for i := 0; i <= len(s.Mnemonic)-3; i++ {
		window := strings.Join(s.Mnemonic[i:i+3], " ")
		if strings.Contains(r, window) {
			t.Fatalf("Redacted leaks 3-word mnemonic window %q: %s", window, r)
		}
	}
}
