package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/sashabaranov/go-openai"

	"github.com/TONresistor/gocoon-agent/pkg/twitter"
)

type TwitterClient interface {
	CreatePost(ctx context.Context, text, replyToID string) (twitter.Post, error)
	SearchRecent(ctx context.Context, query string, maxResults int) ([]twitter.Post, error)
	Mentions(ctx context.Context, maxResults int) ([]twitter.Post, error)
	UserPosts(ctx context.Context, username string, maxResults int) ([]twitter.Post, error)
	GetPost(ctx context.Context, postID string) (twitter.Post, error)
	Like(ctx context.Context, postID string) error
	Repost(ctx context.Context, postID string) error
	DeletePost(ctx context.Context, postID string) (bool, error)
}

const (
	defaultTwitterResults = 10
	minTwitterResults     = 10
	maxTwitterResults     = 100
)

func clampTwitterResults(n int) int {
	if n <= 0 {
		return defaultTwitterResults
	}
	if n < minTwitterResults {
		return minTwitterResults
	}
	if n > maxTwitterResults {
		return maxTwitterResults
	}
	return n
}

func extractPostID(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	if i := strings.LastIndex(s, "/status/"); i >= 0 {
		s = s[i+len("/status/"):]
	}
	if j := strings.IndexAny(s, "/?#"); j >= 0 {
		s = s[:j]
	}
	return strings.TrimSpace(s)
}

type TwitterPost struct{ c TwitterClient }

func NewTwitterPost(c TwitterClient) *TwitterPost { return &TwitterPost{c: c} }

func (TwitterPost) Name() string   { return "twitter_post" }
func (TwitterPost) Tags() []string { return []string{"twitter", "write"} }

func (TwitterPost) Spec() openai.Tool {
	return openai.Tool{
		Type: openai.ToolTypeFunction,
		Function: &openai.FunctionDefinition{
			Name:        "twitter_post",
			Description: "Publish a new post (tweet) on X from the bot's own account. The post is PUBLIC and immediate. Keep it within the account's character limit (280 unless the account is verified). To answer an existing post use twitter_reply instead. Returns the post id and its x.com URL.",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"text": map[string]any{"type": "string", "description": "The post text to publish."},
				},
				"required": []string{"text"},
			},
		},
	}
}

func (t *TwitterPost) Execute(ctx context.Context, args json.RawMessage) (string, error) {
	var p struct {
		Text string `json:"text"`
	}
	if err := json.Unmarshal(args, &p); err != nil {
		return "", fmt.Errorf("twitter_post: invalid arguments: %w", err)
	}
	if strings.TrimSpace(p.Text) == "" {
		return "", fmt.Errorf("twitter_post: text is required")
	}
	post, err := t.c.CreatePost(ctx, p.Text, "")
	if err != nil {
		return "", fmt.Errorf("twitter_post: %w", err)
	}
	out, _ := json.Marshal(map[string]any{
		"posted": true,
		"id":     post.ID,
		"url":    post.URL,
		"text":   post.Text,
		"note":   "Posted. Report the url verbatim.",
	})
	return string(out), nil
}

type TwitterReply struct{ c TwitterClient }

func NewTwitterReply(c TwitterClient) *TwitterReply { return &TwitterReply{c: c} }

func (TwitterReply) Name() string   { return "twitter_reply" }
func (TwitterReply) Tags() []string { return []string{"twitter", "write"} }

func (TwitterReply) Spec() openai.Tool {
	return openai.Tool{
		Type: openai.ToolTypeFunction,
		Function: &openai.FunctionDefinition{
			Name:        "twitter_reply",
			Description: "Reply to an existing post on X from the bot's own account. The reply is PUBLIC and immediate. Pass the post you are replying to as post_id (a numeric id or its x.com URL). Returns the new reply's id and url.",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"post_id": map[string]any{"type": "string", "description": "The post being replied to: numeric id or x.com URL."},
					"text":    map[string]any{"type": "string", "description": "The reply text."},
				},
				"required": []string{"post_id", "text"},
			},
		},
	}
}

func (t *TwitterReply) Execute(ctx context.Context, args json.RawMessage) (string, error) {
	var p struct {
		PostID string `json:"post_id"`
		Text   string `json:"text"`
	}
	if err := json.Unmarshal(args, &p); err != nil {
		return "", fmt.Errorf("twitter_reply: invalid arguments: %w", err)
	}
	id := extractPostID(p.PostID)
	if id == "" {
		return "", fmt.Errorf("twitter_reply: post_id is required")
	}
	if strings.TrimSpace(p.Text) == "" {
		return "", fmt.Errorf("twitter_reply: text is required")
	}
	post, err := t.c.CreatePost(ctx, p.Text, id)
	if err != nil {
		return "", fmt.Errorf("twitter_reply: %w", err)
	}
	out, _ := json.Marshal(map[string]any{
		"posted":      true,
		"id":          post.ID,
		"url":         post.URL,
		"in_reply_to": id,
		"text":        post.Text,
	})
	return string(out), nil
}

type TwitterSearch struct{ c TwitterClient }

func NewTwitterSearch(c TwitterClient) *TwitterSearch { return &TwitterSearch{c: c} }

func (TwitterSearch) Name() string   { return "twitter_search" }
func (TwitterSearch) Tags() []string { return []string{"twitter", "data"} }

func (TwitterSearch) Spec() openai.Tool {
	return openai.Tool{
		Type: openai.ToolTypeFunction,
		Function: &openai.FunctionDefinition{
			Name:        "twitter_search",
			Description: "Search recent public posts on X (the LAST 7 DAYS only). The query supports X search operators: plain keywords, \"exact phrase\", #hashtag, $cashtag, from:user, to:user, @mention, -is:retweet, -is:reply, is:verified, lang:en, has:media, has:links, url:, and OR / grouping (). Returns matching posts with author, text, engagement counts and url. Use this to find content to reply to or to monitor a topic.",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"query": map[string]any{"type": "string", "description": "Search query using X operators, e.g. '#TON -is:retweet lang:en'."},
					"count": map[string]any{"type": "integer", "description": fmt.Sprintf("How many results, %d..%d (default %d).", minTwitterResults, maxTwitterResults, defaultTwitterResults)},
				},
				"required": []string{"query"},
			},
		},
	}
}

func (t *TwitterSearch) Execute(ctx context.Context, args json.RawMessage) (string, error) {
	var p struct {
		Query string `json:"query"`
		Count int    `json:"count"`
	}
	if err := json.Unmarshal(args, &p); err != nil {
		return "", fmt.Errorf("twitter_search: invalid arguments: %w", err)
	}
	if strings.TrimSpace(p.Query) == "" {
		return "", fmt.Errorf("twitter_search: query is required")
	}
	posts, err := t.c.SearchRecent(ctx, p.Query, clampTwitterResults(p.Count))
	if err != nil {
		return "", fmt.Errorf("twitter_search: %w", err)
	}
	return marshalPosts(map[string]any{"query": p.Query}, posts, "Recent posts (last 7 days)."), nil
}

type TwitterMentions struct{ c TwitterClient }

func NewTwitterMentions(c TwitterClient) *TwitterMentions { return &TwitterMentions{c: c} }

func (TwitterMentions) Name() string   { return "twitter_mentions" }
func (TwitterMentions) Tags() []string { return []string{"twitter", "data"} }

func (TwitterMentions) Spec() openai.Tool {
	return openai.Tool{
		Type: openai.ToolTypeFunction,
		Function: &openai.FunctionDefinition{
			Name:        "twitter_mentions",
			Description: "List recent posts that mention the bot's own X account, so the bot can see who is talking to it and reply. Returns posts with author, text and url (each id can be passed to twitter_reply).",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"count": map[string]any{"type": "integer", "description": fmt.Sprintf("How many mentions, %d..%d (default %d).", minTwitterResults, maxTwitterResults, defaultTwitterResults)},
				},
			},
		},
	}
}

func (t *TwitterMentions) Execute(ctx context.Context, args json.RawMessage) (string, error) {
	var p struct {
		Count int `json:"count"`
	}
	_ = json.Unmarshal(args, &p)
	posts, err := t.c.Mentions(ctx, clampTwitterResults(p.Count))
	if err != nil {
		return "", fmt.Errorf("twitter_mentions: %w", err)
	}
	return marshalPosts(nil, posts, "Recent mentions of your account."), nil
}

type TwitterUserPosts struct{ c TwitterClient }

func NewTwitterUserPosts(c TwitterClient) *TwitterUserPosts { return &TwitterUserPosts{c: c} }

func (TwitterUserPosts) Name() string   { return "twitter_user_posts" }
func (TwitterUserPosts) Tags() []string { return []string{"twitter", "data"} }

func (TwitterUserPosts) Spec() openai.Tool {
	return openai.Tool{
		Type: openai.ToolTypeFunction,
		Function: &openai.FunctionDefinition{
			Name:        "twitter_user_posts",
			Description: "List the recent posts of an X account by its @username (with or without the @). Returns posts with text, engagement and url. Use this to read what a specific account has been posting before engaging.",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"username": map[string]any{"type": "string", "description": "The account handle, e.g. 'TONblockchain' or '@TONblockchain'."},
					"count":    map[string]any{"type": "integer", "description": fmt.Sprintf("How many posts, %d..%d (default %d).", minTwitterResults, maxTwitterResults, defaultTwitterResults)},
				},
				"required": []string{"username"},
			},
		},
	}
}

func (t *TwitterUserPosts) Execute(ctx context.Context, args json.RawMessage) (string, error) {
	var p struct {
		Username string `json:"username"`
		Count    int    `json:"count"`
	}
	if err := json.Unmarshal(args, &p); err != nil {
		return "", fmt.Errorf("twitter_user_posts: invalid arguments: %w", err)
	}
	if strings.TrimSpace(p.Username) == "" {
		return "", fmt.Errorf("twitter_user_posts: username is required")
	}
	posts, err := t.c.UserPosts(ctx, p.Username, clampTwitterResults(p.Count))
	if err != nil {
		return "", fmt.Errorf("twitter_user_posts: %w", err)
	}
	return marshalPosts(map[string]any{"username": strings.TrimPrefix(strings.TrimSpace(p.Username), "@")}, posts, ""), nil
}

type TwitterGetPost struct{ c TwitterClient }

func NewTwitterGetPost(c TwitterClient) *TwitterGetPost { return &TwitterGetPost{c: c} }

func (TwitterGetPost) Name() string   { return "twitter_get_post" }
func (TwitterGetPost) Tags() []string { return []string{"twitter", "data"} }

func (TwitterGetPost) Spec() openai.Tool {
	return openai.Tool{
		Type: openai.ToolTypeFunction,
		Function: &openai.FunctionDefinition{
			Name:        "twitter_get_post",
			Description: "Fetch a single X post by its id or x.com URL: author, full text, engagement counts and url. Use this to read the post you are about to reply to or quote.",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"post_id": map[string]any{"type": "string", "description": "Numeric post id or x.com URL."},
				},
				"required": []string{"post_id"},
			},
		},
	}
}

func (t *TwitterGetPost) Execute(ctx context.Context, args json.RawMessage) (string, error) {
	var p struct {
		PostID string `json:"post_id"`
	}
	if err := json.Unmarshal(args, &p); err != nil {
		return "", fmt.Errorf("twitter_get_post: invalid arguments: %w", err)
	}
	id := extractPostID(p.PostID)
	if id == "" {
		return "", fmt.Errorf("twitter_get_post: post_id is required")
	}
	post, err := t.c.GetPost(ctx, id)
	if err != nil {
		return "", fmt.Errorf("twitter_get_post: %w", err)
	}
	out, _ := json.Marshal(map[string]any{"post": post})
	return string(out), nil
}

type TwitterLike struct{ c TwitterClient }

func NewTwitterLike(c TwitterClient) *TwitterLike { return &TwitterLike{c: c} }

func (TwitterLike) Name() string   { return "twitter_like" }
func (TwitterLike) Tags() []string { return []string{"twitter", "write"} }

func (TwitterLike) Spec() openai.Tool {
	return openai.Tool{
		Type: openai.ToolTypeFunction,
		Function: &openai.FunctionDefinition{
			Name:        "twitter_like",
			Description: "Like an X post from the bot's own account. Pass the post as post_id (numeric id or x.com URL).",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"post_id": map[string]any{"type": "string", "description": "Numeric post id or x.com URL to like."},
				},
				"required": []string{"post_id"},
			},
		},
	}
}

func (t *TwitterLike) Execute(ctx context.Context, args json.RawMessage) (string, error) {
	id, err := postIDArg("twitter_like", args)
	if err != nil {
		return "", err
	}
	if err := t.c.Like(ctx, id); err != nil {
		return "", fmt.Errorf("twitter_like: %w", err)
	}
	out, _ := json.Marshal(map[string]any{"liked": true, "post_id": id})
	return string(out), nil
}

type TwitterRepost struct{ c TwitterClient }

func NewTwitterRepost(c TwitterClient) *TwitterRepost { return &TwitterRepost{c: c} }

func (TwitterRepost) Name() string   { return "twitter_repost" }
func (TwitterRepost) Tags() []string { return []string{"twitter", "write"} }

func (TwitterRepost) Spec() openai.Tool {
	return openai.Tool{
		Type: openai.ToolTypeFunction,
		Function: &openai.FunctionDefinition{
			Name:        "twitter_repost",
			Description: "Repost (retweet) an X post from the bot's own account. Pass the post as post_id (numeric id or x.com URL).",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"post_id": map[string]any{"type": "string", "description": "Numeric post id or x.com URL to repost."},
				},
				"required": []string{"post_id"},
			},
		},
	}
}

func (t *TwitterRepost) Execute(ctx context.Context, args json.RawMessage) (string, error) {
	id, err := postIDArg("twitter_repost", args)
	if err != nil {
		return "", err
	}
	if err := t.c.Repost(ctx, id); err != nil {
		return "", fmt.Errorf("twitter_repost: %w", err)
	}
	out, _ := json.Marshal(map[string]any{"reposted": true, "post_id": id})
	return string(out), nil
}

type TwitterDelete struct{ c TwitterClient }

func NewTwitterDelete(c TwitterClient) *TwitterDelete { return &TwitterDelete{c: c} }

func (TwitterDelete) Name() string   { return "twitter_delete" }
func (TwitterDelete) Tags() []string { return []string{"twitter", "write"} }

func (TwitterDelete) Spec() openai.Tool {
	return openai.Tool{
		Type: openai.ToolTypeFunction,
		Function: &openai.FunctionDefinition{
			Name:        "twitter_delete",
			Description: "Delete one of the bot's OWN posts by id or x.com URL. This is irreversible. Returns whether X confirmed the deletion.",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"post_id": map[string]any{"type": "string", "description": "Numeric post id or x.com URL of your own post to delete."},
				},
				"required": []string{"post_id"},
			},
		},
	}
}

func (t *TwitterDelete) Execute(ctx context.Context, args json.RawMessage) (string, error) {
	id, err := postIDArg("twitter_delete", args)
	if err != nil {
		return "", err
	}
	deleted, err := t.c.DeletePost(ctx, id)
	if err != nil {
		return "", fmt.Errorf("twitter_delete: %w", err)
	}
	out, _ := json.Marshal(map[string]any{"deleted": deleted, "post_id": id})
	return string(out), nil
}

func postIDArg(tool string, args json.RawMessage) (string, error) {
	var p struct {
		PostID string `json:"post_id"`
	}
	if err := json.Unmarshal(args, &p); err != nil {
		return "", fmt.Errorf("%s: invalid arguments: %w", tool, err)
	}
	id := extractPostID(p.PostID)
	if id == "" {
		return "", fmt.Errorf("%s: post_id is required", tool)
	}
	return id, nil
}

func marshalPosts(base map[string]any, posts []twitter.Post, note string) string {
	if base == nil {
		base = map[string]any{}
	}
	base["count"] = len(posts)
	base["results"] = posts
	if note != "" {
		base["note"] = note
	}
	out, _ := json.Marshal(base)
	return string(out)
}
