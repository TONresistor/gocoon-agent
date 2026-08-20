package twitter

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

const apiBase = "https://api.x.com"

const (
	postFields = "created_at,public_metrics,author_id"
	userFields = "username,name"
)

type Client struct {
	creds Credentials
	http  *http.Client

	mu         sync.Mutex
	selfID     string
	selfHandle string
}

func NewClient(creds Credentials) *Client {
	return &Client{
		creds: creds,
		http: &http.Client{
			Timeout: 30 * time.Second,
			Transport: &http.Transport{
				MaxIdleConns:        4,
				MaxIdleConnsPerHost: 2,
				IdleConnTimeout:     60 * time.Second,
			},
		},
	}
}

func (c *Client) Configured() bool { return c != nil && c.creds.complete() }

type Post struct {
	ID           string `json:"id"`
	Text         string `json:"text"`
	AuthorID     string `json:"author_id,omitempty"`
	AuthorName   string `json:"author_name,omitempty"`
	AuthorHandle string `json:"author_handle,omitempty"`
	CreatedAt    string `json:"created_at,omitempty"`
	LikeCount    int    `json:"like_count,omitempty"`
	ReplyCount   int    `json:"reply_count,omitempty"`
	RepostCount  int    `json:"repost_count,omitempty"`
	URL          string `json:"url,omitempty"`
}

type User struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Username string `json:"username"`
}

func (c *Client) CreatePost(ctx context.Context, text, replyToID string) (Post, error) {
	body := map[string]any{"text": text}
	if replyToID != "" {
		body["reply"] = map[string]any{"in_reply_to_tweet_id": replyToID}
	}
	var resp struct {
		Data struct {
			ID   string `json:"id"`
			Text string `json:"text"`
		} `json:"data"`
	}
	if err := c.do(ctx, http.MethodPost, "/2/tweets", nil, body, &resp); err != nil {
		return Post{}, err
	}
	_ = c.ensureSelf(ctx)
	return Post{
		ID:   resp.Data.ID,
		Text: resp.Data.Text,
		URL:  postURL(c.handle(), resp.Data.ID),
	}, nil
}

func (c *Client) Like(ctx context.Context, postID string) error {
	if err := c.ensureSelf(ctx); err != nil {
		return err
	}
	return c.do(ctx, http.MethodPost, "/2/users/"+c.selfID+"/likes", nil, map[string]any{"tweet_id": postID}, nil)
}

func (c *Client) Repost(ctx context.Context, postID string) error {
	if err := c.ensureSelf(ctx); err != nil {
		return err
	}
	return c.do(ctx, http.MethodPost, "/2/users/"+c.selfID+"/retweets", nil, map[string]any{"tweet_id": postID}, nil)
}

func (c *Client) DeletePost(ctx context.Context, postID string) (bool, error) {
	var resp struct {
		Data struct {
			Deleted bool `json:"deleted"`
		} `json:"data"`
	}
	if err := c.do(ctx, http.MethodDelete, "/2/tweets/"+url.PathEscape(postID), nil, nil, &resp); err != nil {
		return false, err
	}
	return resp.Data.Deleted, nil
}

func (c *Client) SearchRecent(ctx context.Context, query string, maxResults int) ([]Post, error) {
	q := url.Values{}
	q.Set("query", query)
	q.Set("max_results", strconv.Itoa(maxResults))
	setReadFields(q)
	var resp listResponse
	if err := c.do(ctx, http.MethodGet, "/2/tweets/search/recent", q, nil, &resp); err != nil {
		return nil, err
	}
	return resp.posts(), nil
}

func (c *Client) Mentions(ctx context.Context, maxResults int) ([]Post, error) {
	if err := c.ensureSelf(ctx); err != nil {
		return nil, err
	}
	q := url.Values{}
	q.Set("max_results", strconv.Itoa(maxResults))
	setReadFields(q)
	var resp listResponse
	if err := c.do(ctx, http.MethodGet, "/2/users/"+c.selfID+"/mentions", q, nil, &resp); err != nil {
		return nil, err
	}
	return resp.posts(), nil
}

func (c *Client) UserPosts(ctx context.Context, username string, maxResults int) ([]Post, error) {
	u, err := c.UserByUsername(ctx, username)
	if err != nil {
		return nil, err
	}
	q := url.Values{}
	q.Set("max_results", strconv.Itoa(maxResults))
	setReadFields(q)
	var resp listResponse
	if err := c.do(ctx, http.MethodGet, "/2/users/"+u.ID+"/tweets", q, nil, &resp); err != nil {
		return nil, err
	}

	if len(resp.Includes.Users) == 0 {
		resp.Includes.Users = []User{u}
	}
	return resp.posts(), nil
}

func (c *Client) GetPost(ctx context.Context, postID string) (Post, error) {
	q := url.Values{}
	setReadFields(q)
	var resp struct {
		Data     apiPost  `json:"data"`
		Includes includes `json:"includes"`
	}
	if err := c.do(ctx, http.MethodGet, "/2/tweets/"+url.PathEscape(postID), q, nil, &resp); err != nil {
		return Post{}, err
	}
	return toPost(resp.Data, resp.Includes.Users), nil
}

func (c *Client) UserByUsername(ctx context.Context, username string) (User, error) {
	username = strings.TrimPrefix(strings.TrimSpace(username), "@")
	if username == "" {
		return User{}, fmt.Errorf("x api: empty username")
	}
	var resp struct {
		Data User `json:"data"`
	}
	if err := c.do(ctx, http.MethodGet, "/2/users/by/username/"+url.PathEscape(username), nil, nil, &resp); err != nil {
		return User{}, err
	}
	if resp.Data.ID == "" {
		return User{}, fmt.Errorf("x api: user @%s not found", username)
	}
	return resp.Data, nil
}

func (c *Client) Me(ctx context.Context) (User, error) {
	var resp struct {
		Data User `json:"data"`
	}
	if err := c.do(ctx, http.MethodGet, "/2/users/me", nil, nil, &resp); err != nil {
		return User{}, err
	}
	return resp.Data, nil
}

func setReadFields(q url.Values) {
	q.Set("tweet.fields", postFields)
	q.Set("expansions", "author_id")
	q.Set("user.fields", userFields)
}

func (c *Client) ensureSelf(ctx context.Context) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.selfID != "" {
		return nil
	}
	u, err := c.Me(ctx)
	if err != nil {
		return err
	}
	c.selfID, c.selfHandle = u.ID, u.Username
	return nil
}

func (c *Client) handle() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.selfHandle
}

func (c *Client) do(ctx context.Context, method, path string, query url.Values, body any, out any) error {
	if !c.Configured() {
		return fmt.Errorf("x api: keys not configured")
	}
	rawURL := apiBase + path

	var bodyReader io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		bodyReader = bytes.NewReader(b)
	}

	fullURL := rawURL
	if len(query) > 0 {
		fullURL = rawURL + "?" + encodeQuery(query)
	}
	req, err := http.NewRequestWithContext(ctx, method, fullURL, bodyReader)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", c.creds.authHeader(method, rawURL, query))
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("x api: request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1024*1024))
	if resp.StatusCode/100 != 2 {
		return parseAPIError(resp.StatusCode, raw)
	}
	if out != nil {
		if err := json.Unmarshal(raw, out); err != nil {
			return fmt.Errorf("x api: decode: %w", err)
		}
	}
	return nil
}

func parseAPIError(status int, body []byte) error {
	var e struct {
		Title  string `json:"title"`
		Detail string `json:"detail"`
		Errors []struct {
			Message string `json:"message"`
		} `json:"errors"`
	}
	_ = json.Unmarshal(body, &e)
	msg := strings.TrimSpace(e.Detail)
	if msg == "" && len(e.Errors) > 0 {
		msg = strings.TrimSpace(e.Errors[0].Message)
	}
	if msg == "" {
		msg = strings.TrimSpace(e.Title)
	}

	switch status {
	case http.StatusUnauthorized:
		return fmt.Errorf("x api 401: authentication failed - verify the four X API keys (API key/secret + access token/secret) and that the app has read+write permission")
	case http.StatusForbidden:
		if msg == "" {
			msg = "not permitted (the X app may be read-only, or the account/plan can't perform this action)"
		}
		return fmt.Errorf("x api 403: %s", msg)
	case http.StatusTooManyRequests:
		return fmt.Errorf("x api 429: rate limit reached - wait before retrying")
	case http.StatusNotFound:
		if msg == "" {
			msg = "not found (the post may be deleted, protected, or the id/username is wrong)"
		}
		return fmt.Errorf("x api 404: %s", msg)
	}
	if msg == "" {
		msg = strings.TrimSpace(string(body))
	}
	return fmt.Errorf("x api %d: %s", status, msg)
}

type apiPost struct {
	ID            string `json:"id"`
	Text          string `json:"text"`
	AuthorID      string `json:"author_id"`
	CreatedAt     string `json:"created_at"`
	PublicMetrics struct {
		LikeCount    int `json:"like_count"`
		ReplyCount   int `json:"reply_count"`
		RetweetCount int `json:"retweet_count"`
		QuoteCount   int `json:"quote_count"`
	} `json:"public_metrics"`
}

type includes struct {
	Users []User `json:"users"`
}

type listResponse struct {
	Data     []apiPost `json:"data"`
	Includes includes  `json:"includes"`
}

func (r listResponse) posts() []Post {
	out := make([]Post, 0, len(r.Data))
	for _, p := range r.Data {
		out = append(out, toPost(p, r.Includes.Users))
	}
	return out
}

func toPost(p apiPost, users []User) Post {
	var author User
	for _, u := range users {
		if u.ID == p.AuthorID {
			author = u
			break
		}
	}
	return Post{
		ID:           p.ID,
		Text:         p.Text,
		AuthorID:     p.AuthorID,
		AuthorName:   author.Name,
		AuthorHandle: author.Username,
		CreatedAt:    p.CreatedAt,
		LikeCount:    p.PublicMetrics.LikeCount,
		ReplyCount:   p.PublicMetrics.ReplyCount,
		RepostCount:  p.PublicMetrics.RetweetCount,
		URL:          postURL(author.Username, p.ID),
	}
}

func postURL(handle, id string) string {
	if id == "" {
		return ""
	}
	if handle == "" {
		return "https://x.com/i/web/status/" + id
	}
	return "https://x.com/" + handle + "/status/" + id
}
