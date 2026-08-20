package tools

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
	"time"

	"github.com/sashabaranov/go-openai"
)

const (
	tavilySearchURL  = "https://api.tavily.com/search"
	tavilyExtractURL = "https://api.tavily.com/extract"

	maxSnippetLen     = 2_000
	maxFetchTextLen   = 12_000
	defaultSearchHits = 5
	maxSearchHits     = 10
)

var tavilyHTTPClient = &http.Client{
	Timeout: 30 * time.Second,
	Transport: &http.Transport{
		MaxIdleConns:        4,
		MaxIdleConnsPerHost: 2,
		IdleConnTimeout:     60 * time.Second,
	},
}

func tavilyPostJSON(ctx context.Context, endpoint, apiKey string, payload map[string]any) ([]byte, error) {
	if apiKey == "" {
		return nil, fmt.Errorf("tavily: api key not configured")
	}
	payload["api_key"] = apiKey
	buf, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(buf))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	resp, err := tavilyHTTPClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1024*1024))
	if resp.StatusCode/100 != 2 {
		return nil, fmt.Errorf("tavily http %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	return body, nil
}

func truncateString(s string, max int) string {
	if max <= 0 || len(s) <= max {
		return s
	}
	return s[:max] + "…(truncated)"
}

type WebSearch struct{ apiKey string }

func NewWebSearch(apiKey string) *WebSearch { return &WebSearch{apiKey: apiKey} }

func (WebSearch) Name() string   { return "web_search" }
func (WebSearch) Tags() []string { return []string{"web"} }

func (WebSearch) Spec() openai.Tool {
	return openai.Tool{
		Type: openai.ToolTypeFunction,
		Function: &openai.FunctionDefinition{
			Name:        "web_search",
			Description: "Search the live web. Returns a list of results with title, URL, and a short content snippet, plus an optional one-paragraph answer. Use this whenever the user asks about current events, recent facts, or anything not in the model's training data. The returned results are authoritative and current: base your answer strictly on them and cite only URLs that appear in them — do not rely on your own (stale) training for dated facts.",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"query": map[string]any{
						"type":        "string",
						"description": "Search query in plain English.",
					},
					"count": map[string]any{
						"type":        "integer",
						"description": fmt.Sprintf("Number of results (1..%d, default %d).", maxSearchHits, defaultSearchHits),
					},
					"topic": map[string]any{
						"type":        "string",
						"enum":        []string{"general", "news", "finance"},
						"description": "Search topic. Use \"news\" for recent events, \"finance\" for market questions, otherwise \"general\".",
					},
				},
				"required": []string{"query"},
			},
		},
	}
}

func (w *WebSearch) Execute(ctx context.Context, args json.RawMessage) (string, error) {
	var p struct {
		Query string `json:"query"`
		Count int    `json:"count"`
		Topic string `json:"topic"`
	}
	if err := json.Unmarshal(args, &p); err != nil {
		return "", fmt.Errorf("web_search: invalid arguments: %w", err)
	}
	if strings.TrimSpace(p.Query) == "" {
		return "", fmt.Errorf("web_search: missing query")
	}
	if p.Count <= 0 {
		p.Count = defaultSearchHits
	}
	if p.Count > maxSearchHits {
		p.Count = maxSearchHits
	}
	if p.Topic == "" {
		p.Topic = "general"
	}

	body, err := tavilyPostJSON(ctx, tavilySearchURL, w.apiKey, map[string]any{
		"query":          p.Query,
		"max_results":    p.Count,
		"topic":          p.Topic,
		"search_depth":   "basic",
		"include_answer": true,
	})
	if err != nil {
		return "", fmt.Errorf("web_search: %w", err)
	}

	var raw struct {
		Answer  string `json:"answer"`
		Results []struct {
			Title   string  `json:"title"`
			URL     string  `json:"url"`
			Content string  `json:"content"`
			Score   float64 `json:"score"`
		} `json:"results"`
	}
	if err := json.Unmarshal(body, &raw); err != nil {
		return "", fmt.Errorf("web_search: decode: %w", err)
	}
	type result struct {
		Title   string  `json:"title"`
		URL     string  `json:"url"`
		Content string  `json:"content"`
		Score   float64 `json:"score"`
	}
	results := make([]result, 0, len(raw.Results))
	for _, r := range raw.Results {
		results = append(results, result{
			Title:   r.Title,
			URL:     r.URL,
			Content: truncateString(r.Content, maxSnippetLen),
			Score:   r.Score,
		})
	}
	out := map[string]any{
		"query":   p.Query,
		"answer":  raw.Answer,
		"results": results,
	}
	js, _ := json.Marshal(out)
	return string(js), nil
}

type WebFetch struct{ apiKey string }

func NewWebFetch(apiKey string) *WebFetch { return &WebFetch{apiKey: apiKey} }

func (WebFetch) Name() string   { return "web_fetch" }
func (WebFetch) Tags() []string { return []string{"web"} }

func (WebFetch) Spec() openai.Tool {
	return openai.Tool{
		Type: openai.ToolTypeFunction,
		Function: &openai.FunctionDefinition{
			Name:        "web_fetch",
			Description: "Fetch a URL and return its readable text content. http/https only. Use this when web_search returns a promising result and you need the full text of a specific page.",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"url": map[string]any{
						"type":        "string",
						"description": "URL to fetch (http or https).",
					},
				},
				"required": []string{"url"},
			},
		},
	}
}

func (w *WebFetch) Execute(ctx context.Context, args json.RawMessage) (string, error) {
	var p struct {
		URL string `json:"url"`
	}
	if err := json.Unmarshal(args, &p); err != nil {
		return "", fmt.Errorf("web_fetch: invalid arguments: %w", err)
	}
	parsed, err := url.Parse(strings.TrimSpace(p.URL))
	if err != nil || parsed.Host == "" {
		return "", fmt.Errorf("web_fetch: invalid url")
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return "", fmt.Errorf("web_fetch: only http/https are allowed (got %q)", parsed.Scheme)
	}
	if reason, blocked := isInternalHost(parsed.Hostname()); blocked {
		return "", fmt.Errorf("web_fetch: %s", reason)
	}

	body, err := tavilyPostJSON(ctx, tavilyExtractURL, w.apiKey, map[string]any{
		"urls": []string{parsed.String()},
	})
	if err != nil {
		return "", fmt.Errorf("web_fetch: %w", err)
	}
	var raw struct {
		Results []struct {
			URL        string `json:"url"`
			RawContent string `json:"raw_content"`
		} `json:"results"`
		FailedResults []struct {
			URL   string `json:"url"`
			Error string `json:"error"`
		} `json:"failed_results"`
	}
	if err := json.Unmarshal(body, &raw); err != nil {
		return "", fmt.Errorf("web_fetch: decode: %w", err)
	}
	if len(raw.Results) == 0 {
		reason := ""
		if len(raw.FailedResults) > 0 {
			reason = raw.FailedResults[0].Error
		}
		return "", fmt.Errorf("web_fetch: extraction failed: %s", reason)
	}
	r := raw.Results[0]
	out := map[string]any{
		"url":  r.URL,
		"text": truncateString(r.RawContent, maxFetchTextLen),
	}
	js, _ := json.Marshal(out)
	return string(js), nil
}

func isInternalHost(host string) (string, bool) {
	host = strings.ToLower(strings.TrimSpace(host))
	if host == "" {
		return "missing host", true
	}
	switch host {
	case "localhost", "127.0.0.1", "::1", "0.0.0.0":
		return "loopback address blocked", true
	case "169.254.169.254", "metadata", "metadata.google.internal", "metadata.aws":
		return "cloud metadata service blocked", true
	}
	if strings.HasPrefix(host, "10.") || strings.HasPrefix(host, "192.168.") {
		return "RFC1918 private network blocked", true
	}
	if strings.HasPrefix(host, "172.") {
		parts := strings.SplitN(host, ".", 3)
		if len(parts) >= 2 {
			if i, err := strconv.Atoi(parts[1]); err == nil && i >= 16 && i <= 31 {
				return "RFC1918 private network blocked", true
			}
		}
	}
	if strings.HasPrefix(host, "169.254.") {
		return "link-local network blocked", true
	}
	return "", false
}
