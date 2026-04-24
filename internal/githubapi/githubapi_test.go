package githubapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestClientUser(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/user" {
			t.Fatalf("unexpected path %q", r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer test-token" {
			t.Fatalf("missing bearer token, got %q", got)
		}
		if got := r.Header.Get("Accept"); got != "application/vnd.github+json" {
			t.Fatalf("missing accept header, got %q", got)
		}
		_ = json.NewEncoder(w).Encode(map[string]string{
			"login":      "octocat",
			"name":       "The Octocat",
			"avatar_url": "https://example.com/a.png",
		})
	}))
	defer srv.Close()

	c := NewClient("test-token", WithBaseURL(srv.URL))
	u, err := c.User(context.Background())
	if err != nil {
		t.Fatalf("User: %v", err)
	}
	if u.Login != "octocat" {
		t.Fatalf("got login %q", u.Login)
	}
	if u.Name != "The Octocat" {
		t.Fatalf("got name %q", u.Name)
	}
}

func TestClientOrgsPaginates(t *testing.T) {
	calls := 0
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, "/user/orgs") {
			t.Fatalf("unexpected path %q", r.URL.Path)
		}
		calls++
		switch r.URL.Query().Get("page") {
		case "", "1":
			w.Header().Set("Link", fmt.Sprintf(`<%s/user/orgs?page=2&per_page=100>; rel="next"`, srv.URL))
			_ = json.NewEncoder(w).Encode([]map[string]string{{"login": "orgA"}})
		case "2":
			_ = json.NewEncoder(w).Encode([]map[string]string{{"login": "orgB"}})
		default:
			t.Fatalf("unexpected page %q", r.URL.Query().Get("page"))
		}
	}))
	defer srv.Close()

	c := NewClient("t", WithBaseURL(srv.URL))
	orgs, err := c.Orgs(context.Background())
	if err != nil {
		t.Fatalf("Orgs: %v", err)
	}
	if calls != 2 {
		t.Fatalf("expected 2 calls, got %d", calls)
	}
	if len(orgs) != 2 || orgs[0].Login != "orgA" || orgs[1].Login != "orgB" {
		t.Fatalf("unexpected orgs: %+v", orgs)
	}
}

func TestClientListReposScopes(t *testing.T) {
	scenarios := []struct {
		name      string
		opts      RepoListOptions
		wantPath  string
		wantQuery string
	}{
		{
			name:      "all",
			opts:      RepoListOptions{Scope: ScopeAll},
			wantPath:  "/user/repos",
			wantQuery: "affiliation=owner,collaborator,organization_member",
		},
		{
			name:      "mine",
			opts:      RepoListOptions{Scope: ScopeMine},
			wantPath:  "/user/repos",
			wantQuery: "affiliation=owner",
		},
		{
			name:      "org",
			opts:      RepoListOptions{Scope: ScopeOrg, Org: "my-org"},
			wantPath:  "/orgs/my-org/repos",
			wantQuery: "sort=updated",
		},
	}

	for _, sc := range scenarios {
		t.Run(sc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != sc.wantPath {
					t.Fatalf("path = %q, want %q", r.URL.Path, sc.wantPath)
				}
				if !strings.Contains(r.URL.RawQuery, sc.wantQuery) {
					t.Fatalf("query = %q, want it to contain %q", r.URL.RawQuery, sc.wantQuery)
				}
				_ = json.NewEncoder(w).Encode([]map[string]any{
					{
						"name":              "redigo",
						"full_name":         "me/redigo",
						"private":           false,
						"language":          "Go",
						"stargazers_count":  42,
						"updated_at":        time.Now().Format(time.RFC3339),
						"pushed_at":         time.Now().Format(time.RFC3339),
						"default_branch":    "main",
						"html_url":          "https://github.com/me/redigo",
						"ssh_url":           "git@github.com:me/redigo.git",
						"clone_url":         "https://github.com/me/redigo.git",
						"owner": map[string]string{
							"login":      "me",
							"avatar_url": "https://example.com/me.png",
						},
					},
				})
			}))
			defer srv.Close()

			c := NewClient("t", WithBaseURL(srv.URL))
			repos, err := c.ListRepos(context.Background(), sc.opts)
			if err != nil {
				t.Fatalf("ListRepos: %v", err)
			}
			if len(repos) != 1 {
				t.Fatalf("want 1 repo, got %d", len(repos))
			}
			r := repos[0]
			if r.NameWithOwner != "me/redigo" || r.Owner != "me" || r.Name != "redigo" {
				t.Fatalf("unexpected mapping: %+v", r)
			}
			if r.Language != "Go" || r.Stars != 42 {
				t.Fatalf("unexpected metadata: %+v", r)
			}
			if r.OwnerAvatar != "https://example.com/me.png" {
				t.Fatalf("owner avatar not mapped: %q", r.OwnerAvatar)
			}
		})
	}
}

func TestClientListReposRespectsLimit(t *testing.T) {
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Always return 2 items regardless of pagination.
		w.Header().Set("Link", fmt.Sprintf(`<%s/user/repos?page=2>; rel="next"`, srv.URL))
		_ = json.NewEncoder(w).Encode([]map[string]any{
			{"name": "a", "full_name": "me/a", "owner": map[string]string{"login": "me"}},
			{"name": "b", "full_name": "me/b", "owner": map[string]string{"login": "me"}},
		})
	}))
	defer srv.Close()

	c := NewClient("t", WithBaseURL(srv.URL))
	repos, err := c.ListRepos(context.Background(), RepoListOptions{Scope: ScopeMine, Limit: 2})
	if err != nil {
		t.Fatalf("ListRepos: %v", err)
	}
	if len(repos) != 2 {
		t.Fatalf("expected 2 repos (limit), got %d", len(repos))
	}
}

func TestClientErrorMapping(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_ = json.NewEncoder(w).Encode(map[string]string{"message": "Bad credentials"})
	}))
	defer srv.Close()

	c := NewClient("t", WithBaseURL(srv.URL))
	_, err := c.User(context.Background())
	if err == nil {
		t.Fatal("expected error")
	}
	apiErr, ok := err.(*APIError)
	if !ok {
		t.Fatalf("want *APIError, got %T: %v", err, err)
	}
	if apiErr.Status != http.StatusUnauthorized {
		t.Fatalf("status = %d", apiErr.Status)
	}
	if !strings.Contains(apiErr.Message, "Bad credentials") {
		t.Fatalf("message = %q", apiErr.Message)
	}
}

func TestNextLinkStripsBaseURL(t *testing.T) {
	header := `<https://api.github.com/user/repos?page=2>; rel="next", <https://api.github.com/user/repos?page=34>; rel="last"`
	got := nextLink(header, "https://api.github.com")
	if got != "/user/repos?page=2" {
		t.Fatalf("got %q", got)
	}
}

func TestNextLinkReturnsEmptyWhenAbsent(t *testing.T) {
	header := `<https://api.github.com/user/repos?page=34>; rel="last"`
	if got := nextLink(header, "https://api.github.com"); got != "" {
		t.Fatalf("expected empty, got %q", got)
	}
}

func TestSanitizeRepoName(t *testing.T) {
	cases := []struct {
		in, want string
	}{
		{"my-repo", "my-repo"},
		{"My.Repo_1", "My.Repo_1"},
		{"weird name with spaces", "weird-name-with-spaces"},
		{"...leading dots...", "leading-dots"},
		{"", "repo"},
		{"!!!", "repo"},
	}
	for _, c := range cases {
		if got := SanitizeRepoName(c.in); got != c.want {
			t.Errorf("SanitizeRepoName(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}
