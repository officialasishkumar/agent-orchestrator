package service

import (
	"agent-orchestrator/internal/githubapi"
	"agent-orchestrator/internal/model"
	"agent-orchestrator/internal/registry"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// fakeGHClient implements the githubClient interface for tests.
type fakeGHClient struct {
	user      githubapi.User
	orgs      []githubapi.Org
	listRepos func(opts githubapi.RepoListOptions) ([]githubapi.Repo, error)
	userErr   error
	orgsErr   error
}

func (f *fakeGHClient) User(ctx context.Context) (githubapi.User, error) {
	return f.user, f.userErr
}

func (f *fakeGHClient) Orgs(ctx context.Context) ([]githubapi.Org, error) {
	return f.orgs, f.orgsErr
}

func (f *fakeGHClient) ListRepos(ctx context.Context, opts githubapi.RepoListOptions) ([]githubapi.Repo, error) {
	if f.listRepos != nil {
		return f.listRepos(opts)
	}
	return nil, errors.New("listRepos not set")
}

// withFakeHooks replaces the package-level service hooks for the duration of
// the test, returning a cleanup function.
func withFakeHooks(t *testing.T, token string, client githubClient, clone func(ctx context.Context, nameWithOwner, dest string) error) {
	t.Helper()
	origToken := ghTokenFn
	origNew := newGhClient
	origClone := ghCloneFn

	ghTokenFn = func(ctx context.Context) (string, error) { return token, nil }
	newGhClient = func(t string) githubClient { return client }
	if clone != nil {
		ghCloneFn = clone
	}
	t.Cleanup(func() {
		ghTokenFn = origToken
		newGhClient = origNew
		ghCloneFn = origClone
	})
}

func newTestManager(t *testing.T) (*Manager, string) {
	t.Helper()
	tmp := t.TempDir()
	regPath := filepath.Join(tmp, "registry.json")
	mgr, err := NewManager(ManagerOptions{
		RegistryPath:     regPath,
		WorkspaceRootDir: filepath.Join(tmp, "workspaces"),
	})
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	return mgr, tmp
}

func initRealGitRepo(t *testing.T, dir string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", dir, err)
	}
	cmd := exec.Command("git", "init", "--quiet", dir)
	if err := cmd.Run(); err != nil {
		t.Fatalf("git init %s: %v", dir, err)
	}
}

func TestGitHubStatusReportsNotAuthenticated(t *testing.T) {
	mgr, _ := newTestManager(t)

	origToken := ghTokenFn
	ghTokenFn = func(ctx context.Context) (string, error) {
		return "", githubapi.ErrGhNotAuthenticated
	}
	t.Cleanup(func() { ghTokenFn = origToken })

	status, err := mgr.GitHubStatus(context.Background())
	if err != nil {
		t.Fatalf("GitHubStatus: %v", err)
	}
	if status.Authenticated {
		t.Fatal("expected Authenticated=false")
	}
	if status.Message == "" {
		t.Fatal("expected guidance message")
	}
}

func TestGitHubStatusReportsConnected(t *testing.T) {
	mgr, _ := newTestManager(t)
	fake := &fakeGHClient{
		user: githubapi.User{Login: "octocat"},
		orgs: []githubapi.Org{{Login: "acme"}},
	}
	withFakeHooks(t, "tok", fake, nil)

	status, err := mgr.GitHubStatus(context.Background())
	if err != nil {
		t.Fatalf("GitHubStatus: %v", err)
	}
	if !status.Authenticated || status.User == nil || status.User.Login != "octocat" {
		t.Fatalf("unexpected status: %+v", status)
	}
	if len(status.Orgs) != 1 || status.Orgs[0].Login != "acme" {
		t.Fatalf("orgs: %+v", status.Orgs)
	}
	if status.CloneRoot == "" {
		t.Fatal("expected clone root to be populated")
	}
}

func TestListGitHubReposMarksImported(t *testing.T) {
	mgr, tmp := newTestManager(t)

	// Seed registry with one pre-imported entry.
	store := registry.NewStore(mgr.RegistryPath())
	reg := &model.Registry{Repos: []model.RepoRecord{
		{Key: "existing", Path: filepath.Join(tmp, "existing"), GithubOwner: "octocat", GithubName: "hello"},
	}}
	if err := store.Save(reg); err != nil {
		t.Fatalf("seed: %v", err)
	}

	fake := &fakeGHClient{
		user: githubapi.User{Login: "octocat"},
		listRepos: func(opts githubapi.RepoListOptions) ([]githubapi.Repo, error) {
			return []githubapi.Repo{
				{NameWithOwner: "octocat/hello", Owner: "octocat", Name: "hello"},
				{NameWithOwner: "octocat/world", Owner: "octocat", Name: "world"},
			}, nil
		},
	}
	withFakeHooks(t, "tok", fake, nil)

	views, err := mgr.ListGitHubRepos(context.Background(), ListGitHubReposInput{Scope: "mine"})
	if err != nil {
		t.Fatalf("ListGitHubRepos: %v", err)
	}
	if len(views) != 2 {
		t.Fatalf("expected 2 views, got %d", len(views))
	}

	imported := map[string]GitHubRepoView{}
	for _, v := range views {
		imported[v.NameWithOwner] = v
	}
	if !imported["octocat/hello"].AlreadyImported {
		t.Fatal("hello should be marked already imported")
	}
	if imported["octocat/hello"].RegistryKey != "existing" {
		t.Fatalf("registry key = %q", imported["octocat/hello"].RegistryKey)
	}
	if imported["octocat/world"].AlreadyImported {
		t.Fatal("world should not be marked imported")
	}
}

func TestImportGitHubRepoClonesAndRegisters(t *testing.T) {
	mgr, tmp := newTestManager(t)
	cloneRoot := filepath.Join(tmp, "cloneroot")

	calls := 0
	clone := func(ctx context.Context, nameWithOwner, dest string) error {
		calls++
		if nameWithOwner != "octocat/hello" {
			t.Fatalf("unexpected nameWithOwner %q", nameWithOwner)
		}
		if dest != filepath.Join(cloneRoot, "octocat", "hello") {
			t.Fatalf("unexpected dest %q", dest)
		}
		initRealGitRepo(t, dest)
		return nil
	}
	withFakeHooks(t, "tok", &fakeGHClient{}, clone)

	cfg, err := mgr.ImportGitHubRepo(context.Background(), ImportGitHubRepoInput{
		Owner:     "octocat",
		Name:      "hello",
		CloneRoot: cloneRoot,
		RunScript: "scripts/run.sh",
	})
	if err != nil {
		t.Fatalf("ImportGitHubRepo: %v", err)
	}
	if calls != 1 {
		t.Fatalf("expected 1 clone call, got %d", calls)
	}
	if cfg.Key != "hello" {
		t.Fatalf("unexpected key %q", cfg.Key)
	}
	if cfg.GithubOwner != "octocat" || cfg.GithubName != "hello" {
		t.Fatalf("github fields missing: %+v", cfg)
	}
	if cfg.GithubURL != "https://github.com/octocat/hello" {
		t.Fatalf("github url = %q", cfg.GithubURL)
	}
	if cfg.RunScript != "scripts/run.sh" {
		t.Fatalf("run script lost: %q", cfg.RunScript)
	}

	// Registry should now contain the record.
	data, err := os.ReadFile(mgr.RegistryPath())
	if err != nil {
		t.Fatalf("read registry: %v", err)
	}
	var reg model.Registry
	if err := json.Unmarshal(data, &reg); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(reg.Repos) != 1 || reg.Repos[0].Key != "hello" {
		t.Fatalf("registry repos: %+v", reg.Repos)
	}
	if reg.Repos[0].GithubOwner != "octocat" {
		t.Fatalf("github_owner not persisted: %+v", reg.Repos[0])
	}
}

func TestImportGitHubRepoIsIdempotentWhenCloneExists(t *testing.T) {
	mgr, tmp := newTestManager(t)
	cloneRoot := filepath.Join(tmp, "cloneroot")
	preExisting := filepath.Join(cloneRoot, "octocat", "hello")
	initRealGitRepo(t, preExisting)

	clone := func(ctx context.Context, nameWithOwner, dest string) error {
		t.Fatalf("clone should not be called when dest is already a git repo")
		return nil
	}
	withFakeHooks(t, "tok", &fakeGHClient{}, clone)

	cfg, err := mgr.ImportGitHubRepo(context.Background(), ImportGitHubRepoInput{
		Owner: "octocat", Name: "hello", CloneRoot: cloneRoot,
	})
	if err != nil {
		t.Fatalf("ImportGitHubRepo: %v", err)
	}
	if cfg.Path != preExisting {
		t.Fatalf("path = %q, want %q", cfg.Path, preExisting)
	}
}

func TestImportGitHubRepoRejectsDuplicateKey(t *testing.T) {
	mgr, tmp := newTestManager(t)
	cloneRoot := filepath.Join(tmp, "cloneroot")
	preExisting := filepath.Join(cloneRoot, "octocat", "hello")
	initRealGitRepo(t, preExisting)

	store := registry.NewStore(mgr.RegistryPath())
	reg := &model.Registry{Repos: []model.RepoRecord{{Key: "hello", Path: preExisting}}}
	if err := store.Save(reg); err != nil {
		t.Fatalf("seed: %v", err)
	}

	withFakeHooks(t, "tok", &fakeGHClient{}, nil)
	_, err := mgr.ImportGitHubRepo(context.Background(), ImportGitHubRepoInput{
		Owner: "octocat", Name: "hello", CloneRoot: cloneRoot,
	})
	if err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Fatalf("expected duplicate-key error, got %v", err)
	}
}

func TestImportGitHubRepoCleansUpOnFailure(t *testing.T) {
	tmp := t.TempDir()
	cloneRoot := filepath.Join(tmp, "cloneroot")

	clone := func(ctx context.Context, nameWithOwner, dest string) error {
		initRealGitRepo(t, dest)
		return nil
	}
	withFakeHooks(t, "tok", &fakeGHClient{}, clone)

	// Registry path points at an existing directory so Save() fails when
	// it tries to rename the temp file into that path.
	mgr, err := NewManager(ManagerOptions{
		RegistryPath:     tmp,
		WorkspaceRootDir: filepath.Join(tmp, "workspaces"),
	})
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	_, err = mgr.ImportGitHubRepo(context.Background(), ImportGitHubRepoInput{
		Owner: "octocat", Name: "hello", CloneRoot: cloneRoot,
	})
	if err == nil {
		t.Fatal("expected error from registry save")
	}

	// Clone dir should have been cleaned up.
	if _, statErr := os.Stat(filepath.Join(cloneRoot, "octocat", "hello")); !os.IsNotExist(statErr) {
		t.Fatalf("clone dir should have been removed, stat err = %v", statErr)
	}
}

func TestCloneRootHonorsEnvVar(t *testing.T) {
	mgr, tmp := newTestManager(t)
	custom := filepath.Join(tmp, "custom-root")
	t.Setenv(GhCloneRootEnvVar, custom)

	got := mgr.CloneRoot("")
	if got != custom {
		t.Fatalf("CloneRoot = %q, want %q", got, custom)
	}

	got = mgr.CloneRoot("/override")
	if got != "/override" {
		t.Fatalf("explicit override ignored: %q", got)
	}
}
