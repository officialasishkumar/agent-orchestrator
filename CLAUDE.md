# CLAUDE.md

This file gives project context for contributors and coding agents.

## Project Summary

`worktreectl` now has three interfaces over one shared business layer:
- Go CLI
- Go API server
- Next.js frontend (`web/`)

Core capabilities:
- Create feature branches across selected repos.
- Create `git worktree` entries under `/tmp/dev-workspaces/<workspace-key>`.
- Create per-feature tmux session and launch Claude or Codex there.
- Persist feature metadata in JSON registry.
- Attach/switch to feature session via inspect command.
- List, lookup path, and delete feature workspaces.

## Current Command Surface

```bash
worktreectl feature create
worktreectl feature list
worktreectl feature path <feature-name>
worktreectl feature inspect <feature-name>
worktreectl feature delete <feature-name> [--force]
worktreectl server --addr :8080
```

## Important Files

- `cmd/worktreectl/main.go`: CLI command handling and orchestration.
- `internal/service/service.go`: shared business logic used by CLI and API.
- `internal/apiserver/apiserver.go`: HTTP API routes backed by service.
- `internal/apiserver/apiserver.go`: HTTP + websocket API routes backed by service.
- `internal/gitops/gitops.go`: git command wrappers (`branch`, `worktree`).
- `internal/tmuxops/tmuxops.go`: tmux session create/kill/attach helpers.
- `internal/registry/registry.go`: registry path resolution + JSON load/save.
- `internal/model/model.go`: registry and feature record structs.
- `web/`: Next.js frontend consuming API.

## Design Decisions

- V1 is dependency-light (stdlib only; no Cobra yet).
- Repo definitions are persisted in the registry JSON and managed via API/UI.
- Registry uses one local JSON file:
  - `~/.config/worktree-cli/features.json`
- `feature create` attempts rollback on partial failures.
- Feature names may be slash-separated (for example `feat/save-report`).
- Session and launch command are stored in registry for inspect/delete flows.
- Business logic is not duplicated across CLI/API (shared service package).

## Repo Registry

- Repos are stored under `repos` in `~/.config/worktree-cli/features.json`.
- Add/remove repos via API:
  - `POST /api/repos`
  - `DELETE /api/repos?key=<repo-key>`

## Development Commands

Build:

```bash
go build ./...
```

Run locally:

```bash
GOCACHE=/tmp/go-build-cache go run ./cmd/worktreectl feature list
```

Run API server:

```bash
GOCACHE=/tmp/go-build-cache go run ./cmd/worktreectl server --addr :8080
```

Run frontend:

```bash
cd web
npm install
WORKTREE_BACKEND_BASE=http://127.0.0.1:8080 npm run dev
```

Install binary to `~/.keploy/bin`:

```bash
mkdir -p ~/.keploy/bin
go build -o ~/.keploy/bin/worktreectl ./cmd/worktreectl
```

## Operational Notes

- On first setup, register repos via UI/API before running `feature create`.
- Ensure `tmux` and the selected provider CLI (`claude` or `codex`) are installed and available in PATH.
- API supports CORS for local frontend development.
- Websocket endpoint `/api/ws/feature?name=<feature>` streams tmux pane output and accepts command messages.
- If shell does not find binary, add this to your profile:

```bash
export PATH="$HOME/.keploy/bin:$PATH"
```

- Delete command kills tmux session, removes worktrees, and removes registry entry; it does not delete branches in source repos.
