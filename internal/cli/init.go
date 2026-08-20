package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/charmbracelet/huh"
	"github.com/spf13/cobra"

	"github.com/TONresistor/gocoon-agent/internal/config"
	"github.com/TONresistor/gocoon-agent/internal/memory"
	"github.com/TONresistor/gocoon-agent/internal/runner"
	"github.com/TONresistor/gocoon-agent/internal/workspace"
)

func NewInitCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "init",
		Short: "Interactive wizard: bot token, gocoon wallet, channel funding",
		RunE: func(cmd *cobra.Command, args []string) error {
			return runInit(cmd.Context())
		},
	}
}

func runInit(ctx context.Context) error {
	dataDir := config.DefaultDir()
	cocoonDir := filepath.Join(dataDir, "cocoon")
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return err
	}

	redrawSetup(0)

	if hasExistingInstall(dataDir) {
		setupNoteBox(
			"Existing install",
			"An existing gocoon-agent install was detected in:\n\n  "+dataDir+
				"\n\nReset removes all local agent data, including configuration, history, workspace, permissions, access rules, logs, and runtime files.\n\n"+
				"Reset requires empty on-chain balances and no active COCOON channel. Wallet keys are archived for recovery.",
			setupYellow,
		)
		var wipe bool
		if err := wizardForm(
			huh.NewConfirm().
				Title("Wipe and start fresh?").
				Affirmative("Wipe everything").
				Negative("Cancel").
				Value(&wipe),
		).Run(); err != nil {
			return err
		}
		if !wipe {
			return fmt.Errorf("init canceled — manually withdraw with `gocoon-agent withdraw <addr>` if needed, then re-run init")
		}
		existingCfg, loadErr := config.Load(config.DefaultPath())
		if loadErr != nil && !errors.Is(loadErr, config.ErrConfigNotFound) {
			return fmt.Errorf("cannot safely inspect existing config before wipe: %w", loadErr)
		}
		if errors.Is(loadErr, config.ErrConfigNotFound) {
			existingCfg = nil
		}
		wipeResult, err := newSetupDriver(dataDir, existingCfg).Wipe(ctx)
		if err != nil {
			return fmt.Errorf("wipe: %w", err)
		}
		setupStatusOK("Previous install wiped clean.")
		if wipeResult.RecoveryDir != "" {
			setupStatusInfo("Wallet recovery archive: " + wipeResult.RecoveryDir)
		}
		fmt.Println()

		if err := os.MkdirAll(dataDir, 0o700); err != nil {
			return err
		}
	}

	var botToken string
	tokenForm := wizardForm(
		huh.NewInput().
			Title("Telegram bot token").
			Description("Get one from @BotFather. We'll validate it via getMe.").
			Value(&botToken).
			Validate(func(s string) error {
				if !strings.Contains(s, ":") {
					return fmt.Errorf("doesn't look like a bot token")
				}
				return nil
			}),
	)
	if err := tokenForm.Run(); err != nil {
		return err
	}
	if err := validateBotToken(ctx, botToken); err != nil {
		return fmt.Errorf("token validation failed: %w", err)
	}
	setSetupStepValue(0, "validated")
	setupStatusOK("Bot token valid")

	redrawSetup(1)
	var adminRaw string
	adminForm := wizardForm(
		huh.NewInput().
			Title("Admin Telegram user ID").
			Description("Only this Telegram user can control the bot. Get your numeric ID from @userinfobot, then paste it here.").
			Placeholder("123456789").
			Value(&adminRaw).
			Validate(func(s string) error {
				_, err := parseAdminChatID(s)
				return err
			}),
	)
	if err := adminForm.Run(); err != nil {
		return err
	}
	adminID, err := parseAdminChatID(adminRaw)
	if err != nil {
		return err
	}
	setSetupStepValue(1, fmt.Sprintf("%d", adminID))
	setupStatusOK("Admin set to " + fmt.Sprintf("%d", adminID))

	redrawSetup(2)
	var tavilyKey string
	tavilyForm := wizardForm(
		huh.NewInput().
			Title("Tavily API key (optional)").
			Description("Powers the web_search and web_fetch tools. Free tier at https://tavily.com (1k requests/month). Leave blank to skip — the bot will still work with the offline tools.").
			Placeholder("tvly-…").
			Value(&tavilyKey).
			Validate(func(s string) error {
				s = strings.TrimSpace(s)
				if s == "" {
					return nil
				}
				if !strings.HasPrefix(s, "tvly-") {
					return fmt.Errorf("expected key to start with \"tvly-\"")
				}
				return nil
			}),
	)
	if err := tavilyForm.Run(); err != nil {
		return err
	}
	tavilyKey = strings.TrimSpace(tavilyKey)
	if tavilyKey != "" {
		setSetupStepValue(2, "enabled")
		setupStatusOK("Tavily key recorded — web_search and web_fetch will be enabled")
	} else {
		setSetupStepValue(2, "skipped")
		setupStatusInfo("Skipped — web tools disabled. Add tavily_api_key later in ~/.gocoon-agent/config.json to enable.")
	}

	redrawSetup(3)
	if err := setupAgentWallet(); err != nil {
		return fmt.Errorf("agent wallet: %w", err)
	}

	redrawSetup(4)
	wsDir := filepath.Join(dataDir, "workspace")
	ws, err := workspace.NewStore(wsDir)
	if err != nil {
		return fmt.Errorf("workspace: %w", err)
	}
	var seeded []string
	if wasSeeded, err := seedWorkspaceFileIfMissing(ws, "SOUL.md", defaultSoulMd); err != nil {
		return err
	} else if wasSeeded {
		seeded = append(seeded, "SOUL.md")
	}
	if wasSeeded, err := seedWorkspaceFileIfMissing(ws, "HEARTBEAT.md", defaultHeartbeatMd); err != nil {
		return err
	} else if wasSeeded {
		seeded = append(seeded, "HEARTBEAT.md")
	}
	if len(seeded) > 0 {
		setupStatusOK("Workspace + " + strings.Join(seeded, " + ") + " seeded at " + wsDir)
	} else {
		setupStatusInfo("Workspace already exists at " + wsDir + " — SOUL.md and HEARTBEAT.md kept.")
	}
	setSetupStepValue(4, wsDir)

	redrawSetup(5)
	if _, err := runner.Extract(dataDir); err != nil {
		return err
	}
	setupStatusOK("Embedded gocoon binaries extracted to " + runner.BinDir(dataDir))

	gocoonBin := runner.GocoonPath(dataDir)
	if err := os.MkdirAll(cocoonDir, 0o700); err != nil {
		return err
	}
	setupStatusInfo("Running `gocoon init`...")
	out, err := runShell(ctx, gocoonBin, "init", "--dir", cocoonDir, "--json")
	if err != nil {
		return fmt.Errorf("gocoon init: %w\n%s", err, out)
	}

	summary, err := parseGocoonInitJSON(out)
	if err != nil {
		setupStatusWarn("Could not parse gocoon init output; raw below:")
		fmt.Println(out)
		return fmt.Errorf("could not extract fund address from gocoon init")
	}
	setSetupStepValue(5, "ready")

	recommendedTON := summary.RecommendedFundingTON
	if recommendedTON == "" {
		recommendedTON = "20"
	}

	setupNoteBox("Back up COCOON wallet",
		"COCOON does not display separate recovery words. Before funding, copy the entire directory offline or to encrypted storage:\n\n  "+cocoonDir+"\n\nwallet.json contains the COCOON wallet secret. Keep this directory private.",
		setupYellow)
	var cocoonBackedUp bool
	if err := wizardForm(
		huh.NewConfirm().
			Title("COCOON wallet backed up?").
			Description("Funding stays disabled until you confirm the COCOON directory is backed up.").
			Affirmative("I backed it up").
			Negative("Cancel").
			Value(&cocoonBackedUp),
	).Run(); err != nil {
		return err
	}
	if !cocoonBackedUp {
		return fmt.Errorf("init canceled: back up the COCOON wallet before funding")
	}

	redrawSetup(6)
	setupFundingBox(recommendedTON, summary.FundAddress)
	var ack bool
	if err := wizardForm(
		huh.NewConfirm().
			Title("Funding sent?").
			Description("Once confirmed, gocoon-agent will wait for the TON transaction on-chain.").
			Affirmative("I sent the GRAM").
			Negative("Cancel").
			Value(&ack),
	).Run(); err != nil {
		return err
	}
	if !ack {
		return fmt.Errorf("init canceled by user")
	}

	setupStatusInfo("Waiting for funding to confirm on-chain...")
	if err := runShellStreaming(ctx, gocoonBin,
		"wallet", "wait-funded",
		"--wallet", summary.WalletPath,
		"--config", summary.ConfigPath,
	); err != nil {
		return fmt.Errorf("wait-funded: %w", err)
	}
	setSetupStepValue(6, recommendedTON+" GRAM")
	setupStatusOK("Wallet funded")

	redrawSetup(7)
	cfg := &config.Config{
		TelegramBotToken:   botToken,
		SystemPrompt:       defaultSystemPrompt,
		HistoryMaxMessages: 20,
		CocoonDataDir:      cocoonDir,
		Model:              "Qwen/Qwen3-32B",
		Providers: config.ProvidersConfig{
			Tavily: config.TavilyConfig{APIKey: tavilyKey},
		},
	}
	if err := config.Save(config.DefaultPath(), cfg); err != nil {
		return err
	}
	setupStatusOK("Config saved to " + config.DefaultPath())

	dbPath := filepath.Join(dataDir, "history.db")
	mem, err := memory.Open(dbPath)
	if err != nil {
		return err
	}
	if err := mem.SetAdminChatID(ctx, adminID); err != nil {
		_ = mem.Close()
		return fmt.Errorf("admin: %w", err)
	}
	_ = mem.Close()
	setupStatusOK("History database initialized")
	setupStatusOK("Admin saved to history database")
	setSetupStepValue(7, "complete")

	clearScreen()
	fmt.Println()
	printCLIBanner()
	fmt.Println()
	setupFinalSummary(config.DefaultPath(), dbPath, wsDir)
	waitForEnter()
	return nil
}
