#!/usr/bin/env bash
# notify.sh — tell the operator that the factory needs them.
#
#   bin/notify.sh "<title>" ["<body>"]
#
# A question that nobody knows is waiting costs hours: the workers that depend on it stay
# idle until the operator happens to look. Call this when a blocking question is written
# or an agent stops on something only the operator can answer.
# It shows a Herdr notification when it runs inside Herdr, otherwise a desktop notification
# (macOS, or notify-send), otherwise it rings the terminal bell. Every call is also
# appended to state/notifications.log. The title is prefixed with the round's name, so that
# an operator with several factories knows which one asks.
set -uo pipefail

ROOT=$(cd "$(dirname "$0")/.." && pwd)
title=${1:-}; body=${2:-}
if [ -z "$title" ] || [ "$title" = -h ] || [ "$title" = --help ]; then
  sed -n '2,12p' "$0" | sed 's/^# \{0,1\}//'
  exit 2
fi

ROUND=""
# shellcheck disable=SC1091
if [ -f "$ROOT/factory.env" ]; then . "$ROOT/factory.env"; fi
if [ -n "$ROUND" ]; then title="[$ROUND] $title"; fi

mkdir -p "$ROOT/state"
printf '%s\t%s\t%s\n' "$(date '+%Y-%m-%d %H:%M')" "$title" "$body" >> "$ROOT/state/notifications.log"

sent=0
if [ "${HERDR_ENV:-}" = 1 ] && command -v herdr >/dev/null 2>&1; then
  if [ -n "$body" ]; then
    herdr notification show "$title" --body "$body" --sound request >/dev/null 2>&1 && sent=1
  else
    herdr notification show "$title" --sound request >/dev/null 2>&1 && sent=1
  fi
fi
if [ "$sent" = 0 ] && command -v osascript >/dev/null 2>&1; then
  osascript -e 'on run argv' \
    -e 'display notification (item 2 of argv) with title (item 1 of argv)' \
    -e 'end run' "$title" "$body" >/dev/null 2>&1 && sent=1
fi
if [ "$sent" = 0 ] && command -v notify-send >/dev/null 2>&1; then
  notify-send "$title" "$body" >/dev/null 2>&1 && sent=1
fi
if [ "$sent" = 0 ]; then printf '\a'; fi
echo "notify: $title${body:+ — $body}"
