package cli

import "testing"

func TestComposeSystemPrompt(t *testing.T) {
	tests := []struct {
		name string
		base string
		soul string
		want string
	}{
		{
			name: "base and soul",
			base: "base",
			soul: "# SOUL.md\n\nrules",
			want: "base\n\n# SOUL.md\n\nrules",
		},
		{
			name: "trims whitespace",
			base: "  base\n",
			soul: "\n  soul  \n",
			want: "base\n\nsoul",
		},
		{
			name: "empty soul keeps base",
			base: "base",
			soul: " \n",
			want: "base",
		},
		{
			name: "empty base uses default prompt",
			base: " ",
			soul: "soul",
			want: defaultSystemPrompt + "\n\nsoul",
		},
		{
			name: "legacy default is normalized",
			base: legacyDefaultSystemPrompt,
			soul: "soul",
			want: defaultSystemPrompt + "\n\nsoul",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := composeSystemPrompt(tt.base, []byte(tt.soul)); got != tt.want {
				t.Fatalf("composeSystemPrompt() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestParseAdminChatID(t *testing.T) {
	id, err := parseAdminChatID(" 123456789 ")
	if err != nil {
		t.Fatalf("parseAdminChatID() unexpected error: %v", err)
	}
	if id != 123456789 {
		t.Fatalf("parseAdminChatID() = %d, want 123456789", id)
	}

	for _, in := range []string{"", "abc", "0", "-100123"} {
		if _, err := parseAdminChatID(in); err == nil {
			t.Fatalf("parseAdminChatID(%q) expected error", in)
		}
	}
}
