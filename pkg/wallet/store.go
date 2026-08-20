package wallet

import (
	"crypto/ed25519"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	tonwallet "github.com/xssnick/tonutils-go/ton/wallet"
)

type Stored struct {
	Version   string   `json:"version"`
	Address   string   `json:"address"`
	PublicKey string   `json:"publicKey"`
	Mnemonic  []string `json:"mnemonic"`
	CreatedAt string   `json:"createdAt"`
	Imported  bool     `json:"imported,omitempty"`
}

var ErrNotFound = errors.New("wallet: not found")

func DefaultPath() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ".gocoon-agent/wallet.json"
	}
	return filepath.Join(home, ".gocoon-agent", "wallet.json")
}

func Load(path string) (*Stored, error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("wallet: read %s: %w", path, err)
	}
	var s Stored
	if err := json.Unmarshal(b, &s); err != nil {
		return nil, fmt.Errorf("wallet: parse %s: %w", path, err)
	}
	if len(s.Mnemonic) != 24 {
		return nil, fmt.Errorf("wallet: %s: expected 24-word mnemonic, got %d", path, len(s.Mnemonic))
	}
	return &s, nil
}

func Save(path string, s *Stored) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return fmt.Errorf("wallet: mkdir: %w", err)
	}
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return fmt.Errorf("wallet: write %s: %w", tmp, err)
	}
	if err := os.Rename(tmp, path); err != nil {
		return fmt.Errorf("wallet: rename: %w", err)
	}
	return nil
}

func SaveNew(path string, s *Stored) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return fmt.Errorf("wallet: mkdir: %w", err)
	}
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return fmt.Errorf("wallet: create %s: %w", path, err)
	}
	removeOnError := true
	defer func() {
		_ = f.Close()
		if removeOnError {
			_ = os.Remove(path)
		}
	}()
	n, err := f.Write(b)
	if err != nil {
		return fmt.Errorf("wallet: write %s: %w", path, err)
	}
	if n != len(b) {
		return fmt.Errorf("wallet: write %s: short write", path)
	}
	if err := f.Sync(); err != nil {
		return fmt.Errorf("wallet: sync %s: %w", path, err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("wallet: close %s: %w", path, err)
	}
	removeOnError = false
	return nil
}

func Generate(networkID int32) (*Stored, error) {
	seed := tonwallet.NewSeed()
	return fromSeed(seed, networkID, false)
}

func Import(words []string, networkID int32) (*Stored, error) {
	if len(words) != 24 {
		return nil, fmt.Errorf("wallet: expected 24 words, got %d", len(words))
	}
	for i, w := range words {
		if strings.TrimSpace(w) == "" {
			return nil, fmt.Errorf("wallet: word %d is empty", i+1)
		}
	}
	return fromSeed(words, networkID, true)
}

func fromSeed(seed []string, networkID int32, imported bool) (*Stored, error) {

	w, err := tonwallet.FromSeedWithOptions(nil, seed, tonwallet.ConfigV5R1Final{NetworkGlobalID: networkID})
	if err != nil {
		return nil, fmt.Errorf("wallet: derive V5R1: %w", err)
	}
	pubKey, _ := w.PrivateKey().Public().(ed25519.PublicKey)
	return &Stored{
		Version:   "v5r1",
		Address:   w.WalletAddress().Bounce(true).String(),
		PublicKey: hex.EncodeToString(pubKey),
		Mnemonic:  seed,
		CreatedAt: time.Now().UTC().Format(time.RFC3339),
		Imported:  imported,
	}, nil
}

func (s *Stored) Redacted() string {
	pk := s.PublicKey
	if len(pk) > 12 {
		pk = pk[:6] + "…" + pk[len(pk)-6:]
	}
	src := "generated"
	if s.Imported {
		src = "imported"
	}
	return fmt.Sprintf("%s wallet %s (pubkey %s, created %s, %s)",
		s.Version, s.Address, pk, s.CreatedAt, src)
}
