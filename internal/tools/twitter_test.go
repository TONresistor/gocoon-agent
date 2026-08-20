package tools

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/TONresistor/gocoon-agent/pkg/twitter"
)

type fakeTwitter struct {
	createText, createReply string
	searchQuery             string
	searchMax               int
	likeID, repostID        string
	deleteID                string
	deleted                 bool
}

func (f *fakeTwitter) CreatePost(_ context.Context, text, replyTo string) (twitter.Post, error) {
	f.createText, f.createReply = text, replyTo
	return twitter.Post{ID: "111", Text: text, URL: "https://x.com/example/status/111"}, nil
}
func (f *fakeTwitter) SearchRecent(_ context.Context, q string, max int) ([]twitter.Post, error) {
	f.searchQuery, f.searchMax = q, max
	return []twitter.Post{{ID: "1", Text: "hi", AuthorHandle: "a"}}, nil
}
func (f *fakeTwitter) Mentions(_ context.Context, max int) ([]twitter.Post, error) {
	f.searchMax = max
	return []twitter.Post{{ID: "2", Text: "@me hi"}}, nil
}
func (f *fakeTwitter) UserPosts(_ context.Context, _ string, max int) ([]twitter.Post, error) {
	f.searchMax = max
	return []twitter.Post{{ID: "3", Text: "u"}}, nil
}
func (f *fakeTwitter) GetPost(_ context.Context, id string) (twitter.Post, error) {
	return twitter.Post{ID: id, Text: "one"}, nil
}
func (f *fakeTwitter) Like(_ context.Context, id string) error   { f.likeID = id; return nil }
func (f *fakeTwitter) Repost(_ context.Context, id string) error { f.repostID = id; return nil }
func (f *fakeTwitter) DeletePost(_ context.Context, id string) (bool, error) {
	f.deleteID, f.deleted = id, true
	return true, nil
}

func TestExtractPostID(t *testing.T) {
	cases := map[string]string{
		"123456":                              "123456",
		"https://x.com/example/status/123456": "123456",
		"https://twitter.com/example/status/123?s=20": "123",
		"  789  ":                       "789",
		"https://x.com/i/web/status/42": "42",
	}
	for in, want := range cases {
		if got := extractPostID(in); got != want {
			t.Errorf("extractPostID(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestTwitterPost(t *testing.T) {
	f := &fakeTwitter{}
	m := runTool(t, NewTwitterPost(f), `{"text":"gm"}`)
	if f.createText != "gm" || f.createReply != "" {
		t.Fatalf("create = (%q,%q)", f.createText, f.createReply)
	}
	if m["posted"] != true || m["url"] != "https://x.com/example/status/111" {
		t.Fatalf("result = %v", m)
	}
}

func TestTwitterPostRequiresText(t *testing.T) {
	if _, err := NewTwitterPost(&fakeTwitter{}).Execute(context.Background(), json.RawMessage(`{"text":"  "}`)); err == nil {
		t.Fatal("expected error on empty text")
	}
}

func TestTwitterReplyResolvesURL(t *testing.T) {
	f := &fakeTwitter{}
	runTool(t, NewTwitterReply(f), `{"post_id":"https://x.com/example/status/999","text":"yo"}`)
	if f.createReply != "999" || f.createText != "yo" {
		t.Fatalf("reply = (%q,%q)", f.createReply, f.createText)
	}
}

func TestTwitterSearchClampsCount(t *testing.T) {
	f := &fakeTwitter{}
	runTool(t, NewTwitterSearch(f), `{"query":"#TON","count":3}`)
	if f.searchQuery != "#TON" || f.searchMax != minTwitterResults {
		t.Fatalf("search = (%q,%d)", f.searchQuery, f.searchMax)
	}
	f2 := &fakeTwitter{}
	runTool(t, NewTwitterSearch(f2), `{"query":"x","count":500}`)
	if f2.searchMax != maxTwitterResults {
		t.Fatalf("clamp max = %d", f2.searchMax)
	}
}

func TestTwitterMentionsNoArgs(t *testing.T) {
	f := &fakeTwitter{}
	m := runTool(t, NewTwitterMentions(f), `{}`)
	if f.searchMax != defaultTwitterResults {
		t.Fatalf("mentions max = %d", f.searchMax)
	}
	if m["count"].(float64) != 1 {
		t.Fatalf("count = %v", m["count"])
	}
}

func TestTwitterLikeRepostDelete(t *testing.T) {
	f := &fakeTwitter{}
	runTool(t, NewTwitterLike(f), `{"post_id":"https://x.com/a/status/55"}`)
	if f.likeID != "55" {
		t.Fatalf("like id = %q", f.likeID)
	}
	runTool(t, NewTwitterRepost(f), `{"post_id":"66"}`)
	if f.repostID != "66" {
		t.Fatalf("repost id = %q", f.repostID)
	}
	m := runTool(t, NewTwitterDelete(f), `{"post_id":"77"}`)
	if f.deleteID != "77" || m["deleted"] != true {
		t.Fatalf("delete = %q %v", f.deleteID, m["deleted"])
	}
}

func TestTwitterLikeRequiresID(t *testing.T) {
	if _, err := NewTwitterLike(&fakeTwitter{}).Execute(context.Background(), json.RawMessage(`{}`)); err == nil {
		t.Fatal("expected error on missing post_id")
	}
}
