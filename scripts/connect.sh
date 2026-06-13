#!/usr/bin/env bash
set -euo pipefail

REMOTE_PORT=1216
LOCAL_PORT=1216
OPEN=0
IDENTITY=()
USER_HOST=""

while [[ $# -gt 0 ]]; do
  case "$1" in
    --host) USER_HOST="$2"; shift 2 ;;
    --user) USER="$2"; shift 2 ;;
    --remote-port) REMOTE_PORT="$2"; shift 2 ;;
    --local-port) LOCAL_PORT="$2"; shift 2 ;;
    --identity-file) IDENTITY=(-i "$2"); shift 2 ;;
    --open) OPEN=1; shift ;;
    *) USER_HOST="$1"; shift ;;
  esac
done

if [[ -z "${USER_HOST}" ]]; then
  echo "usage: scripts/connect.sh --host host [--user user] [--identity-file key] [--local-port 1216] [--remote-port 1216] [--open]" >&2
  exit 2
fi
if [[ -n "${USER:-}" ]]; then
  USER_HOST="${USER}@${USER_HOST}"
fi

URL="http://127.0.0.1:${LOCAL_PORT}"
if [[ "$OPEN" == "1" ]]; then
  (sleep 1; xdg-open "$URL" >/dev/null 2>&1 || open "$URL" >/dev/null 2>&1 || true) &
fi
exec ssh -N -L "127.0.0.1:${LOCAL_PORT}:127.0.0.1:${REMOTE_PORT}" "${IDENTITY[@]}" "$USER_HOST"
