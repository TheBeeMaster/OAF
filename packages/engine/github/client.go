// Package github is a minimal GitHub REST/GraphQL client used by the
// reference implementation. It deliberately avoids third-party SDKs to keep
// the trusted evaluator's dependency surface small.
package github

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"time"
)

// Client talks to the GitHub API.
type Client struct {
	BaseURL string
	Token   string
	HTTP    *http.Client
}

// ErrNoToken is returned when no credentials are available.
var ErrNoToken = errors.New("no GitHub token: set GITHUB_TOKEN or GH_TOKEN, or authenticate the gh CLI")

// NewFromEnv builds a client from GITHUB_API_URL and GITHUB_TOKEN / GH_TOKEN,
// falling back to `gh auth token` when allowGH is true.
func NewFromEnv(allowGH bool) (*Client, error) {
	base := os.Getenv("GITHUB_API_URL")
	if base == "" {
		base = "https://api.github.com"
	}
	tok := os.Getenv("GITHUB_TOKEN")
	if tok == "" {
		tok = os.Getenv("GH_TOKEN")
	}
	if tok == "" && allowGH {
		if out, err := exec.Command("gh", "auth", "token").Output(); err == nil {
			tok = strings.TrimSpace(string(out))
		}
	}
	if tok == "" {
		return nil, ErrNoToken
	}
	return &Client{BaseURL: strings.TrimRight(base, "/"), Token: tok, HTTP: &http.Client{Timeout: 30 * time.Second}}, nil
}

// APIError is a non-2xx response.
type APIError struct {
	Status  int
	Message string
	URL     string
}

func (e *APIError) Error() string {
	return fmt.Sprintf("GitHub API %s: %d %s", e.URL, e.Status, e.Message)
}

const maxBody = 32 << 20

func (c *Client) do(ctx context.Context, method, rawURL string, body any, out any) (http.Header, error) {
	var rdr io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		rdr = bytes.NewReader(b)
	}
	u := rawURL
	if !strings.HasPrefix(u, "http") {
		u = c.BaseURL + u
	}
	req, err := http.NewRequestWithContext(ctx, method, u, rdr)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.Token)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	req.Header.Set("User-Agent", "oaf-af")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxBody))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		var m struct {
			Message string `json:"message"`
		}
		_ = json.Unmarshal(data, &m)
		return resp.Header, &APIError{Status: resp.StatusCode, Message: m.Message, URL: redact(u)}
	}
	if out != nil && len(data) > 0 {
		if err := json.Unmarshal(data, out); err != nil {
			return resp.Header, fmt.Errorf("decode %s: %w", redact(u), err)
		}
	}
	return resp.Header, nil
}

func redact(u string) string {
	p, err := url.Parse(u)
	if err != nil {
		return "<url>"
	}
	p.RawQuery = ""
	return p.String()
}

var nextRE = regexp.MustCompile(`<([^>]+)>;\s*rel="next"`)

// paginate GETs path and every following page, decoding each into a slice
// appended via add. limit bounds the number of pages.
func paginate[T any](ctx context.Context, c *Client, path string, limit int) ([]T, bool, error) {
	var all []T
	next := path
	for page := 0; next != ""; page++ {
		if page >= limit {
			return all, true, nil
		}
		var items []T
		h, err := c.do(ctx, http.MethodGet, next, nil, &items)
		if err != nil {
			return nil, false, err
		}
		all = append(all, items...)
		next = ""
		if m := nextRE.FindStringSubmatch(h.Get("Link")); m != nil {
			next = m[1]
		}
	}
	return all, false, nil
}

// GraphQL executes a GraphQL query.
func (c *Client) GraphQL(ctx context.Context, query string, vars map[string]any, out any) error {
	var resp struct {
		Data   json.RawMessage `json:"data"`
		Errors []struct {
			Message string `json:"message"`
		} `json:"errors"`
	}
	if _, err := c.do(ctx, http.MethodPost, "/graphql", map[string]any{"query": query, "variables": vars}, &resp); err != nil {
		return err
	}
	if len(resp.Errors) > 0 {
		msgs := make([]string, len(resp.Errors))
		for i, e := range resp.Errors {
			msgs[i] = e.Message
		}
		return fmt.Errorf("GraphQL: %s", strings.Join(msgs, "; "))
	}
	return json.Unmarshal(resp.Data, out)
}

// SplitRepo splits "owner/name".
func SplitRepo(s string) (string, string, error) {
	parts := strings.Split(s, "/")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return "", "", fmt.Errorf("repository must be owner/name, got %q", s)
	}
	return parts[0], parts[1], nil
}
