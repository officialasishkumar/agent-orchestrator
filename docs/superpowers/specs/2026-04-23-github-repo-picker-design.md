# GitHub Repo Picker + Polished UI — Design

Date: 2026-04-23
Branch: codex/dev-service-path-picker-codex

## Goal

Replace the current "type a local path" repository onboarding with a first-class picker that reads repos from the user's GitHub account (personal + every org they belong to), clones the chosen repo locally, and auto-registers it. Keep the existing local-path flow as a secondary "Advanced" option. Polish the overall UI so the main screen feels built, not prototyped.

## Resolved decisions

- **Auth**: reuse the user's existing `gh` CLI authentication. The backend shells out to `gh auth token -h github.com` to obtain a token, and makes direct HTTPS calls to `api.github.com`. No SDK dependency, no OAuth app to register, no PAT form.
  - If `gh` is absent or unauthenticated, the UI shows a clear "Install gh and run `gh auth login`" empty state.
- **Clone command**: `gh repo clone <owner>/<name> <dest>`. `gh` handles credential plumbing; this is what the user already uses implicitly.
- **Clone destination**: `$WORKTREE_GH_CLONE_ROOT/<owner>/<name>`. Default root is `~/repos`. If the destination already is a git repo, skip the clone (idempotent) and proceed to registry entry.
- **Registry compatibility**: `RepoRecord` gains three optional fields (`github_owner`, `github_name`, `github_url`). Old entries without these fields continue to work — the UI simply omits GitHub-specific badges for them.
- **No breaking changes** to existing endpoints. GitHub features are additive.

## Architecture

```
web/ (Next.js)
    └─ page.tsx           UI: GitHub picker card + Local path (collapsible)
         │
         ▼ fetch
internal/apiserver  (Go)
    └─ /api/github/*      Status, list, import handlers
         │
         ▼
internal/service
    └─ Manager            GitHubStatus / ListGitHubRepos / ImportGitHubRepo
         │                │
         │                ├─ gh auth token
         ▼                ▼
internal/githubapi        exec.Command("gh", "repo", "clone", ...)
    └─ HTTPS to api.github.com
```

## Backend

### New package: `internal/githubapi`

Small client using `net/http`. Responsibilities:

- `TokenFromGh(ctx) (string, error)`: `exec.CommandContext(ctx, "gh", "auth", "token", "-h", "github.com")`. Returns trimmed stdout. Errors cleanly distinguished: `ErrGhNotInstalled`, `ErrGhNotAuthenticated`.
- `GhInstalled() bool`: `exec.LookPath("gh")`.
- `Client` struct with token + httpClient + baseURL (override for tests).
- `(c *Client) User(ctx) (User, error)`: `GET /user`.
- `(c *Client) Orgs(ctx) ([]Org, error)`: `GET /user/orgs?per_page=100` (auto-paginates).
- `(c *Client) Repos(ctx, opts RepoListOptions) ([]Repo, error)`: returns the full personal + org-affiliated set.
  - When `opts.Search` is non-empty: `GET /search/repositories?q=<search> user:<me> user:<org1> ...` OR `GET /search/repositories?q=<search>+user:<me>+org:<org>` iterated per scope and merged (search API doesn't support multi-user in one query reliably, so we iterate).
  - When `opts.Search` is empty and `opts.Owner` is empty: `GET /user/repos?affiliation=owner,collaborator,organization_member&sort=updated&per_page=100` (pagination up to 3 pages for MVP).
  - When `opts.Owner` is set: `GET /users/<owner>/repos` or `GET /orgs/<owner>/repos` based on whether owner equals the user.

Types exposed (field subsets):

```go
type User struct { Login string; Name string; AvatarURL string }
type Org  struct { Login string; AvatarURL string }
type Repo struct {
    NameWithOwner string
    Owner         string
    Name          string
    Description   string
    Private       bool
    Fork          bool
    Archived      bool
    Language      string
    Stars         int
    UpdatedAt     time.Time
    PushedAt      time.Time
    DefaultBranch string
    HTMLURL       string
    SSHURL        string
    CloneURL      string
}
```

Pagination: parse `Link` header for `rel="next"` until absent or `maxPages` reached (3).

Errors: typed, including `APIError { Status int; Message string }` so the service layer can distinguish 401/403/404 and translate to user-facing messages.

Tests use `httptest.NewServer` to stub the API; token fetch is stubbed with an `os.Setenv` override hook or a function variable `tokenFromGhFn` that tests can replace. `gh repo clone` is also behind a function variable so unit tests can substitute a stub.

### Changes to `internal/service`

Add a small companion file `internal/service/github.go`:

- `GitHubStatus() (GitHubStatus, error)`:
  - `{ installed bool, authenticated bool, user *User, orgs []Org, message string }`
  - `installed=false` → message "gh CLI is not installed."
  - `authenticated=false` → "gh is installed but not authenticated. Run `gh auth login`."
- `ListGitHubRepos(ListGitHubReposInput) ([]GitHubRepoView, error)`:
  - Input: `{ Search string, Owner string, Limit int }`
  - Output: each entry augmented with `AlreadyImported bool` and (if imported) the existing `RepoKey`. Cross-referenced against registry using `github_owner`/`github_name`, with fallback to `path` match when those fields are absent.
- `ImportGitHubRepo(ImportGitHubRepoInput) (RepoConfig, error)`:
  - Input: `{ Owner, Name, Key, CloneRoot, PreStartScript, RunScript, ReadinessCheck string }`
  - Steps:
    1. Validate key (existing `repoKeyPattern`); default key to `<name>` (sanitized).
    2. Resolve clone root: input > `WORKTREE_GH_CLONE_ROOT` env > `~/repos`.
    3. Destination = `<root>/<owner>/<name>`.
    4. If destination exists and is a git repo: skip clone, log "existing clone reused".
    5. Else: `gh repo clone <owner>/<name> <dest>`.
    6. `gitops.EnsureGitRepo(dest)` then create `RepoRecord` with the three GitHub fields populated, persist via existing `m.store.Save`.
    7. Return `RepoConfig` (reusing existing response struct, extended with the three new fields).
  - Failure cleanup: if we cloned this run (i.e. the dir did not pre-exist) and registration fails, remove the clone directory.

Constants:

```go
const (
    GhCloneRootEnvVar  = "WORKTREE_GH_CLONE_ROOT"
    DefaultGhCloneRoot = "repos" // joined under home dir
)
```

`RepoConfig` gains optional `GithubOwner`, `GithubName`, `GithubURL`; JSON tags `github_owner,omitempty` etc.

### New API routes in `internal/apiserver/apiserver.go`

| Route | Method | Input | Output |
|---|---|---|---|
| `/api/github/status` | GET | — | `{ installed, authenticated, user, orgs, message }` |
| `/api/github/repos`  | GET | query `search`, `owner`, `limit` | `{ repos: [...] }` |
| `/api/github/import` | POST | JSON body matching `ImportGitHubRepoInput` | `{ repo, registry_path }` |

All follow existing patterns (withCORS, withRequestLogging, writeJSON).

## Frontend

### Layout (page.tsx)

Top → bottom:

1. **Hero** — unchanged copy, but the right-side pill becomes a compound "Ready / Connected" state showing both busy indicator and GitHub auth status.

2. **GitHub panel** (new, primary) — replaces the previous Repository Registry card as the first thing users see.
   - Header row: "Import Repositories" title, connection badge ("@officialasishkumar · 2 orgs" or "gh not connected"), small "Refresh" button.
   - Sticky toolbar:
     - Search input (debounced, 250 ms).
     - Owner chips: `Me`, `@org1`, `@org2`, `All`. Active chip styled.
     - Right-aligned sort dropdown (`Recently updated`, `Name`, `Stars`). MVP: just updated + name.
   - List: virtualized-ish grid (actually plain flex column; real virtualization is overkill). Each item:
     - Avatar placeholder (owner initial), repo name in bold, owner in muted.
     - Description (truncated).
     - Meta row: private/public pill, language chip (colored dot), star count, updated timestamp.
     - Right side: either "Already added" pill (linking the local key) OR an "Import →" button that opens the small import modal.
   - Empty / loading / error states, each short.

3. **Local path** (collapsible "Advanced") — the existing "Repository Registry" form, hidden by default under a `<details>` (or custom toggle). Preserves current functionality exactly.

4. **Create workspace** — unchanged logic, but restyled to match new density.

5. **Workspaces table** — unchanged logic, minor restyling.

6. **Workspace details** and **Inspect** — unchanged.

### Import modal

Minimal form:
- Prefilled local key (sanitized repo name), editable.
- Optional pre-start / run / readiness script paths.
- Shows the destination path (`~/repos/owner/name`) as a hint.
- Submit disabled while a clone is in flight.
- On success, closes and shows a toast-style status ("Imported owner/name as key").

### Styles

Additions to `globals.css`:

- `.panel` — new header with sticky toolbar pattern.
- `.chip` / `.chip.active` — filter chips.
- `.repoCard` and `.repoCard__meta` — repo list row.
- `.badge.private`, `.badge.public`, `.badge.imported`.
- `.langDot` colored by language (hash → hue fallback; a small built-in map for common ones).
- `.modal`, `.modal__dialog` — reuses existing dialog tokens, slightly tightened.
- `.connBadge` — connection state.

No new npm dependencies.

### Data flow

- On mount: `GET /api/github/status` and `GET /api/github/repos` in parallel alongside the existing repos+features fetches.
- Debounced search refetches `/api/github/repos?search=...&owner=...`.
- Owner chip change refetches (or reuses client-side filter when the list is small — MVP: refetch, keeps code simple).
- `Import` → POST `/api/github/import` with form body. On 200, refresh both local repo list and GitHub list so the "Already added" state updates.

### Error handling

- Status endpoint returning `installed=false` short-circuits the panel to a "Get connected" empty state with an inline code snippet (`gh auth login`).
- Any 401 from GitHub → "Your gh token looks invalid — run `gh auth refresh` or `gh auth login`". Retry button.
- Clone failure → the modal stays open with a terse error beneath the submit button and the clone dir is cleaned up server-side.

## Error handling in depth

| Scenario | Backend response | UI surface |
|---|---|---|
| `gh` not on PATH | 200 with `{installed:false}` | Empty state with install hint |
| `gh auth token` prints empty | 200 with `{authenticated:false}` | Empty state with `gh auth login` hint |
| GitHub 401 | 502 body `{"error":"github token invalid"}` | Toast + "Reauthenticate" hint |
| GitHub 403 (rate limit) | 502 with GitHub message | Toast |
| Clone fails | 500 with trimmed error | Inline error in modal |
| Dest exists but not a git repo | 409 "destination exists and is not a git repo" | Inline error in modal |
| Key collision | 409 "repo key already exists" | Inline error in modal |

## Testing

- `internal/githubapi` unit tests cover pagination, error mapping, and owner vs search queries using `httptest`.
- `internal/service` gets `github_test.go` covering:
  - `ImportGitHubRepo` with a stubbed clone function into a `t.TempDir()`.
  - Idempotent re-import (dest exists, skip clone, still registers).
  - Failure cleanup when registration collides.
- Manual: start API server + Next dev, import a small public repo (`officialasishkumar/RediGo`), verify a workspace can then be created against it and runs through to tmux.

## Out of scope (explicit)

- OAuth device flow (gh already handles this).
- PAT entry UI.
- Fine-grained per-repo updates after initial import (users can re-run `git fetch` themselves, or delete + re-import).
- Cross-host GitHub Enterprise support. Only `github.com`.
- Batch multi-select import — individual imports are fast enough; a user can click several in sequence.
- Token storage, refresh, or revocation in-app.

## Rollout

Single branch, single PR. No migration: new fields are omitempty and old registries load fine. Users on systems without `gh` fall back to the existing local path flow, which remains fully functional.
