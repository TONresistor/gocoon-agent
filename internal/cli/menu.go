package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/charmbracelet/huh"

	"github.com/TONresistor/gocoon-agent/internal/config"
	"github.com/TONresistor/gocoon-agent/internal/localsettings"
	appruntime "github.com/TONresistor/gocoon-agent/internal/runtime"
	"github.com/TONresistor/gocoon-agent/internal/tools"
	"github.com/TONresistor/gocoon-agent/internal/tools/permissions"
)

type menuController struct {
	dataDir string

	mu      sync.RWMutex
	owned   *appruntime.OwnedService
	bot     *BotRuntime
	logFile *os.File
}

func newMenuController() *menuController {
	return &menuController{dataDir: config.DefaultDir()}
}

func (c *menuController) Start(ctx context.Context) error {
	c.mu.Lock()
	if c.owned != nil {
		state := c.owned.Status().State
		c.mu.Unlock()
		if state == appruntime.StateRunning || state == appruntime.StateStarting {
			return appruntime.ErrAlreadyRunning
		}
		return errors.New("runtime must be stopped before starting again")
	}
	c.mu.Unlock()

	cfg, err := config.Load(config.DefaultPath())
	if errors.Is(err, config.ErrConfigNotFound) {
		return fmt.Errorf("config not found at %s; open Setup first", config.DefaultPath())
	}
	if err != nil {
		return err
	}
	logFile, logWriter, _, err := openRunLog(c.dataDir, false)
	if err != nil {
		return err
	}
	logger := slog.New(slog.NewTextHandler(logWriter, &slog.HandlerOptions{Level: slog.LevelInfo}))
	botRuntime := NewBotRuntime(cfg, RunOptions{}, nil, logger, logWriter)
	service := appruntime.New(appruntime.Config{Runtime: botRuntime, LogCapacity: 256})
	owned := appruntime.NewOwnedService(service, filepath.Join(c.dataDir, "runtime.lock"))

	c.mu.Lock()
	c.owned = owned
	c.bot = botRuntime
	c.logFile = logFile
	c.mu.Unlock()

	if err := owned.Start(ctx); err != nil {
		c.cleanupRuntime()
		return err
	}
	return nil
}

func (c *menuController) Stop(ctx context.Context) error {
	c.mu.RLock()
	owned := c.owned
	c.mu.RUnlock()
	if owned == nil {
		return appruntime.ErrNotRunning
	}
	if err := owned.Stop(ctx); err != nil {
		if owned.Status().State == appruntime.StateError {
			c.cleanupRuntime()
		}
		return err
	}
	c.cleanupRuntime()
	return nil
}

func (c *menuController) Restart(ctx context.Context) error {
	if err := c.Stop(ctx); err != nil && !errors.Is(err, appruntime.ErrNotRunning) {
		return err
	}
	return c.Start(ctx)
}

func (c *menuController) Close() error {
	if c.isRunning() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		_ = c.Stop(ctx)
		cancel()
		return nil
	}
	c.cleanupRuntime()
	return nil
}

func (c *menuController) isRunning() bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if c.owned == nil {
		return false
	}
	state := c.owned.Status().State
	return state == appruntime.StateRunning || state == appruntime.StateStarting
}

func (c *menuController) statusLine() string {
	c.mu.RLock()
	owned := c.owned
	botRuntime := c.bot
	c.mu.RUnlock()
	if owned == nil {
		return "Agent: stopped"
	}
	status := owned.Status()
	label := "Agent: " + string(status.State)
	if botRuntime != nil && botRuntime.Username() != "" {
		label += " · @" + botRuntime.Username()
	}
	if status.LastError != "" {
		label += " · " + status.LastError
	}
	return label
}

func (c *menuController) cleanupRuntime() {
	c.mu.Lock()
	owned := c.owned
	logFile := c.logFile
	c.owned = nil
	c.bot = nil
	c.logFile = nil
	c.mu.Unlock()
	if owned != nil {
		_ = owned.Close()
	}
	if logFile != nil {
		_ = logFile.Close()
	}
}

func RunInteractive(ctx context.Context) error {
	ctx, stopSignals := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stopSignals()

	if _, err := config.Load(config.DefaultPath()); errors.Is(err, config.ErrConfigNotFound) {
		if err := runInit(ctx); err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return err
		}
	}

	controller := newMenuController()
	defer func() { _ = controller.Close() }()

	for {
		if ctx.Err() != nil {
			return nil
		}
		clearScreen()
		options := make([]huh.Option[string], 0, 10)
		if controller.isRunning() {
			options = append(options,
				huh.NewOption("Stop agent", "stop"),
				huh.NewOption("Restart agent", "restart"),
			)
		} else {
			options = append(options, huh.NewOption("Start agent", "start"))
		}
		options = append(options,
			huh.NewOption("Setup & settings", "settings"),
			huh.NewOption("Access", "access"),
			huh.NewOption("Tools", "tools"),
			huh.NewOption("Advanced", "advanced"),
			huh.NewOption("Wallet & usage", "wallet"),
			huh.NewOption("Logs", "logs"),
			huh.NewOption("Doctor", "doctor"),
			huh.NewOption("Quit", "quit"),
		)

		choice, err := chooseMain(ctx, controller.statusLine(), options...)
		if errors.Is(err, huh.ErrUserAborted) {
			return nil
		}
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return err
		}
		if choice == "quit" {
			return nil
		}
		if err := runMenuChoice(ctx, controller, choice); err != nil {
			if ctx.Err() != nil {
				return nil
			}
			fmt.Fprintln(os.Stderr, setupErrStyle.Render("error: "+err.Error()))
			waitForEnter()
		}
	}
}

func choose(ctx context.Context, title string, options ...huh.Option[string]) (string, error) {
	var value string
	err := setupForm(huh.NewSelect[string]().Title(title).Options(options...).Value(&value)).RunWithContext(ctx)
	return value, err
}

func chooseMain(ctx context.Context, status string, options ...huh.Option[string]) (string, error) {
	var value string
	err := setupForm(
		huh.NewNote().Title(setupDimStyle.Render(status)),
		huh.NewSelect[string]().Title("Choose an action").Options(options...).Value(&value),
	).RunWithContext(ctx)
	return value, err
}

func runMenuChoice(ctx context.Context, controller *menuController, choice string) error {
	switch choice {
	case "start":
		fmt.Println(setupDimStyle.Render("Starting agent..."))
		return controller.Start(ctx)
	case "stop":
		stopCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		return controller.Stop(stopCtx)
	case "restart":
		fmt.Println(setupDimStyle.Render("Restarting agent..."))
		return controller.Restart(ctx)
	case "settings":
		return runSettingsMenu(ctx, controller)
	case "access":
		return runAccessMenu(ctx, controller)
	case "tools":
		return runToolsMenu(ctx, controller)
	case "advanced":
		return runAdvancedMenu(ctx, controller)
	case "wallet":
		return runWalletMenu(ctx, controller)
	case "logs":
		fmt.Println(tailFile(filepath.Join(controller.dataDir, "logs", "gocoon-agent.log"), 64*1024, 200))
		waitForEnter()
		return nil
	case "doctor":
		err := runDoctor(ctx)
		waitForEnter()
		return err
	default:
		return fmt.Errorf("unknown menu choice %q", choice)
	}
}

func runSettingsMenu(ctx context.Context, controller *menuController) error {
	for {
		choice, err := choose(ctx, "Setup & settings",
			huh.NewOption("Edit agent settings", "edit"),
			huh.NewOption("Run setup wizard", "setup"),
			huh.NewOption("Back", "back"),
		)
		if errors.Is(err, huh.ErrUserAborted) || choice == "back" {
			return nil
		}
		if err != nil {
			return err
		}
		switch choice {
		case "edit":
			err = runPausedAction(ctx, controller, true, editConfigForm)
		case "setup":
			return runPausedAction(ctx, controller, false, func() error { return runInit(ctx) })
		}
		if err != nil {
			return err
		}
	}
}

func runAccessMenu(ctx context.Context, controller *menuController) error {
	for {
		choice, err := choose(ctx, "Access",
			huh.NewOption("Edit access policy", "policy"),
			huh.NewOption("Edit trusted users", "trusted"),
			huh.NewOption("Back", "back"),
		)
		if errors.Is(err, huh.ErrUserAborted) || choice == "back" {
			return nil
		}
		if err != nil {
			return err
		}
		switch choice {
		case "policy":
			err = runPausedAction(ctx, controller, true, editAccessForm)
		case "trusted":
			err = runPausedAction(ctx, controller, true, editTrustedUsersForm)
		}
		if err != nil {
			return err
		}
	}
}

func runToolsMenu(ctx context.Context, controller *menuController) error {
	for {
		registry, err := permissions.Load(toolsJSONPath())
		if err != nil {
			return err
		}
		provider, err := choose(ctx, "Tools", toolProviderMenuOptions(registry)...)
		if errors.Is(err, huh.ErrUserAborted) || provider == toolMenuBack {
			return nil
		}
		if err != nil {
			return err
		}
		providerID := tools.ProviderID(provider)
		if provider == toolMenuAll {
			providerID = ""
		}
		if err := runToolProviderMenu(ctx, controller, providerID); err != nil {
			return err
		}
	}
}

const (
	toolMenuAll  = "__all__"
	toolMenuBack = "__back__"
)

func toolProviderMenuOptions(registry *permissions.Registry) []huh.Option[string] {
	type providerCount struct {
		total   int
		enabled int
	}
	counts := map[tools.ProviderID]providerCount{}
	allEnabled := 0
	for _, row := range registry.All() {
		provider := tools.ProviderForTool(row.Name)
		count := counts[provider]
		count.total++
		if row.Perm.Enabled {
			count.enabled++
			allEnabled++
		}
		counts[provider] = count
	}
	options := make([]huh.Option[string], 0, len(counts)+2)
	for _, provider := range tools.Providers() {
		count := counts[provider.ID]
		if count.total == 0 {
			continue
		}
		label := fmt.Sprintf("%s · %d/%d enabled", provider.Label, count.enabled, count.total)
		options = append(options, huh.NewOption(label, string(provider.ID)))
	}
	options = append(options,
		huh.NewOption(fmt.Sprintf("All tools · %d/%d enabled", allEnabled, len(registry.All())), toolMenuAll),
		huh.NewOption("Back", toolMenuBack),
	)
	return options
}

func runToolProviderMenu(ctx context.Context, controller *menuController, provider tools.ProviderID) error {
	for {
		registry, err := permissions.Load(toolsJSONPath())
		if err != nil {
			return err
		}
		name, err := choose(ctx, toolProviderTitle(provider), toolMenuOptions(registry, provider)...)
		if errors.Is(err, huh.ErrUserAborted) || name == toolMenuBack {
			return nil
		}
		if err != nil {
			return err
		}
		if err := runPausedAction(ctx, controller, true, func() error { return editToolForm(name) }); err != nil {
			return err
		}
	}
}

func toolProviderTitle(provider tools.ProviderID) string {
	if provider == "" {
		return "All tools"
	}
	for _, item := range tools.Providers() {
		if item.ID == provider {
			return item.Label
		}
	}
	return "Other"
}

func toolMenuOptions(registry *permissions.Registry, provider tools.ProviderID) []huh.Option[string] {
	rows := registry.All()
	options := make([]huh.Option[string], 0, len(rows)+1)
	for _, row := range rows {
		if provider != "" && tools.ProviderForTool(row.Name) != provider {
			continue
		}
		state := "disabled"
		if row.Perm.Enabled {
			state = "enabled"
		}
		options = append(options, huh.NewOption(row.Name+" · "+state, row.Name))
	}
	return append(options, huh.NewOption("Back", toolMenuBack))
}

func runAdvancedMenu(ctx context.Context, controller *menuController) error {
	for {
		choice, err := choose(ctx, "Advanced",
			huh.NewOption("Voice", "voice"),
			huh.NewOption("Secretary", "secretary"),
			huh.NewOption("Group moderation", "moderation"),
			huh.NewOption("Back", "back"),
		)
		if errors.Is(err, huh.ErrUserAborted) || choice == "back" {
			return nil
		}
		if err != nil {
			return err
		}
		switch choice {
		case "voice":
			err = runPausedAction(ctx, controller, true, editVoiceForm)
		case "secretary":
			err = runPausedAction(ctx, controller, true, editSecretaryForm)
		case "moderation":
			err = runPausedAction(ctx, controller, true, editModerationForm)
		}
		if err != nil {
			return err
		}
	}
}

func runWalletMenu(ctx context.Context, controller *menuController) error {
	for {
		choice, err := choose(ctx, "Wallet & usage",
			huh.NewOption("Wallet info", "info"),
			huh.NewOption("Channel usage", "usage"),
			huh.NewOption("Top up channel", "topup"),
			huh.NewOption("Generate wallet", "generate"),
			huh.NewOption("Import wallet", "import"),
			huh.NewOption("Withdraw everything", "withdraw"),
			huh.NewOption("Back", "back"),
		)
		if errors.Is(err, huh.ErrUserAborted) || choice == "back" {
			return nil
		}
		if err != nil {
			return err
		}
		switch choice {
		case "info":
			err = walletInfo(ctx, false)
		case "usage":
			var usage *channelUsage
			usage, err = collectUsage(ctx)
			if err == nil {
				printUsage(os.Stdout, usage)
			}
		case "topup":
			err = topupForm(ctx)
		case "generate":
			err = walletGenerate()
		case "import":
			err = walletImport()
		case "withdraw":
			err = runStoppedAction(ctx, controller, func() error { return withdrawForm(ctx) })
		}
		if err != nil {
			return err
		}
		if choice == "info" || choice == "usage" || choice == "generate" || choice == "import" {
			waitForEnter()
		}
	}
}

func runStoppedAction(ctx context.Context, controller *menuController, action func() error) error {
	if controller.isRunning() {
		var confirmed bool
		if err := setupForm(huh.NewConfirm().Title("Stop the agent before continuing?").Description("This operation cannot run while the agent owns the COCOON runtime.").Affirmative("Stop agent").Negative("Cancel").Value(&confirmed)).RunWithContext(ctx); err != nil {
			return err
		}
		if !confirmed {
			return nil
		}
		stopCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		err := controller.Stop(stopCtx)
		cancel()
		if err != nil {
			return err
		}
	}
	return action()
}

func runPausedAction(ctx context.Context, controller *menuController, rollback bool, action func() error) error {
	wasRunning := controller.isRunning()
	if wasRunning {
		var confirmed bool
		if err := setupForm(huh.NewConfirm().Title("Pause the agent and apply changes?").Affirmative("Pause and continue").Negative("Cancel").Value(&confirmed)).RunWithContext(ctx); err != nil {
			return err
		}
		if !confirmed {
			return nil
		}
		stopCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		err := controller.Stop(stopCtx)
		cancel()
		if err != nil {
			return err
		}
	}
	var previous []fileState
	var err error
	if rollback {
		previous, err = captureMenuState(config.DefaultDir())
		if err != nil {
			if wasRunning {
				_ = controller.Start(ctx)
			}
			return err
		}
	}
	if err := action(); err != nil {
		if rollback {
			_ = restoreMenuState(previous)
		}
		if wasRunning {
			_ = controller.Start(ctx)
		}
		return err
	}
	if wasRunning {
		if err := controller.Start(ctx); err != nil {
			if !rollback {
				return err
			}
			restoreErr := restoreMenuState(previous)
			restartErr := controller.Start(ctx)
			if restoreErr != nil || restartErr != nil {
				return fmt.Errorf("new settings failed to start: %v; rollback: %v; previous runtime restart: %v", err, restoreErr, restartErr)
			}
			return fmt.Errorf("changes were rolled back because the agent could not restart: %w", err)
		}
	}
	return nil
}

type fileState struct {
	path   string
	body   []byte
	exists bool
}

func captureMenuState(dataDir string) ([]fileState, error) {
	paths := []string{
		config.DefaultPath(),
		filepath.Join(dataDir, "history.db"),
		filepath.Join(dataDir, "access.json"),
		filepath.Join(dataDir, "allowlist.json"),
		filepath.Join(dataDir, "moderation.json"),
		filepath.Join(dataDir, "voice.json"),
		filepath.Join(dataDir, "secretary.json"),
		filepath.Join(dataDir, "tools.json"),
		filepath.Join(dataDir, "workspace", "SECRETARY.md"),
	}
	states := make([]fileState, 0, len(paths))
	for _, path := range paths {
		body, err := os.ReadFile(path)
		switch {
		case err == nil:
			states = append(states, fileState{path: path, body: body, exists: true})
		case errors.Is(err, os.ErrNotExist):
			states = append(states, fileState{path: path})
		default:
			return nil, err
		}
	}
	return states, nil
}

func restoreMenuState(states []fileState) error {
	var problems []string
	for _, state := range states {
		if state.exists {
			if err := localsettings.WriteAtomic(state.path, state.body); err != nil {
				problems = append(problems, err.Error())
			}
			continue
		}
		if err := os.Remove(state.path); err != nil && !errors.Is(err, os.ErrNotExist) {
			problems = append(problems, err.Error())
		}
	}
	if len(problems) > 0 {
		return errors.New(strings.Join(problems, "; "))
	}
	return nil
}

func tailFile(path string, maxBytes int64, maxLines int) string {
	file, err := os.Open(path)
	if err != nil {
		return "No logs yet."
	}
	defer func() { _ = file.Close() }()
	info, err := file.Stat()
	if err != nil {
		return "Unable to read logs: " + err.Error()
	}
	start := info.Size() - maxBytes
	if start < 0 {
		start = 0
	}
	if _, err := file.Seek(start, io.SeekStart); err != nil {
		return "Unable to read logs: " + err.Error()
	}
	body, err := io.ReadAll(file)
	if err != nil {
		return "Unable to read logs: " + err.Error()
	}
	lines := strings.Split(string(body), "\n")
	if start > 0 && len(lines) > 0 {
		lines = lines[1:]
	}
	if len(lines) > maxLines {
		lines = lines[len(lines)-maxLines:]
	}
	return strings.Join(lines, "\n")
}
