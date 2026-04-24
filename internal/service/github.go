package service

import (
	"agent-orchestrator/internal/githubapi"
	"agent-orchestrator/internal/gitops"
	"agent-orchestrator/internal/model"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

const (
	// GhCloneRootEnvVar is the environment variable used to override the
	// directory where GitHub repositories are cloned.
	GhCloneRootEnvVar = "WORKTREE_GH_CLONE_ROOT"
	// DefaultGhCloneRootDir is the default clone root (joined to the user
	// home directory when an absolute override is not set).
	DefaultGhCloneRootDir = "repos"
)

// githubClient is the subset of the githubapi.Client used by the service
// layer. A small interface lets tests substitute a fake implementation.
type githubClient interface {
	User(ctx context.Context) (githubapi.User, error)
	Orgs(ctx context.Context) ([]githubapi.Org, error)
	ListRepos(ctx context.Context, opts githubapi.RepoListOptions) ([]githubapi.Repo, error)
}

// Overridable hooks — production values are set on package init. Tests
// replace these via t.Cleanup-guarded assignments.
var (
	ghTokenFn   = githubapi.TokenFromGh
	newGhClient = func(token string) githubClient { return githubapi.NewClient(token) }
	ghCloneFn   = defaultGhClone
)

// GitHubStatus describes the current gh CLI connection state.
type GitHubStatus struct {
	Installed     bool             `json:"installed"`
	Authenticated bool             `json:"authenticated"`
	User          *githubapi.User  `json:"user,omitempty"`
	Orgs          []githubapi.Org  `json:"orgs,omitempty"`
	Message       string           `json:"message,omitempty"`
	CloneRoot     string           `json:"clone_root"`
}

// GitHubRepoView wraps a GitHub repo with registry state.
type GitHubRepoView struct {
	githubapi.Repo
	AlreadyImported bool   `json:"already_imported"`
	RegistryKey     string `json:"registry_key,omitempty"`
	LocalPath       string `json:"local_path,omitempty"`
}

// ListGitHubReposInput narrows a ListGitHubRepos call.
type ListGitHubReposInput struct {
	Scope string // "all" (default), "mine", "org"
	Org   string
	Limit int
}

// ImportGitHubRepoInput describes a single repo import request.
type ImportGitHubRepoInput struct {
	Owner          string `json:"owner"`
	Name           string `json:"name"`
	Key            string `json:"key,omitempty"`
	CloneRoot      string `json:"clone_root,omitempty"`
	PreStartScript string `json:"pre_start_script,omitempty"`
	RunScript      string `json:"run_script,omitempty"`
	ReadinessCheck string `json:"readiness_check,omitempty"`
}

// CloneRoot resolves the effective clone root for a given optional override.
func (m *Manager) CloneRoot(override string) string {
	if root := strings.TrimSpace(override); root != "" {
		return expandHome(root)
	}
	if env := strings.TrimSpace(os.Getenv(GhCloneRootEnvVar)); env != "" {
		return expandHome(env)
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		return filepath.Join(home, DefaultGhCloneRootDir)
	}
	return filepath.Join(os.TempDir(), DefaultGhCloneRootDir)
}

// GitHubStatus returns information about the current gh CLI connection.
// Non-fatal conditions (gh missing, unauthenticated) are returned as
// informational payloads rather than errors so the UI can render them.
func (m *Manager) GitHubStatus(ctx context.Context) (GitHubStatus, error) {
	status := GitHubStatus{
		Installed: githubapi.GhInstalled(),
		CloneRoot: m.CloneRoot(""),
	}
	if !status.Installed {
		status.Message = "The gh CLI is not installed. Install from https://cli.github.com/ and run `gh auth login`."
		return status, nil
	}

	token, err := ghTokenFn(ctx)
	if err != nil {
		switch {
		case errors.Is(err, githubapi.ErrGhNotInstalled):
			status.Installed = false
			status.Message = "The gh CLI is not installed."
		case errors.Is(err, githubapi.ErrGhNotAuthenticated):
			status.Message = "Run `gh auth login` to connect to github.com."
		default:
			status.Message = "Unable to read gh token: " + err.Error()
		}
		return status, nil
	}

	client := newGhClient(token)
	user, err := client.User(ctx)
	if err != nil {
		status.Message = "GitHub API error: " + err.Error()
		return status, nil
	}
	status.Authenticated = true
	status.User = &user

	if orgs, orgErr := client.Orgs(ctx); orgErr == nil {
		status.Orgs = orgs
	}
	return status, nil
}

// ListGitHubRepos returns repositories visible to the authenticated user,
// annotated with whether they're already in the local registry.
func (m *Manager) ListGitHubRepos(ctx context.Context, input ListGitHubReposInput) ([]GitHubRepoView, error) {
	token, err := ghTokenFn(ctx)
	if err != nil {
		return nil, err
	}
	client := newGhClient(token)

	var opts githubapi.RepoListOptions
	switch strings.ToLower(strings.TrimSpace(input.Scope)) {
	case "", "all":
		opts.Scope = githubapi.ScopeAll
	case "mine":
		opts.Scope = githubapi.ScopeMine
	case "org":
		opts.Scope = githubapi.ScopeOrg
		opts.Org = strings.TrimSpace(input.Org)
		if opts.Org == "" {
			return nil, errors.New("org scope requires an org name")
		}
	default:
		return nil, fmt.Errorf("unsupported scope %q", input.Scope)
	}
	opts.Limit = input.Limit

	repos, err := client.ListRepos(ctx, opts)
	if err != nil {
		return nil, err
	}

	reg, err := m.store.Load()
	if err != nil {
		return nil, fmt.Errorf("load registry: %w", err)
	}
	byOwnerName := make(map[string]model.RepoRecord, len(reg.Repos))
	byPath := make(map[string]model.RepoRecord, len(reg.Repos))
	for _, r := range reg.Repos {
		if r.GithubOwner != "" && r.GithubName != "" {
			byOwnerName[strings.ToLower(r.GithubOwner+"/"+r.GithubName)] = r
		}
		byPath[filepath.Clean(r.Path)] = r
	}

	out := make([]GitHubRepoView, 0, len(repos))
	for _, repo := range repos {
		view := GitHubRepoView{Repo: repo}
		lowerKey := strings.ToLower(repo.Owner + "/" + repo.Name)
		if existing, ok := byOwnerName[lowerKey]; ok {
			view.AlreadyImported = true
			view.RegistryKey = existing.Key
			view.LocalPath = existing.Path
		}
		out = append(out, view)
	}
	sort.SliceStable(out, func(i, j int) bool {
		return out[i].PushedAt.After(out[j].PushedAt)
	})
	return out, nil
}

// ImportGitHubRepo clones the specified GitHub repository (if needed) into
// the configured clone root and registers it as a local repo. Re-importing
// an existing local clone is a no-op clone followed by registration.
func (m *Manager) ImportGitHubRepo(ctx context.Context, input ImportGitHubRepoInput) (RepoConfig, error) {
	owner := strings.TrimSpace(input.Owner)
	name := strings.TrimSpace(input.Name)
	if owner == "" || name == "" {
		return RepoConfig{}, errors.New("owner and name are required")
	}
	nameWithOwner := owner + "/" + name

	key := strings.TrimSpace(input.Key)
	if key == "" {
		key = githubapi.SanitizeRepoName(name)
	}
	if !repoKeyPattern.MatchString(key) {
		return RepoConfig{}, errors.New("repo key can only contain letters, numbers, dot, underscore, and hyphen")
	}

	reg, err := m.store.Load()
	if err != nil {
		return RepoConfig{}, fmt.Errorf("load registry: %w", err)
	}
	if findRepoIndex(reg, key) >= 0 {
		return RepoConfig{}, fmt.Errorf("repo key %q already exists", key)
	}
	for _, existing := range reg.Repos {
		if strings.EqualFold(existing.GithubOwner, owner) && strings.EqualFold(existing.GithubName, name) {
			return RepoConfig{}, fmt.Errorf("%s/%s is already imported as %q", owner, name, existing.Key)
		}
	}

	root := m.CloneRoot(input.CloneRoot)
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return RepoConfig{}, fmt.Errorf("resolve clone root %q: %w", root, err)
	}
	dest := filepath.Join(absRoot, owner, name)
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return RepoConfig{}, fmt.Errorf("create clone parent dir %q: %w", filepath.Dir(dest), err)
	}

	needClone := true
	if info, statErr := os.Stat(dest); statErr == nil {
		if !info.IsDir() {
			return RepoConfig{}, fmt.Errorf("clone destination %q exists and is not a directory", dest)
		}
		if err := gitops.EnsureGitRepo(dest); err != nil {
			return RepoConfig{}, fmt.Errorf("destination %q exists but is not a git repo; move it aside or choose a different clone root", dest)
		}
		needClone = false
	} else if !errors.Is(statErr, os.ErrNotExist) {
		return RepoConfig{}, fmt.Errorf("inspect clone destination %q: %w", dest, statErr)
	}

	cleanup := func() {}
	if needClone {
		if err := ghCloneFn(ctx, nameWithOwner, dest); err != nil {
			_ = os.RemoveAll(dest)
			return RepoConfig{}, fmt.Errorf("clone %s: %w", nameWithOwner, err)
		}
		if err := gitops.EnsureGitRepo(dest); err != nil {
			_ = os.RemoveAll(dest)
			return RepoConfig{}, fmt.Errorf("cloned repo is not a valid git repo: %w", err)
		}
		cleanup = func() { _ = os.RemoveAll(dest) }
	}

	record := model.RepoRecord{
		Key:            key,
		Path:           dest,
		PreStartScript: strings.TrimSpace(input.PreStartScript),
		RunScript:      strings.TrimSpace(input.RunScript),
		ReadinessCheck: strings.TrimSpace(input.ReadinessCheck),
		GithubOwner:    owner,
		GithubName:     name,
		GithubURL:      "https://github.com/" + nameWithOwner,
	}
	reg.Repos = append(reg.Repos, record)
	sort.Slice(reg.Repos, func(i, j int) bool {
		return reg.Repos[i].Key < reg.Repos[j].Key
	})
	if err := m.store.Save(reg); err != nil {
		cleanup()
		return RepoConfig{}, fmt.Errorf("save registry: %w", err)
	}

	return RepoConfig{
		Key:            record.Key,
		Path:           record.Path,
		PreStartScript: record.PreStartScript,
		RunScript:      record.RunScript,
		ReadinessCheck: record.ReadinessCheck,
		GithubOwner:    record.GithubOwner,
		GithubName:     record.GithubName,
		GithubURL:      record.GithubURL,
	}, nil
}

func defaultGhClone(ctx context.Context, nameWithOwner, dest string) error {
	if !githubapi.GhInstalled() {
		return githubapi.ErrGhNotInstalled
	}
	cmd := exec.CommandContext(ctx, "gh", "repo", "clone", nameWithOwner, dest)
	out, err := cmd.CombinedOutput()
	if err != nil {
		trimmed := strings.TrimSpace(string(out))
		if trimmed == "" {
			return err
		}
		return fmt.Errorf("%s: %w", trimmed, err)
	}
	return nil
}
