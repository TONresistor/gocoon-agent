package tools

import "testing"

func TestNormTok(t *testing.T) {
	cases := map[string]string{
		"USD₮":   "usdt",
		"  NOT ": "not",
		"STON":   "ston",
	}
	for in, want := range cases {
		if got := normTok(in); got != want {
			t.Errorf("normTok(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestScoreAsset_CanonicalBeatsImpersonator(t *testing.T) {
	q := normTok("usdt")
	real := &stAsset{Symbol: "USD₮", DisplayName: "Tether USD", DefaultSymbol: true}
	scam := &stAsset{Symbol: "USDT", DisplayName: "Tether USD", DefaultSymbol: false, Community: true}

	rs, ss := scoreAsset(real, q), scoreAsset(scam, q)
	if rs <= ss {
		t.Fatalf("canonical USD₮ (%d) must outrank impersonator USDT (%d)", rs, ss)
	}
	if rs < 1000 {
		t.Errorf("canonical token should get the default_symbol boost, got %d", rs)
	}
	if scoreAsset(&stAsset{Symbol: "DOGS", DisplayName: "Dogs"}, q) != 0 {
		t.Error("a non-matching asset must score 0")
	}
}
