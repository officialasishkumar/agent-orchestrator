// Package githubapi is a minimal GitHub REST client used by the worktreectl
// service layer. It reuses the user's existing `gh` CLI authentication rather
// than requiring a separate token, and exposes just the endpoints the app
// needs (current user, orgs, repos accessible to the user).
package githubapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os/exec"
	"regexp"
	"strings"
	"time"
)

const (
	defaultBaseURL = "https://api.github.com"
	defaultTimeout = 15 * time.Second
	userAgent      = "worktreectl"
)

// ErrGhNotInstalled is returned when the gh CLI is not on PATH.
var ErrGhNotInstalled = errors.New("gh CLI is not installed")

// ErrGhNotAuthenticated is returned when gh is installed but has no valid
// token for github.com.
var ErrGhNotAuthenticated = errors.New("gh is installed but not authenticated (run: gh auth login)")

// GhInstalled reports whether the `gh` binary is available on PATH.
func GhInstalled() bool {
	_, err := exec.LookPath("gh")
	return err == nil
}

// TokenFromGh reads the stored github.com token from the gh CLI.
func TokenFromGh(ctx context.Context) (string, error) {
	if !GhInstalled() {
		return "", ErrGhNotInstalled
	}
	cmd := exec.CommandContext(ctx, "gh", "auth", "token", "-h", "github.com")
	out, err := cmd.Output()
	if err != nil {
		return "", ErrGhNotAuthenticated
	}
	token := strings.TrimSpace(string(out))
	if token == "" {
		return "", ErrGhNotAuthenticated
	}
	return token, nil
}

// User is the subset of the authenticated user we care about.
type User struct {
	Login     string `json:"login"`
	Name      string `json:"name,omitempty"`
	AvatarURL string `json:"avatar_url,omitempty"`
}

// Org is the subset of an organization we care about.
type Org struct {
	Login     string `json:"login"`
	AvatarURL string `json:"avatar_url,omitempty"`
}

// Repo is the subset of a GitHub repository we care about.
type Repo struct {
	NameWithOwner string    `json:"name_with_owner"`
	Owner         string    `json:"owner"`
	Name          string    `json:"name"`
	Description   string    `json:"description"`
	Private       bool      `json:"private"`
	Fork          bool      `json:"fork"`
	Archived      bool      `json:"archived"`
	Language      string    `json:"language,omitempty"`
	Stars         int       `json:"stars"`
	UpdatedAt     time.Time `json:"updated_at"`
	PushedAt      time.Time `json:"pushed_at"`
	DefaultBranch string    `json:"default_branch,omitempty"`
	HTMLURL       string    `json:"html_url"`
	SSHURL        string    `json:"ssh_url,omitempty"`
	CloneURL      string    `json:"clone_url,omitempty"`
	OwnerAvatar   string    `json:"owner_avatar,omitempty"`
}

// rawRepo is the raw wire shape we parse from GitHub.
type rawRepo struct {
	Name        string `json:"name"`
	FullName    string `json:"full_name"`
	Description string `json:"description"`
	Private     bool   `json:"private"`
	Fork        bool   `json:"fork"`
	Archived    bool   `json:"archived"`
	Language    string `json:"language"`
	Stars       int    `json:"stargazers_count"`
	Owner       struct {
		Login     string `json:"login"`
		AvatarURL string `json:"avatar_url"`
	} `json:"owner"`
	UpdatedAt     time.Time `json:"updated_at"`
	PushedAt      time.Time `json:"pushed_at"`
	DefaultBranch string    `json:"default_branch"`
	HTMLURL       string    `json:"html_url"`
	SSHURL        string    `json:"ssh_url"`
	CloneURL      string    `json:"clone_url"`
}

func (r rawRepo) toRepo() Repo {
	return Repo{
		NameWithOwner: r.FullName,
		Owner:         r.Owner.Login,
		Name:          r.Name,
		Description:   r.Description,
		Private:       r.Private,
		Fork:          r.Fork,
		Archived:      r.Archived,
		Language:      r.Language,
		Stars:         r.Stars,
		UpdatedAt:     r.UpdatedAt,
		PushedAt:      r.PushedAt,
		DefaultBranch: r.DefaultBranch,
		HTMLURL:       r.HTMLURL,
		SSHURL:        r.SSHURL,
		CloneURL:      r.CloneURL,
		OwnerAvatar:   r.Owner.AvatarURL,
	}
}

// APIError wraps an HTTP-level failure from the GitHub API.
type APIError struct {
	Status  int
	Message string
}

func (e *APIError) Error() string {
	return fmt.Sprintf("github api error %d: %s", e.Status, e.Message)
}

// Client performs authenticated calls against the GitHub REST API.
type Client struct {
	token      string
	baseURL    string
	httpClient *http.Client
}

// ClientOption configures a Client.
type ClientOption func(*Client)

// WithBaseURL overrides the GitHub API base URL (used in tests).
func WithBaseURL(u string) ClientOption { return func(c *Client) { c.baseURL = u } }

// WithHTTPClient overrides the underlying HTTP client.
func WithHTTPClient(h *http.Client) ClientOption { return func(c *Client) { c.httpClient = h } }

// NewClient creates a new GitHub REST client bound to the given token.
func NewClient(token string, opts ...ClientOption) *Client {
	c := &Client{
		token:      token,
		baseURL:    defaultBaseURL,
		httpClient: &http.Client{Timeout: defaultTimeout},
	}
	for _, opt := range opts {
		opt(c)
	}
	return c
}

func (c *Client) do(ctx context.Context, endpoint string) (*http.Response, error) {
	u := endpoint
	if !strings.HasPrefix(u, "http://") && !strings.HasPrefix(u, "https://") {
		u = c.baseURL + endpoint
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	req.Header.Set("User-Agent", userAgent)
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 400 {
		defer resp.Body.Close()
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		msg := strings.TrimSpace(string(body))
		var parsed struct {
			Message string `json:"message"`
		}
		if json.Unmarshal(body, &parsed) == nil && parsed.Message != "" {
			msg = parsed.Message
		}
		if msg == "" {
			msg = http.StatusText(resp.StatusCode)
		}
		return nil, &APIError{Status: resp.StatusCode, Message: msg}
	}
	return resp, nil
}

// User returns the authenticated user.
func (c *Client) User(ctx context.Context) (User, error) {
	resp, err := c.do(ctx, "/user")
	if err != nil {
		return User{}, err
	}
	defer resp.Body.Close()
	var u User
	if err := json.NewDecoder(resp.Body).Decode(&u); err != nil {
		return User{}, fmt.Errorf("decode /user response: %w", err)
	}
	return u, nil
}

// Orgs returns every organization the authenticated user belongs to.
func (c *Client) Orgs(ctx context.Context) ([]Org, error) {
	endpoint := "/user/orgs?per_page=100"
	var all []Org
	for i := 0; i < 5 && endpoint != ""; i++ {
		resp, err := c.do(ctx, endpoint)
		if err != nil {
			return nil, err
		}
		var page []Org
		if err := json.NewDecoder(resp.Body).Decode(&page); err != nil {
			resp.Body.Close()
			return nil, fmt.Errorf("decode /user/orgs response: %w", err)
		}
		all = append(all, page...)
		endpoint = nextLink(resp.Header.Get("Link"), c.baseURL)
		resp.Body.Close()
	}
	return all, nil
}

// RepoScope narrows which repos to fetch.
type RepoScope int

const (
	// ScopeAll fetches every repository the authenticated user can access
	// (owner + collaborator + organization_member).
	ScopeAll RepoScope = iota
	// ScopeMine fetches only repos owned by the authenticated user.
	ScopeMine
	// ScopeOrg fetches repos belonging to a specific organization.
	ScopeOrg
)

// RepoListOptions narrows a repo listing call.
type RepoListOptions struct {
	Scope RepoScope
	Org   string // required when Scope == ScopeOrg
	Limit int    // optional cap; default 300
}

// ListRepos returns repos matching the scope/owner filter. Pagination follows
// the GitHub Link header up to `Limit` or 300 results, whichever is smaller.
func (c *Client) ListRepos(ctx context.Context, opts RepoListOptions) ([]Repo, error) {
	limit := opts.Limit
	if limit <= 0 || limit > 300 {
		limit = 300
	}
	var endpoint string
	switch opts.Scope {
	case ScopeMine:
		endpoint = "/user/repos?affiliation=owner&sort=updated&direction=desc&per_page=100"
	case ScopeOrg:
		org := strings.TrimSpace(opts.Org)
		if org == "" {
			return nil, errors.New("ScopeOrg requires opts.Org")
		}
		endpoint = "/orgs/" + url.PathEscape(org) + "/repos?sort=updated&direction=desc&per_page=100"
	default:
		endpoint = "/user/repos?affiliation=owner,collaborator,organization_member&sort=updated&direction=desc&per_page=100"
	}

	out := make([]Repo, 0, 100)
	for endpoint != "" && len(out) < limit {
		resp, err := c.do(ctx, endpoint)
		if err != nil {
			return nil, err
		}
		var page []rawRepo
		if err := json.NewDecoder(resp.Body).Decode(&page); err != nil {
			resp.Body.Close()
			return nil, fmt.Errorf("decode repo list response: %w", err)
		}
		for _, r := range page {
			out = append(out, r.toRepo())
			if len(out) >= limit {
				break
			}
		}
		endpoint = nextLink(resp.Header.Get("Link"), c.baseURL)
		resp.Body.Close()
	}
	return out, nil
}

var linkRe = regexp.MustCompile(`<([^>]+)>;\s*rel="([^"]+)"`)

// nextLink extracts the URL for rel="next" from a GitHub Link header.
// If the URL is absolute and shares the given baseURL, the baseURL is stripped
// so the resulting value can be passed back to Client.do.
func nextLink(header, baseURL string) string {
	if header == "" {
		return ""
	}
	matches := linkRe.FindAllStringSubmatch(header, -1)
	for _, m := range matches {
		if len(m) != 3 || m[2] != "next" {
			continue
		}
		next := strings.TrimSpace(m[1])
		if baseURL != "" && strings.HasPrefix(next, baseURL) {
			next = strings.TrimPrefix(next, baseURL)
		}
		return next
	}
	return ""
}

// SanitizeRepoName turns a GitHub repo name into a safe local registry key
// (letters, digits, dot, underscore, hyphen only).
func SanitizeRepoName(name string) string {
	name = strings.TrimSpace(name)
	safe := strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
			return r
		case r == '-', r == '_', r == '.':
			return r
		}
		return '-'
	}, name)
	safe = strings.Trim(safe, "-._")
	if safe == "" {
		safe = "repo"
	}
	return safe
}
