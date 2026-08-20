package telegram

import (
	"errors"
	"testing"
)

func TestIsParseError(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want bool
	}{
		{"nil err is not parse err", nil, false},
		{"unrelated network err", errors.New("dial tcp: timeout"), false},
		{
			"can't parse entities (current wording)",
			errors.New("api: bad request: can't parse entities: unexpected end of tag"),
			true,
		},
		{
			"can't find end (older wording)",
			errors.New("api: can't find end tag corresponding to start tag"),
			true,
		},
		{
			"unsupported start tag (newer wording)",
			errors.New("api: Unsupported start tag \"thinking\""),
			true,
		},
		{
			"unrelated bad request stays bad request",
			errors.New("api: bad request: chat not found"),
			false,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := isParseError(c.err); got != c.want {
				t.Errorf("isParseError(%q) = %v, want %v", c.err, got, c.want)
			}
		})
	}
}
