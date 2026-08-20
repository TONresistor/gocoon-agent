package wallet

import (
	"context"
	"encoding/hex"
	"fmt"
	"strings"

	"github.com/xssnick/tonutils-go/ton/dns"
)

type DNSResult struct {
	Domain              string
	WalletBounceable    string
	WalletNonBounceable string
}

type DomainInfo struct {
	Domain              string
	Owner               string
	CollectionAddress   string
	WalletBounceable    string
	WalletNonBounceable string
	Site                string
}

func normalizeDomain(domain string) string {
	domain = strings.TrimSuffix(strings.ToLower(strings.TrimSpace(domain)), ".")
	if domain != "" && !strings.Contains(domain, ".") {
		domain += ".ton"
	}
	return domain
}

func (c *Client) ResolveDNS(ctx context.Context, domain string) (*DNSResult, error) {
	domain = normalizeDomain(domain)
	if domain == "" {
		return nil, fmt.Errorf("domain is empty")
	}

	root, err := dns.GetRootContractAddr(ctx, c.api)
	if err != nil {
		return nil, fmt.Errorf("dns root: %w", err)
	}
	resolved, err := dns.NewDNSClient(c.api, root).Resolve(ctx, domain)
	if err != nil {
		return nil, fmt.Errorf("resolve %q: %w", domain, err)
	}

	res := &DNSResult{Domain: domain}
	if w := resolved.GetWalletRecord(); w != nil {
		res.WalletBounceable = w.Bounce(true).String()
		res.WalletNonBounceable = w.Bounce(false).String()
	}
	return res, nil
}

func (c *Client) GetDomainInfo(ctx context.Context, domain string) (*DomainInfo, error) {
	domain = normalizeDomain(domain)
	if domain == "" {
		return nil, fmt.Errorf("domain is empty")
	}

	root, err := dns.GetRootContractAddr(ctx, c.api)
	if err != nil {
		return nil, fmt.Errorf("dns root: %w", err)
	}
	resolved, err := dns.NewDNSClient(c.api, root).Resolve(ctx, domain)
	if err != nil {
		return nil, fmt.Errorf("resolve %q: %w", domain, err)
	}

	info := &DomainInfo{Domain: domain}
	if w := resolved.GetWalletRecord(); w != nil {
		info.WalletBounceable = w.Bounce(true).String()
		info.WalletNonBounceable = w.Bounce(false).String()
	}
	if site, inStorage := resolved.GetSiteRecord(); len(site) > 0 {
		if inStorage {
			info.Site = "ton-storage:" + hex.EncodeToString(site)
		} else {
			info.Site = "adnl:" + hex.EncodeToString(site)
		}
	}

	if data, derr := resolved.GetNFTData(ctx); derr == nil {
		if data.OwnerAddress != nil {
			info.Owner = data.OwnerAddress.Bounce(true).String()
		}
		if data.CollectionAddress != nil {
			info.CollectionAddress = data.CollectionAddress.Bounce(true).String()
		}
	}
	return info, nil
}
