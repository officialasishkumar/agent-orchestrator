# Worktree Platform

`worktreectl` is now a shared platform with:
- Go CLI
- Go API server
- Next.js frontend

It helps you:
- Register repos once, then select one or more for a branch workspace.
- Create the same feature branch across selected repos.
- Create worktrees under `~/parallel-workspace` by default.
- Create a tmux session per branch workspace and launch Claude or Codex there.
- Track branch-workspace-to-worktree mappings in a JSON registry.
- List, inspect, resolve paths, and delete branch workspaces.

Business logic is centralized in one shared service package:
- `internal/service/service.go`

Both CLI and API call this same layer (no duplicated feature lifecycle logic).

## Overall Flow

1. Add repositories to the registry via UI/API (`POST /api/repos`).
2. Run either:
   - `worktreectl feature create` (CLI)
   - `worktreectl server --addr :52291` and use frontend/API
3. Select repos and enter a branch / workspace name.
4. Tool creates:
   - Branch:
     - If the branch / workspace name has `/` (example `feat/save-report`), it is used directly.
     - Otherwise it uses `feature/<name>`.
   - Worktree: `~/parallel-workspace/<workspace-key>/<repo-key>` where `<workspace-key>` is URL-safe.
   - Tmux session:
     - Session name is generated from the branch / workspace name.
     - Selected provider (`claude` or `codex`) is launched in the root workspace path.
5. Tool saves metadata in registry:
   - Default: `~/.config/worktree-cli/features.json`
6. Use `feature inspect <feature-name>` to enter the running tmux session.
7. Use list/path commands to retrieve worktree/session locations.
8. Run delete when the branch workspace is no longer needed.

## Prerequisites

- Go installed (`go1.25+` recommended).
- Git installed and accessible in shell.
- tmux installed and accessible in shell.
- Claude CLI installed (`claude` command by default), or Codex CLI installed (`codex --dangerously-bypass-approvals-and-sandbox` command by default).

## Commands

Global flags:
- `--registry /path/to/registry.json`

### `feature create`

Interactive command to create branch workspaces and save registry records.

```bash
worktreectl feature create
worktreectl --registry ~/.config/worktree-cli/features.json feature create
```

Example interaction:

```text
Available repositories:
  1) repo-a -> /home/ashish/code/repo-a
  2) repo-b -> /home/ashish/code/repo-b
  3) repo-c -> /home/ashish/code/repo-c
Select repos by number (comma-separated) or 'all': 1,2,3
Branch / workspace name (e.g. checkout-retry or feat/checkout-retry): feat/checkout-retry
Session provider options:
  1) claude
  2) codex
Select provider [claude]: 2
```

Branch / workspace name rules:
- Slash-separated names are supported (example: `feat/save-report-with-pr`).
- Allowed characters per segment: letters, numbers, `.`, `_`, `-`.
- Disallowed: empty segments (`//`), leading/trailing `/`, `.` and `..` segments.

### `feature list`

Lists tracked branch workspaces and workspace roots.

```bash
worktreectl feature list
```

### `feature path <feature-name>`

Shows root path and per-repo worktree paths for one workspace.

```bash
worktreectl feature path checkout-retry
```

### `feature inspect <feature-name>`

Attach/switch to the tmux session associated with a workspace.

```bash
worktreectl feature inspect feat/save-report-with-pr
```

### `feature delete <feature-name> [--force]`

Kills the tracked tmux session, removes tracked worktrees, and deletes the workspace entry from the registry.

```bash
worktreectl feature delete checkout-retry
worktreectl feature delete checkout-retry --force
worktreectl feature delete --force checkout-retry
```

### `server [--addr :52291]`

Runs the HTTP API server used by the frontend.

```bash
worktreectl server --addr :52291
```

## API Endpoints

- `GET /api/health`
- `GET /api/repos`
- `POST /api/repos`
- `DELETE /api/repos?key=<repo-key>`
- `GET /api/features`
- `POST /api/features`
- `GET /api/feature?name=<feature-name>`
- `POST /api/feature/repo`
- `POST /api/feature/repo/start`
- `POST /api/feature/repo/stop`
- `GET /api/feature/repo/logs?name=<feature-name>&key=<repo-key>&lines=<tail-lines>`
- `POST /api/feature/paste-image`
- `DELETE /api/feature?name=<feature-name>&force=true`
- `GET /api/feature/inspect?name=<feature-name>`
- `GET /api/ws/feature?name=<feature-name>` (websocket stream for terminal + command input)
- `GET /api/ws/feature/repo/logs?name=<feature-name>&key=<repo-key>&lines=<tail-lines>` (websocket stream for repo runtime logs)

Create payload:

```json
{
  "feature_name": "feat/save-report-with-pr",
  "repo_keys": ["api", "web"],
  "session_provider": "codex"
}
```

Create repo payload (all scripts optional):

```json
{
  "key": "api",
  "path": "/home/ashish/code/api",
  "pre_start_script": "scripts/pre-start.sh",
  "run_script": "scripts/run.sh",
  "readiness_check": "scripts/readiness.sh"
}
```

## Next.js Frontend

Frontend code lives in `web/`.

Run frontend:

```bash
cd web
npm install
WORKTREE_BACKEND_BASE=http://127.0.0.1:52291 npm run dev
```

Optional websocket override for browser terminal:

```bash
NEXT_PUBLIC_WS_BASE=ws://127.0.0.1:52291 npm run dev
```

Then open:
- `http://localhost:52269`

Recommended dev flow:
1. Start API server: `worktreectl server --addr :52291`
2. Start frontend: `cd web && WORKTREE_BACKEND_BASE=http://127.0.0.1:52291 npm run dev`
3. Click `Open` on a feature row to navigate to `/terminal/<feature>` and start websocket terminal streaming.
4. Use the terminal page input box to send commands to that tmux session.

### Run Both Together

Use the helper script from repo root:

```bash
./scripts/dev-up.sh
```

Default ports used by the script:
- Backend: `:52291`
- Frontend: `52269`

Optional overrides:

```bash
WORKTREE_BACKEND_ADDR=:52301 WORKTREE_FRONTEND_PORT=52369 ./scripts/dev-up.sh
```

To install the dev stack as a user service that runs in the background and restarts after login or reboot:

```bash
./scripts/install-dev-service.sh
```

The installer writes `~/.config/systemd/user/agent-orchestrator.service`, enables it, restarts it, and enables user lingering when the host allows it. Check logs with:

```bash
journalctl --user -u agent-orchestrator.service -f
```

The frontend repository path picker lists directories under `$HOME` by default. Dot folders are hidden unless the picker toggle is enabled, and the search box filters the current directory list. To allow additional roots, set `WORKTREE_PATH_BROWSER_ROOTS` before starting the service:

```bash
WORKTREE_PATH_BROWSER_ROOTS="/home/ashish:/mnt" ./scripts/dev-up.sh
```

## Registry

- Default registry file:
  - `~/.config/worktree-cli/features.json`
- Override via environment variable:

```bash
export WORKTREE_CLI_REGISTRY=/custom/path/features.json
```

Override launch commands (optional):

```bash
export WORKTREE_CLI_CLAUDE_CMD="claude"
export WORKTREE_CLI_CODEX_CMD="codex --dangerously-bypass-approvals-and-sandbox"
```

## Build and Install Binary

Build and install to `~/.keploy/bin`:

```bash
mkdir -p ~/.keploy/bin
go build -o ~/.keploy/bin/worktreectl ./cmd/worktreectl
```

Ensure `~/.keploy/bin` is on your `PATH`:

```bash
export PATH="$HOME/.keploy/bin:$PATH"
```

Then run from anywhere:

```bash
worktreectl feature list
```

## Notes

- Repo definitions are persisted in registry JSON under `repos`.
- `feature create` includes rollback logic for partial failures.
- Branch cleanup on delete is not done in V1 (tmux + worktree cleanup + registry removal only).
- API and CLI share the same service layer in `internal/service`.
