package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/TONresistor/gocoon-agent/internal/config"
	"github.com/TONresistor/gocoon-agent/internal/memory"
	"github.com/TONresistor/gocoon-agent/internal/runner"
	"github.com/TONresistor/gocoon-agent/pkg/wallet"
)

const doctorWalletGuardNano = uint64(2_000_000_000)

func NewDoctorCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "doctor",
		Short: "Diagnose a stuck or misconfigured gocoon-agent install",
		RunE: func(cmd *cobra.Command, args []string) error {
			return runDoctor(cmd.Context())
		},
	}
}

func runDoctor(ctx context.Context) error {
	dataDir := config.DefaultDir()

	printCLIBanner()
	fmt.Println()
	fmt.Println(setupTitleStyle.Render("doctor"))
	fmt.Println()

	cfg, err := config.Load(config.DefaultPath())
	if err != nil {
		fmt.Println(setupErrStyle.Render("✗ config not found — run `gocoon-agent init` first"))
		return nil
	}
	fmt.Println(okStyle.Render("✓ config loaded: " + config.DefaultPath()))
	cocoonDir, err := config.ExpandHome(cfg.CocoonDataDir)
	if err != nil {
		fmt.Println(setupErrStyle.Render("✗ invalid cocoon_data_dir: " + err.Error()))
		return nil
	}
	cocoonWalletPath, clientCfgPath, tonCfg, err := cocoonFilePaths(cocoonDir)
	if err != nil {
		fmt.Println(setupErrStyle.Render("✗ invalid cocoon_data_dir: " + err.Error()))
		return nil
	}

	if _, err := runner.Extract(dataDir); err != nil {
		fmt.Println(setupErrStyle.Render("✗ gocoon binaries unavailable: " + err.Error()))
	} else {
		fmt.Println(okStyle.Render("✓ gocoon binaries at " + runner.BinDir(dataDir)))
	}

	if _, err := os.Stat(cocoonWalletPath); err == nil {
		gocoonBin := runner.GocoonPath(dataDir)
		bctx, cancel := context.WithTimeout(ctx, 15*time.Second)
		bal, balErr := readCocoonBalanceNano(bctx, cocoonWalletPath, clientCfgPath, gocoonBin)
		cancel()
		if balErr != nil {
			fmt.Println(warnStyle.Render("! cocoon_wallet balance unreadable: " + balErr.Error()))
		} else {
			balTON := formatNanoTONUint(bal)
			switch {
			case bal < doctorWalletGuardNano:
				fmt.Println(setupErrStyle.Render(fmt.Sprintf(
					"✗ cocoon_wallet %s GRAM — BELOW the 2 GRAM V5R1 guard. Every owner op will throw 1035. Top up the cocoon_wallet (NOT the client_sc).",
					balTON)))
			case bal < doctorWalletGuardNano+500_000_000:
				fmt.Println(warnStyle.Render(fmt.Sprintf(
					"! cocoon_wallet %s GRAM — close to the 2 GRAM guard. Top up soon to avoid getting stuck.",
					balTON)))
			default:
				fmt.Println(okStyle.Render(fmt.Sprintf("✓ cocoon_wallet balance %s GRAM", balTON)))
			}
		}
	} else {
		fmt.Println(warnStyle.Render("! cocoon wallet.json not found (run `gocoon-agent init`)"))
	}

	stored, err := wallet.Load(wallet.DefaultPath())
	if err == nil {
		if _, statErr := os.Stat(tonCfg); statErr == nil {
			wctx, cancel := context.WithTimeout(ctx, 15*time.Second)
			cli, clErr := wallet.NewClient(wctx, tonCfg, stored)
			if clErr == nil {
				bal, balErr := cli.GetBalance(wctx)
				if balErr == nil {
					fmt.Println(infoStyle.Render(fmt.Sprintf(
						"  agent_wallet %s GRAM at %s",
						formatTONNano(bal), stored.Address)))
				}
			}
			cancel()
		}
	}

	logPath := filepath.Join(dataDir, "logs", "gocoon-agent.log")
	if n, err := countRecentLogPattern(logPath, "exitcode=1035", 10*time.Minute); err == nil && n > 0 {
		fmt.Println(setupErrStyle.Render(fmt.Sprintf(
			"✗ %d recent exitcode=1035 errors in %s (last 10 min) — cocoon_wallet likely stuck below 2 GRAM",
			n, logPath)))
	}

	if cfg.TelegramBotToken == "" {
		fmt.Println(setupErrStyle.Render("✗ telegram_bot_token empty — `gocoon-agent start` will refuse to launch"))
	} else {
		gmCtx, gmCancel := context.WithTimeout(ctx, 5*time.Second)
		username, gmErr := probeTelegramToken(gmCtx, cfg.TelegramBotToken)
		gmCancel()
		switch {
		case gmErr != nil:
			fmt.Println(setupErrStyle.Render("✗ telegram getMe failed: " + gmErr.Error()))
		case username == "":
			fmt.Println(warnStyle.Render("! telegram getMe returned no username — token may be wrong"))
		default:
			fmt.Println(okStyle.Render("✓ telegram bot reachable as @" + username))
		}
	}

	if adminID, ok, adminErr := probeAdminChatID(ctx, dataDir); adminErr != nil {
		fmt.Println(warnStyle.Render("! admin chat_id lookup failed: " + adminErr.Error()))
	} else if !ok {
		fmt.Println(setupErrStyle.Render("✗ admin chat_id not configured — run `gocoon-agent admin set <chat_id>`"))
	} else {
		fmt.Println(okStyle.Render(fmt.Sprintf("✓ admin chat_id configured (%d)", adminID)))
	}

	workspaceRoot := filepath.Join(dataDir, "workspace")
	if info, err := os.Stat(workspaceRoot); err != nil || !info.IsDir() {
		fmt.Println(warnStyle.Render("! workspace directory missing — SOUL.md and workspace tools will be disabled"))
	} else {
		fmt.Println(okStyle.Render("✓ workspace directory present"))
	}

	if _, err := os.Stat(clientCfgPath); err != nil {
		fmt.Println(setupErrStyle.Render("✗ COCOON client-config.json missing at " + clientCfgPath))
	} else {
		fmt.Println(okStyle.Render("✓ COCOON client-config.json present"))
	}

	checkFilePerms(config.DefaultPath(), 0o600)
	checkFilePerms(cocoonWalletPath, 0o600)
	checkFilePerms(wallet.DefaultPath(), 0o600)

	if free, who := portFree("127.0.0.1:10000"); !free {
		fmt.Println(warnStyle.Render("! 127.0.0.1:10000 busy: " + who + " — `gocoon-agent start` may fail"))
	} else {
		fmt.Println(okStyle.Render("✓ 127.0.0.1:10000 free (COCOON control plane)"))
	}

	if strings.TrimSpace(cfg.Providers.Tavily.APIKey) == "" {
		fmt.Println(infoStyle.Render("  Tavily API key empty — web_search / web_fetch tools disabled"))
	} else {
		fmt.Println(okStyle.Render("✓ Tavily API key configured"))
	}

	fmt.Println()
	return nil
}

func probeTelegramToken(ctx context.Context, token string) (string, error) {
	return probeTelegramTokenWithClient(ctx, token, http.DefaultClient)
}

func probeTelegramTokenWithClient(ctx context.Context, token string, client *http.Client) (string, error) {
	endpoint := "https://api.telegram.org/bot" + url.PathEscape(token) + "/getMe"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return "", err
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", sanitizeHTTPTransportError("telegram getMe", err)
	}
	defer func() { _ = resp.Body.Close() }()
	var env struct {
		OK     bool `json:"ok"`
		Result struct {
			Username string `json:"username"`
		} `json:"result"`
		Description string `json:"description"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&env); err != nil {
		return "", fmt.Errorf("decode getMe: %w", err)
	}
	if !env.OK {
		return "", fmt.Errorf("getMe rejected: %s", env.Description)
	}
	return env.Result.Username, nil
}

func sanitizeHTTPTransportError(operation string, err error) error {
	for {
		var urlErr *url.Error
		if !errors.As(err, &urlErr) || urlErr.Err == nil || urlErr.Err == err {
			break
		}
		err = urlErr.Err
	}
	return fmt.Errorf("%s: %w", operation, err)
}

func probeAdminChatID(ctx context.Context, dataDir string) (int64, bool, error) {
	mem, err := memory.Open(filepath.Join(dataDir, "history.db"))
	if err != nil {
		return 0, false, err
	}
	defer func() { _ = mem.Close() }()
	return mem.GetAdminChatID(ctx)
}

func checkFilePerms(path string, want os.FileMode) {
	if path == "" {
		return
	}
	info, err := os.Stat(path)
	if err != nil {

		return
	}
	got := info.Mode().Perm()
	if got&^want != 0 {
		fmt.Println(warnStyle.Render(fmt.Sprintf(
			"! %s mode is %o (group/world bits set) — tighten with `chmod %o %s`",
			path, got, want, path)))
	}
}

func portFree(addr string) (bool, string) {
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return false, err.Error()
	}
	_ = ln.Close()
	return true, ""
}

func formatNanoTONUint(nano uint64) string {
	b := new(big.Int).SetUint64(nano)
	return formatTONNano(b)
}

func countRecentLogPattern(path, pattern string, window time.Duration) (int, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return 0, err
	}
	cutoff := time.Now().Add(-window)
	n := 0
	for _, line := range strings.Split(string(data), "\n") {
		if !strings.Contains(line, pattern) {
			continue
		}

		const prefix = "time="
		i := strings.Index(line, prefix)
		if i < 0 {
			continue
		}
		end := i + len(prefix) + 25
		if end > len(line) {
			end = len(line)
		}
		tsStr := strings.TrimSpace(line[i+len(prefix) : end])

		if sp := strings.IndexAny(tsStr, " \t"); sp > 0 {
			tsStr = tsStr[:sp]
		}
		ts, err := time.Parse(time.RFC3339, tsStr)
		if err != nil {
			continue
		}
		if ts.After(cutoff) {
			n++
		}
	}
	return n, nil
}
