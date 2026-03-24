# Worktree Platform

`worktreectl` is now a shared platform with:
- Go CLI
- Go API server
- Next.js frontend

It helps you:
- Select one or more repos for a feature.
- Create the same feature branch across selected repos.
- Create worktrees under `/tmp`.
- Create a tmux session per feature and launch Claude in that workspace.
- Track feature-to-worktree mappings in a JSON registry.
- List, inspect, resolve paths, and delete feature workspaces.

Business logic is centralized in one shared service package:
- `internal/service/service.go`

Both CLI and API call this same layer (no duplicated feature lifecycle logic).

## Overall Flow

1. Create a YAML config file with your local repo paths.
2. Run either:
   - `worktreectl feature create` (CLI)
   - `worktreectl server --addr :52291` and use frontend/API
3. Select repos and enter a feature name.
4. Tool creates:
   - Branch:
     - If feature name has `/` (example `feat/save-report`), it is used directly.
     - Otherwise it uses `feature/<feature-name>`.
   - Worktree: `/tmp/dev-workspaces/<workspace-key>/<repo-key>` where `<workspace-key>` is URL-safe.
   - Tmux session:
     - Session name is generated from feature name.
     - Claude is launched in the root workspace path.
5. Tool saves metadata in registry:
   - Default: `~/.config/worktree-cli/features.json`
6. Use `feature inspect <feature-name>` to enter the running tmux session.
7. Use list/path commands to retrieve worktree/session locations.
8. Run delete when the feature workspace is no longer needed.

## Prerequisites

- Go installed (`go1.25+` recommended).
- Git installed and accessible in shell.
- tmux installed and accessible in shell.
- Claude CLI installed (`claude` command by default).
- Config YAML must contain valid local git repo paths.

## Config File

Default path:

- `~/.config/worktree-cli/config.yaml`

Example:

```yaml
repos:
  api: /home/ayush/code/api
  web: /home/ayush/code/web
  worker: /home/ayush/code/worker
```

You can also provide a custom config path:

```bash
worktreectl --config /path/to/config.yaml feature create
```

Or via env var:

```bash
export WORKTREE_CLI_CONFIG=/path/to/config.yaml
```

## Commands

Global flags:
- `--config /path/to/config.yaml`
- `--registry /path/to/features.json`

### `feature create`

Interactive command to create feature branch + worktrees and save registry record.

```bash
worktreectl feature create
worktreectl --config ~/.config/worktree-cli/config.yaml feature create
worktreectl --config ~/.config/worktree-cli/config.yaml --registry ~/.config/worktree-cli/features.json feature create
```

Example interaction:

```text
Available repositories:
  1) repo-a -> /home/ayush/code/repo-a
  2) repo-b -> /home/ayush/code/repo-b
  3) repo-c -> /home/ayush/code/repo-c
Select repos by number (comma-separated) or 'all': 1,2,3
Feature name (e.g. checkout-retry or feat/checkout-retry): feat/checkout-retry
```

Feature name rules:
- Slash-separated names are supported (example: `feat/save-report-with-pr`).
- Allowed characters per segment: letters, numbers, `.`, `_`, `-`.
- Disallowed: empty segments (`//`), leading/trailing `/`, `.` and `..` segments.

### `feature list`

Lists tracked features and workspace roots.

```bash
worktreectl feature list
```

### `feature path <feature-name>`

Shows root tmp path and per-repo worktree paths for one feature.

```bash
worktreectl feature path checkout-retry
```

### `feature inspect <feature-name>`

Attach/switch to the tmux session associated with a feature.

```bash
worktreectl feature inspect feat/save-report-with-pr
```

### `feature delete <feature-name> [--force]`

Kills tracked tmux session, removes tracked worktrees, and deletes feature entry from registry.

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
- `GET /api/features`
- `POST /api/features`
- `GET /api/feature?name=<feature-name>`
- `POST /api/feature/repo`
- `DELETE /api/feature?name=<feature-name>&force=true`
- `GET /api/feature/inspect?name=<feature-name>`
- `GET /api/ws/feature?name=<feature-name>` (websocket stream for terminal + command input)

Create payload:

```json
{
  "feature_name": "feat/save-report-with-pr",
  "repo_keys": ["api", "web"]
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
4. Use the terminal page input box to send commands to that tmux Claude session.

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

## Registry

- Default registry file:
  - `~/.config/worktree-cli/features.json`
- Override via environment variable:

```bash
export WORKTREE_CLI_REGISTRY=/custom/path/features.json
```

Override Claude launch command (optional):

```bash
export WORKTREE_CLI_CLAUDE_CMD="claude"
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

- Repo paths are now loaded from YAML config.
- `feature create` includes rollback logic for partial failures.
- Branch cleanup on delete is not done in V1 (tmux + worktree cleanup + registry removal only).
- API and CLI share the same service layer in `internal/service`.
