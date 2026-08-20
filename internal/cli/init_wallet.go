package cli

import (
	"fmt"
	"os"
	"strings"

	"github.com/charmbracelet/huh"

	"github.com/TONresistor/gocoon-agent/pkg/wallet"
)

func setupAgentWallet() error {
	path := wallet.DefaultPath()
	if _, err := os.Stat(path); err == nil {
		setupStatusInfo("Agent wallet already exists at " + path + " — keeping it.")
		stored, err := wallet.Load(path)
		if err == nil {
			setupStatusInfo("address: " + stored.Address)
			setSetupStepValue(3, setupShortValue(stored.Address))
		}
		return nil
	}

	const (
		choiceGenerate = "Generate a fresh 24-word mnemonic (recommended)"
		choiceImport   = "Import an existing 24-word mnemonic"
	)
	var choice string
	if err := wizardForm(
		huh.NewSelect[string]().
			Title("Agent TON wallet").
			Description("This wallet is separate from the COCOON inference wallet. The agent can read its balance and send GRAM via tools.").
			Options(huh.NewOption(choiceGenerate, choiceGenerate), huh.NewOption(choiceImport, choiceImport)).
			Value(&choice),
	).Run(); err != nil {
		return err
	}

	var stored *wallet.Stored
	switch choice {
	case choiceGenerate:
		s, err := wallet.Generate(wallet.MainnetGlobalID)
		if err != nil {
			return err
		}
		stored = s
		setupStatusOK("Fresh wallet generated")
		setupStatusInfo("address: " + stored.Address)
		setupNoteBox(
			"Save this mnemonic",
			"These 24 words are shown once and cannot be recovered if lost.\n\n"+setupMnemonicBlock(stored.Mnemonic),
			setupRed,
		)
		var ack bool
		if err := wizardForm(
			huh.NewConfirm().
				Title("Got your mnemonic written down somewhere safe?").
				Affirmative("Yes, continue").
				Negative("Cancel").
				Value(&ack),
		).Run(); err != nil {
			return err
		}
		if !ack {
			return fmt.Errorf("init canceled by user")
		}
	case choiceImport:
		var raw string
		if err := wizardForm(
			huh.NewText().
				Title("Paste your 24-word mnemonic").
				Description("Words separated by spaces or newlines.").
				Value(&raw).
				Validate(func(s string) error {
					if len(strings.Fields(s)) != 24 {
						return fmt.Errorf("expected 24 words, got %d", len(strings.Fields(s)))
					}
					return nil
				}),
		).Run(); err != nil {
			return err
		}
		s, err := wallet.Import(strings.Fields(raw), wallet.MainnetGlobalID)
		if err != nil {
			return err
		}
		stored = s
		setupStatusOK("Wallet imported")
		setupStatusInfo("address: " + stored.Address)
	default:
		return fmt.Errorf("agent wallet: no choice selected")
	}

	if err := wallet.SaveNew(path, stored); err != nil {
		return err
	}
	setSetupStepValue(3, setupShortValue(stored.Address))
	setupStatusOK("Wallet saved to " + path + " (mode 0600)")
	return nil
}
