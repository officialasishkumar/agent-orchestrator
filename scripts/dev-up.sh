#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"

BACKEND_ADDR="${WORKTREE_BACKEND_ADDR:-:52291}"
FRONTEND_PORT="${WORKTREE_FRONTEND_PORT:-52269}"
CONFIG_PATH="${WORKTREE_CONFIG:-$ROOT_DIR/config.example.yaml}"
REGISTRY_PATH="${WORKTREE_REGISTRY:-$HOME/.config/worktree-cli/features.json}"

if [[ ! -f "$CONFIG_PATH" ]]; then
  echo "Config file not found: $CONFIG_PATH"
  echo "Set WORKTREE_CONFIG or create the file first."
  exit 1
fi

BACKEND_PORT="${BACKEND_ADDR##*:}"
if [[ -z "$BACKEND_PORT" || "$BACKEND_PORT" == "$BACKEND_ADDR" ]]; then
  BACKEND_PORT="52291"
fi

BACKEND_BASE="${WORKTREE_BACKEND_BASE:-http://127.0.0.1:${BACKEND_PORT}}"
WS_BASE="${NEXT_PUBLIC_WS_BASE:-ws://127.0.0.1:${BACKEND_PORT}}"

echo "Starting backend on ${BACKEND_ADDR}"
echo "Starting frontend on ${FRONTEND_PORT}"
echo "Config: ${CONFIG_PATH}"
echo "Registry: ${REGISTRY_PATH}"
echo "Backend base for web: ${BACKEND_BASE}"
echo "Websocket base for web: ${WS_BASE}"

pids=()

cleanup() {
  trap - EXIT INT TERM
  for pid in "${pids[@]:-}"; do
    kill "$pid" 2>/dev/null || true
  done
  wait 2>/dev/null || true
}

trap cleanup EXIT INT TERM

(
  cd "$ROOT_DIR"
  go run ./cmd/worktreectl --config "$CONFIG_PATH" --registry "$REGISTRY_PATH" server --addr "$BACKEND_ADDR"
) &
pids+=($!)

(
  cd "$ROOT_DIR/web"
  if [[ "$FRONTEND_PORT" == "52269" ]]; then
    WORKTREE_BACKEND_BASE="$BACKEND_BASE" NEXT_PUBLIC_WS_BASE="$WS_BASE" npm run dev
  else
    WORKTREE_BACKEND_BASE="$BACKEND_BASE" NEXT_PUBLIC_WS_BASE="$WS_BASE" npm run dev -- --port "$FRONTEND_PORT"
  fi
) &
pids+=($!)

wait -n "${pids[@]}"
