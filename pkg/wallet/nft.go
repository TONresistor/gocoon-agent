package wallet

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"

	"github.com/xssnick/tonutils-go/tlb"
	"github.com/xssnick/tonutils-go/ton/nft"
)

type NFTItemInfo struct {
	Address     string
	Initialized bool
	Index       string
	Collection  string
	Owner       string
	Name        string
	Description string
	Image       string
	MetadataURI string
}

type NFTCollectionInfo struct {
	Address     string
	Owner       string
	ItemCount   string
	Name        string
	Description string
	Image       string
	MetadataURI string
}

func (c *Client) GetNFTInfo(ctx context.Context, nftAddr string) (*NFTItemInfo, error) {
	addr, err := parseAnyAddr(nftAddr)
	if err != nil {
		return nil, fmt.Errorf("bad nft address %q: %w", nftAddr, err)
	}
	data, err := nft.NewItemClient(c.api, addr).GetNFTData(ctx)
	if err != nil {
		return nil, fmt.Errorf("get_nft_data: %w", err)
	}

	info := &NFTItemInfo{Address: addr.Bounce(true).String(), Initialized: data.Initialized}
	if data.Index != nil {
		info.Index = data.Index.String()
	}
	if data.OwnerAddress != nil && !data.OwnerAddress.IsAddrNone() {
		info.Owner = data.OwnerAddress.Bounce(true).String()
	}

	content := data.Content
	if data.CollectionAddress != nil && !data.CollectionAddress.IsAddrNone() {
		info.Collection = data.CollectionAddress.Bounce(true).String()

		if full, ferr := nft.NewCollectionClient(c.api, data.CollectionAddress).
			GetNFTContent(ctx, data.Index, data.Content); ferr == nil {
			content = full
		}
	}
	info.Name, info.Description, info.Image, info.MetadataURI = c.resolveNFTContent(ctx, content)
	return info, nil
}

func (c *Client) GetNFTCollectionInfo(ctx context.Context, collAddr string) (*NFTCollectionInfo, error) {
	addr, err := parseAnyAddr(collAddr)
	if err != nil {
		return nil, fmt.Errorf("bad collection address %q: %w", collAddr, err)
	}
	data, err := nft.NewCollectionClient(c.api, addr).GetCollectionData(ctx)
	if err != nil {
		return nil, fmt.Errorf("get_collection_data: %w", err)
	}
	info := &NFTCollectionInfo{Address: addr.Bounce(true).String()}
	if data.NextItemIndex != nil {
		info.ItemCount = data.NextItemIndex.String()
	}
	if data.OwnerAddress != nil && !data.OwnerAddress.IsAddrNone() {
		info.Owner = data.OwnerAddress.Bounce(true).String()
	}
	info.Name, info.Description, info.Image, info.MetadataURI = c.resolveNFTContent(ctx, data.Content)
	return info, nil
}

func (c *Client) SendNFT(ctx context.Context, nftAddr, toOwner string) (string, error) {
	nAddr, err := parseAnyAddr(nftAddr)
	if err != nil {
		return "", fmt.Errorf("bad nft address %q: %w", nftAddr, err)
	}
	newOwner, err := parseAnyAddr(toOwner)
	if err != nil {
		return "", fmt.Errorf("bad destination %q: %w", toOwner, err)
	}
	self, err := parseAnyAddr(c.AddressString())
	if err != nil {
		return "", fmt.Errorf("self address: %w", err)
	}

	body, err := nft.NewItemClient(c.api, nAddr).
		BuildTransferPayload(newOwner, tlb.MustFromTON("0"), nil, self)
	if err != nil {
		return "", fmt.Errorf("build transfer: %w", err)
	}
	return c.SendRaw(ctx, []OutMessage{{
		To:         nAddr.Bounce(true).String(),
		AmountNano: "50000000",
		PayloadHex: hex.EncodeToString(body.ToBOC()),
	}})
}

func (c *Client) resolveNFTContent(ctx context.Context, content nft.ContentAny) (name, desc, image, uri string) {
	switch v := content.(type) {
	case *nft.ContentOnchain:
		return v.Name, v.Description, v.Image, ""
	case *nft.ContentOffchain:
		uri = v.URI
	case *nft.ContentSemichain:
		uri = v.ContentOffchain.URI
		name, desc, image = v.ContentOnchain.Name, v.ContentOnchain.Description, v.ContentOnchain.Image
	default:
		return "", "", "", ""
	}
	if uri != "" && (name == "" || image == "") {
		if m := fetchNFTMeta(ctx, uri); m != nil {
			if name == "" {
				name = m.Name
			}
			if desc == "" {
				desc = m.Description
			}
			if image == "" {
				image = ipfsToHTTP(m.Image)
			}
		}
	}
	return name, desc, image, uri
}

type nftMeta struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Image       string `json:"image"`
}

var nftMetaClient = newNFTMetaHTTPClient(nil)

var blockedMetadataPrefixes = []netip.Prefix{
	netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("192.0.0.0/24"),
	netip.MustParsePrefix("192.0.2.0/24"),
	netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("198.51.100.0/24"),
	netip.MustParsePrefix("203.0.113.0/24"),
	netip.MustParsePrefix("2001:db8::/32"),
}

var blockedMetadataIPs = map[netip.Addr]struct{}{
	netip.MustParseAddr("168.63.129.16"): {},
}

func newNFTMetaHTTPClient(transport http.RoundTripper) *http.Client {
	if transport == nil {
		transport = &http.Transport{
			Proxy:                 nil,
			ForceAttemptHTTP2:     true,
			MaxIdleConns:          8,
			IdleConnTimeout:       30 * time.Second,
			TLSHandshakeTimeout:   5 * time.Second,
			ResponseHeaderTimeout: 5 * time.Second,
			DialContext:           safeMetadataDialContext,
		}
	}
	return &http.Client{
		Transport: transport,
		Timeout:   8 * time.Second,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 10 {
				return errors.New("too many metadata redirects")
			}
			return validateMetadataURL(req.Context(), req.URL)
		},
	}
}

func validateMetadataURL(ctx context.Context, u *url.URL) error {
	if u == nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" {
		return errors.New("metadata URL must be absolute http(s)")
	}
	addrs, err := resolveMetadataHost(ctx, u.Hostname())
	if err != nil {
		return err
	}
	for _, addr := range addrs {
		if !metadataIPAllowed(addr) {
			return fmt.Errorf("metadata destination %s is not public", addr)
		}
	}
	return nil
}

func resolveMetadataHost(ctx context.Context, host string) ([]netip.Addr, error) {
	if addr, err := netip.ParseAddr(host); err == nil {
		return []netip.Addr{addr.Unmap()}, nil
	}
	addrs, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
	if err != nil {
		return nil, fmt.Errorf("resolve metadata host: %w", err)
	}
	if len(addrs) == 0 {
		return nil, errors.New("metadata host resolved to no addresses")
	}
	for i := range addrs {
		addrs[i] = addrs[i].Unmap()
	}
	return addrs, nil
}

func metadataIPAllowed(addr netip.Addr) bool {
	addr = addr.Unmap()
	if !addr.IsValid() || !addr.IsGlobalUnicast() || addr.IsPrivate() ||
		addr.IsLoopback() || addr.IsLinkLocalUnicast() || addr.IsMulticast() || addr.IsUnspecified() {
		return false
	}
	if _, blocked := blockedMetadataIPs[addr]; blocked {
		return false
	}
	for _, prefix := range blockedMetadataPrefixes {
		if prefix.Contains(addr) {
			return false
		}
	}
	return true
}

func safeMetadataDialContext(ctx context.Context, network, address string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return nil, fmt.Errorf("metadata dial address: %w", err)
	}
	addrs, err := resolveMetadataHost(ctx, host)
	if err != nil {
		return nil, err
	}
	for _, addr := range addrs {
		if !metadataIPAllowed(addr) {
			return nil, fmt.Errorf("metadata destination %s is not public", addr)
		}
	}
	dialer := net.Dialer{Timeout: 5 * time.Second, KeepAlive: 30 * time.Second}
	var lastErr error
	for _, addr := range addrs {
		conn, err := dialer.DialContext(ctx, network, net.JoinHostPort(addr.String(), port))
		if err == nil {
			return conn, nil
		}
		lastErr = err
	}
	return nil, fmt.Errorf("metadata dial: %w", lastErr)
}

func fetchNFTMeta(ctx context.Context, uri string) *nftMeta {
	return fetchNFTMetaWithClient(ctx, uri, nftMetaClient)
}

func fetchNFTMetaWithClient(ctx context.Context, uri string, client *http.Client) *nftMeta {
	u := ipfsToHTTP(strings.TrimSpace(uri))
	if !strings.HasPrefix(u, "http://") && !strings.HasPrefix(u, "https://") {
		return nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil
	}
	if err := validateMetadataURL(ctx, req.URL); err != nil {
		return nil
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode/100 != 2 {
		return nil
	}
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
	var m nftMeta
	if json.Unmarshal(body, &m) != nil {
		return nil
	}
	return &m
}

func ipfsToHTTP(u string) string {
	u = strings.TrimSpace(u)
	if strings.HasPrefix(u, "ipfs://") {
		return "https://ipfs.io/ipfs/" + strings.TrimPrefix(strings.TrimPrefix(u, "ipfs://"), "ipfs/")
	}
	return u
}
