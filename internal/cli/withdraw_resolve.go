package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/xssnick/tonutils-go/address"
)

func resolveTONDest(ctx context.Context, raw string) (*address.Address, string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, "", fmt.Errorf("empty destination")
	}
	if strings.HasSuffix(strings.ToLower(raw), ".ton") {
		uq, err := resolveTONDomain(ctx, raw)
		if err != nil {
			return nil, "", err
		}
		addr, err := address.ParseAddr(uq)
		if err != nil {
			return nil, "", fmt.Errorf("resolved %s but couldn't parse address %s: %w", raw, uq, err)
		}
		if err := validateMainnetDestination(addr); err != nil {
			return nil, "", err
		}
		return addr, raw + " (" + uq + ")", nil
	}
	addr, err := address.ParseAddr(raw)
	if err != nil {
		return nil, "", fmt.Errorf("not a TON address or .ton domain: %q", raw)
	}
	if err := validateMainnetDestination(addr); err != nil {
		return nil, "", err
	}
	return addr, raw, nil
}

func validateMainnetDestination(addr *address.Address) error {
	if addr.IsTestnetOnly() {
		return fmt.Errorf("testnet address is not valid for a mainnet withdrawal")
	}
	return nil
}

func resolveTONDomain(ctx context.Context, domain string) (string, error) {
	domain = strings.ToLower(strings.TrimSpace(domain))
	url := "https://tonapi.io/v2/dns/" + domain + "/resolve"
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode/100 != 2 {
		return "", fmt.Errorf("tonapi dns resolve %d", resp.StatusCode)
	}
	var raw struct {
		Wallet *struct {
			Address string `json:"address"`
		} `json:"wallet"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
		return "", err
	}
	if raw.Wallet == nil || raw.Wallet.Address == "" {
		return "", fmt.Errorf("%s has no wallet record", domain)
	}

	return rawToUQ(ctx, raw.Wallet.Address)
}

func rawToUQ(ctx context.Context, raw string) (string, error) {
	url := "https://toncenter.com/api/v3/addressBook?address=" + raw
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer func() { _ = resp.Body.Close() }()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
	var m map[string]struct {
		UserFriendly string `json:"user_friendly"`
	}
	if err := json.Unmarshal(body, &m); err != nil {
		return "", err
	}
	for _, v := range m {
		if v.UserFriendly != "" {
			return v.UserFriendly, nil
		}
	}
	return "", fmt.Errorf("no user-friendly form for %s", raw)
}

func normalizeRawAddr(s string) string {
	if strings.HasPrefix(s, "0:") {
		return strings.ToLower(s)
	}
	a, err := address.ParseAddr(s)
	if err != nil {
		return strings.ToLower(s)
	}
	return strings.ToLower(fmt.Sprintf("%d:%x", a.Workchain(), a.Data()))
}

func shortAddr(s string) string {
	if len(s) > 18 {
		return s[:8] + "…" + s[len(s)-6:]
	}
	return s
}
