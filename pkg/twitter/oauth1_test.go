package twitter

import "testing"

func TestSignCanonicalVector(t *testing.T) {
	creds := Credentials{
		APIKey:       "xvz1evFS4wEEPTGEFPHBog",
		APISecret:    "kAcSOqF21Fu85e7zjz7ZN2U4ZRhfV3WpwPAoE3Y7uw",
		AccessToken:  "370773112-GmHxMAgYyLbNEtIKZeRNFsMKPR9EyMZeS9weJAEb",
		AccessSecret: "LswwdoUaIvS8ltyTt5jkRh4J50vUPVVHtR2YPi5kE",
	}
	params := map[string]string{
		"status":                 "Hello Ladies + Gentlemen, a signed OAuth request!",
		"include_entities":       "true",
		"oauth_consumer_key":     "xvz1evFS4wEEPTGEFPHBog",
		"oauth_nonce":            "kYjzVBB8Y0ZFabxSWbWovY3uYSQ2pTgmZeNu2VS4cg",
		"oauth_signature_method": "HMAC-SHA1",
		"oauth_timestamp":        "1318622958",
		"oauth_token":            "370773112-GmHxMAgYyLbNEtIKZeRNFsMKPR9EyMZeS9weJAEb",
		"oauth_version":          "1.0",
	}
	const want = "mDK0DkS77qM89m54MYfgpRrYmu0="
	got := creds.sign("POST", "https://api.twitter.com/1.1/statuses/update.json", params)
	if got != want {
		t.Fatalf("signature = %q, want %q", got, want)
	}
}

func TestPctEncode(t *testing.T) {
	cases := map[string]string{
		"Ladies + Gentlemen":     "Ladies%20%2B%20Gentlemen",
		"a-b_c.d~e":              "a-b_c.d~e",
		"hello!*'()":             "hello%21%2A%27%28%29",
		"100% sure":              "100%25%20sure",
		"#hashtag from:user -is": "%23hashtag%20from%3Auser%20-is",
	}
	for in, want := range cases {
		if got := pctEncode(in); got != want {
			t.Errorf("pctEncode(%q) = %q, want %q", in, got, want)
		}
	}
}
