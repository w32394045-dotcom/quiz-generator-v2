package search

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"quiz-generator/internal/config"
)

// Client wraps the Tavily REST API.
type Client struct {
	apiKey  string
	baseURL string
	maxRes  int
	http    *http.Client
}

type SearchResult struct {
	Title   string `json:"title"`
	URL     string `json:"url"`
	Content string `json:"content"`
}

type searchResponse struct {
	Results []SearchResult `json:"results"`
}

func NewClient(cfg config.TavilyConfig) *Client {
	if cfg.BaseURL == "" {
		cfg.BaseURL = "https://api.tavily.com"
	}
	if cfg.MaxResults <= 0 {
		cfg.MaxResults = 5
	}
	return &Client{
		apiKey:  cfg.APIKey,
		baseURL: cfg.BaseURL,
		maxRes:  cfg.MaxResults,
		http:    &http.Client{Timeout: 30 * time.Second},
	}
}

// Available reports whether an API key is configured.
func (c *Client) Available() bool {
	return c.apiKey != ""
}

// Search runs a query and returns the top results, or an error.
func (c *Client) Search(ctx context.Context, query string) ([]SearchResult, error) {
	if !c.Available() {
		return nil, fmt.Errorf("Tavily API key 未配置")
	}
	body, _ := json.Marshal(map[string]any{
		"query":        query,
		"search_depth": "advanced",
		"max_results":  c.maxRes,
		"include_answer": true,
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/search", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.apiKey)

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("tavily search: %w", err)
	}
	defer resp.Body.Close()

	data, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("tavily search: HTTP %d: %s", resp.StatusCode, truncate(string(data), 300))
	}
	var sr searchResponse
	if err := json.Unmarshal(data, &sr); err != nil {
		return nil, fmt.Errorf("tavily search: parse response: %w", err)
	}
	return sr.Results, nil
}

// FormatResults renders search results as a compact reference block for the prompt.
func FormatResults(results []SearchResult) string {
	if len(results) == 0 {
		return ""
	}
	var sb strings.Builder
	for i, r := range results {
		title := r.Title
		if title == "" {
			title = r.URL
		}
		fmt.Fprintf(&sb, "[%d] %s\n来源: %s\n内容: %s\n\n", i+1, title, r.URL, truncate(r.Content, 500))
	}
	return sb.String()
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}
