package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"strings"
	"time"
)

var errNoActiveCocoonChannel = errors.New("no active COCOON channel")
var tonapiBaseURL = "https://tonapi.io/v2"

const (
	cocoonChannelActive  = uint8(0)
	cocoonChannelClosing = uint8(1)
	cocoonChannelClosed  = uint8(2)
)

type cocoonChannelInfo struct {
	State     uint8  `json:"state"`
	StateName string `json:"state_name"`
}

func (i cocoonChannelInfo) active() bool {
	return i.State != cocoonChannelClosed
}

func readCocoonWalletAddress(walletPath, clientCfgPath string) (string, error) {
	gocoonBin, err := ensureGocoonExtracted()
	if err != nil {
		return "", err
	}
	out, err := runShell(context.Background(), gocoonBin,
		"wallet", "info",
		"--wallet", walletPath,
		"--config", clientCfgPath,
	)
	if err != nil {
		return "", err
	}
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		const key = "fund_address:"
		if strings.HasPrefix(line, key) {
			return strings.TrimSpace(strings.TrimPrefix(line, key)), nil
		}
	}
	return "", fmt.Errorf("fund_address not found in `gocoon wallet info` output")
}

func findClientSCFromChain(ctx context.Context, walletAddr string) (string, error) {
	rawCandidate, err := findClientSCRaw(ctx, walletAddr)
	if err != nil {
		return "", err
	}

	stat, err := tonapiStatus(ctx, rawCandidate)
	if err != nil {
		return "", fmt.Errorf("check client_sc state: %w", err)
	}
	if stat == "active" {
		return rawToUQ(ctx, rawCandidate)
	}
	return "", fmt.Errorf("%w: client_sc %s is %s", errNoActiveCocoonChannel, rawCandidate, stat)
}

func findClientSCRaw(ctx context.Context, walletAddr string) (string, error) {
	endpoint := tonapiBaseURL + "/accounts/" + walletAddr + "/events?limit=50"
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode/100 != 2 {
		return "", fmt.Errorf("tonapi events %d", resp.StatusCode)
	}
	var raw struct {
		Events []struct {
			Actions []struct {
				Type              string `json:"type"`
				SmartContractExec *struct {
					Executor struct {
						Address string `json:"address"`
					} `json:"executor"`
					Contract struct {
						Address string `json:"address"`
					} `json:"contract"`
					Operation string `json:"operation"`
				} `json:"SmartContractExec"`
			} `json:"actions"`
		} `json:"events"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
		return "", err
	}
	walletRaw := normalizeRawAddr(walletAddr)

	cocoonOps := map[string]bool{
		"CocoonOwnerClientRegister": true,
		"CocoonExtClientTopUp":      true,
		"CocoonOwnerRequestRefund":  true,
		"CocoonOwnerWithdraw":       true,
	}
	for _, e := range raw.Events {
		for _, a := range e.Actions {
			if a.Type != "SmartContractExec" || a.SmartContractExec == nil {
				continue
			}
			if normalizeRawAddr(a.SmartContractExec.Executor.Address) != walletRaw {
				continue
			}
			if !cocoonOps[a.SmartContractExec.Operation] {
				continue
			}
			return a.SmartContractExec.Contract.Address, nil
		}
	}
	return "", fmt.Errorf("%w: no cocoon_client interaction found for wallet %s", errNoActiveCocoonChannel, walletAddr)
}

func tonapiStatus(ctx context.Context, addr string) (string, error) {
	status, _, err := tonapiAccount(ctx, addr)
	return status, err
}

func tonapiAccountBalance(ctx context.Context, addr string) (uint64, error) {
	_, balance, err := tonapiAccount(ctx, addr)
	return balance, err
}

func tonapiAccount(ctx context.Context, addr string) (string, uint64, error) {
	endpoint := tonapiBaseURL + "/accounts/" + addr
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", 0, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode/100 != 2 {
		return "", 0, fmt.Errorf("tonapi accounts %d", resp.StatusCode)
	}
	var raw struct {
		Status  string          `json:"status"`
		Balance json.RawMessage `json:"balance"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
		return "", 0, err
	}
	if raw.Status == "" {
		raw.Status = "unknown"
	}
	balanceText := strings.Trim(string(raw.Balance), `"`)
	if balanceText == "" || balanceText == "null" {
		balanceText = "0"
	}
	balance, ok := new(big.Int).SetString(balanceText, 10)
	if !ok || balance.Sign() < 0 || !balance.IsUint64() {
		return "", 0, fmt.Errorf("tonapi invalid balance %q", balanceText)
	}
	return raw.Status, balance.Uint64(), nil
}

func readCocoonChannelInfo(ctx context.Context, gocoonBin, clientCfgPath, clientSC string) (cocoonChannelInfo, error) {
	out, err := runShell(ctx, gocoonBin,
		"channel", "info",
		"--client-sc", clientSC,
		"--config", clientCfgPath,
		"--json",
	)
	if err != nil {
		return cocoonChannelInfo{}, fmt.Errorf("channel info: %w", err)
	}
	return parseCocoonChannelInfo(out)
}

func parseCocoonChannelInfo(out string) (cocoonChannelInfo, error) {
	var info cocoonChannelInfo
	if err := json.Unmarshal([]byte(out), &info); err != nil {
		return cocoonChannelInfo{}, fmt.Errorf("channel info: decode: %w", err)
	}
	return info, nil
}

func waitForCocoonChannelClosed(ctx context.Context, gocoonBin, clientCfgPath, clientSC string, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		info, err := readCocoonChannelInfo(ctx, gocoonBin, clientCfgPath, clientSC)
		if err == nil && info.State == cocoonChannelClosed {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(5 * time.Second):
		}
	}
	return fmt.Errorf("channel did not reach closed state within %s", timeout)
}

func readCocoonBalanceNano(ctx context.Context, walletPath, clientCfgPath, gocoonBin string) (uint64, error) {
	out, err := runShell(ctx, gocoonBin, "wallet", "info",
		"--wallet", walletPath, "--config", clientCfgPath)
	if err != nil {
		return 0, err
	}
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		const key = "balance_nano:"
		if strings.HasPrefix(line, key) {
			s := strings.TrimSpace(strings.TrimPrefix(line, key))
			n, ok := new(big.Int).SetString(s, 10)
			if !ok {
				return 0, fmt.Errorf("bad balance_nano %q", s)
			}
			return n.Uint64(), nil
		}
	}
	return 0, fmt.Errorf("balance_nano not found in `gocoon wallet info` output")
}
