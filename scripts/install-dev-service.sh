#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
SERVICE_NAME="${WORKTREE_DEV_SERVICE_NAME:-agent-orchestrator.service}"
SERVICE_DIR="${XDG_CONFIG_HOME:-$HOME/.config}/systemd/user"
SERVICE_PATH="${SERVICE_DIR}/${SERVICE_NAME}"
GOCACHE_DIR="${GOCACHE:-/tmp/go-build-cache}"

path_entries=()

append_path_entry() {
  local entry="$1"
  [[ -n "$entry" ]] || return 0
  [[ -d "$entry" ]] || return 0

  local existing
  for existing in "${path_entries[@]:-}"; do
    [[ "$existing" == "$entry" ]] && return 0
  done

  path_entries+=("$entry")
}

append_command_dir() {
  local command_name="$1"
  local command_path
  command_path="$(command -v "$command_name" 2>/dev/null || true)"
  [[ -n "$command_path" ]] || return 0
  append_path_entry "$(dirname "$command_path")"
}

append_command_dir go
append_command_dir node
append_command_dir npm
append_path_entry "$HOME/.keploy/bin"
append_path_entry "$HOME/.local/bin"
append_path_entry "/home/linuxbrew/.linuxbrew/bin"
append_path_entry "/usr/local/go/bin"
append_path_entry "/usr/local/bin"
append_path_entry "/usr/bin"
append_path_entry "/bin"

SERVICE_PATH_ENV="$(IFS=:; echo "${path_entries[*]}")"

mkdir -p "$SERVICE_DIR"

cat >"$SERVICE_PATH" <<UNIT
[Unit]
Description=Agent Orchestrator dev stack (scripts/dev-up.sh)
After=network-online.target
Wants=network-online.target

[Service]
Type=simple
WorkingDirectory=${ROOT_DIR}
ExecStart=/bin/bash -lc '${ROOT_DIR}/scripts/dev-up.sh'
Restart=always
RestartSec=5
TimeoutStopSec=30
KillMode=control-group
Environment=HOME=${HOME}
Environment=TMPDIR=/tmp
Environment=GOCACHE=${GOCACHE_DIR}
Environment=PATH=${SERVICE_PATH_ENV}

[Install]
WantedBy=default.target
UNIT

systemctl --user daemon-reload
systemctl --user enable "$SERVICE_NAME"
systemctl --user restart "$SERVICE_NAME"

if command -v loginctl >/dev/null 2>&1; then
  if ! loginctl show-user "$USER" -p Linger 2>/dev/null | grep -q '^Linger=yes$'; then
    loginctl enable-linger "$USER" || true
  fi
fi

systemctl --user --no-pager status "$SERVICE_NAME"
