package twitter

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"encoding/base64"
	"encoding/hex"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

type Credentials struct {
	APIKey       string
	APISecret    string
	AccessToken  string
	AccessSecret string
}

func (c Credentials) complete() bool {
	return c.APIKey != "" && c.APISecret != "" && c.AccessToken != "" && c.AccessSecret != ""
}

func (c Credentials) authHeader(method, rawURL string, query url.Values) string {
	oauth := map[string]string{
		"oauth_consumer_key":     c.APIKey,
		"oauth_nonce":            nonce(),
		"oauth_signature_method": "HMAC-SHA1",
		"oauth_timestamp":        strconv.FormatInt(time.Now().Unix(), 10),
		"oauth_token":            c.AccessToken,
		"oauth_version":          "1.0",
	}

	collected := make(map[string]string, len(oauth)+len(query))
	for k, v := range oauth {
		collected[k] = v
	}
	for k := range query {
		collected[k] = query.Get(k)
	}
	oauth["oauth_signature"] = c.sign(method, rawURL, collected)

	keys := make([]string, 0, len(oauth))
	for k := range oauth {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(oauth))
	for _, k := range keys {
		parts = append(parts, pctEncode(k)+`="`+pctEncode(oauth[k])+`"`)
	}
	return "OAuth " + strings.Join(parts, ", ")
}

func (c Credentials) sign(method, rawURL string, params map[string]string) string {
	pairs := make([]string, 0, len(params))
	for k, v := range params {
		pairs = append(pairs, pctEncode(k)+"="+pctEncode(v))
	}
	sort.Strings(pairs)
	base := strings.ToUpper(method) + "&" + pctEncode(rawURL) + "&" + pctEncode(strings.Join(pairs, "&"))
	signingKey := pctEncode(c.APISecret) + "&" + pctEncode(c.AccessSecret)
	mac := hmac.New(sha1.New, []byte(signingKey))
	mac.Write([]byte(base))
	return base64.StdEncoding.EncodeToString(mac.Sum(nil))
}

func encodeQuery(q url.Values) string {
	if len(q) == 0 {
		return ""
	}
	keys := make([]string, 0, len(q))
	for k := range q {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(q))
	for _, k := range keys {
		for _, v := range q[k] {
			parts = append(parts, pctEncode(k)+"="+pctEncode(v))
		}
	}
	return strings.Join(parts, "&")
}

func nonce() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return strconv.FormatInt(time.Now().UnixNano(), 10)
	}
	return hex.EncodeToString(b[:])
}

const hexUpper = "0123456789ABCDEF"

func pctEncode(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); i++ {
		ch := s[i]
		if (ch >= 'A' && ch <= 'Z') || (ch >= 'a' && ch <= 'z') || (ch >= '0' && ch <= '9') ||
			ch == '-' || ch == '.' || ch == '_' || ch == '~' {
			b.WriteByte(ch)
			continue
		}
		b.WriteByte('%')
		b.WriteByte(hexUpper[ch>>4])
		b.WriteByte(hexUpper[ch&0x0F])
	}
	return b.String()
}
