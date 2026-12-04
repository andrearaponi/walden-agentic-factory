#!/usr/bin/env bash
# telemetry-hook.sh — what the scripts of the factory source to write their events to the spool.
#
#   . "$ROOT/bin/telemetry-hook.sh"       (ROOT is the factory folder; this file is sourced, not run)
#
#   telemetry_on                           sets _telemetry_on to 1 when telemetry is enabled, else 0
#   telemetry_now <time> [<id>]            names two variables: the time now and a new span id
#   telemetry_emit <arguments>             appends one record to state/telemetry/events.jsonl
#   telemetry_source_env <file>            sources factory.env and keeps the settings of the environment
#
# Telemetry is enabled when OTEL_EXPORTER_OTLP_ENDPOINT is not empty and OTEL_SDK_DISABLED is
# not true, in the environment or else in factory.env. telemetry_on uses builtins only: while
# telemetry is disabled a script that sources this file starts no process for it. The other
# functions start bin/telemetry.py, and only when it is enabled. They never change the exit
# status of the script and print nothing on its standard output.
# The names here start with telemetry_ or _telemetry_, so that a hook of with-lock.sh, which is
# sourced in the same shell, does not meet them by chance.

if [ "${BASH_SOURCE[0]}" = "$0" ]; then
  echo "telemetry-hook.sh is sourced by the scripts of the factory, not run" >&2
  exit 2
fi

_telemetry_on=0
_telemetry_val=""
_telemetry_keep=""

# _telemetry_trim <text>: the text without the blanks around it, in _telemetry_val.
_telemetry_trim() {
  _telemetry_val=${1#"${1%%[![:space:]]*}"}
  _telemetry_val=${_telemetry_val%"${_telemetry_val##*[![:space:]]}"}
}

# _telemetry_setting <NAME>: the value of a setting in _telemetry_val. The environment wins, even
# when it is empty; otherwise the last NAME=... line of factory.env, read as shlex reads it for
# the forms a factory uses: a quoted value, or a word that ends at a blank or at a #.
_telemetry_setting() {
  local name=$1 line value rest
  _telemetry_val=""
  if [ -n "${!name+set}" ]; then
    _telemetry_val=${!name}
    return 0
  fi
  if [ ! -f "$ROOT/factory.env" ]; then return 0; fi
  while IFS= read -r line || [ -n "$line" ]; do
    line=${line#"${line%%[![:space:]]*}"}
    case "$line" in
      "$name="*)
        value=${line#"$name="}
        value=${value#"${value%%[![:space:]]*}"}
        case "$value" in
          \"*) rest=${value#\"}
               case "$rest" in *\"*) value=${rest%%\"*} ;; *) value="" ;; esac ;;
          \'*) rest=${value#\'}
               case "$rest" in *\'*) value=${rest%%\'*} ;; *) value="" ;; esac ;;
          \#*) value="" ;;
          *) value=${value%%[[:space:]#]*} ;;
        esac
        _telemetry_val=$value
        ;;
    esac
  done < "$ROOT/factory.env"
}

telemetry_on() {
  local endpoint disabled
  _telemetry_on=0
  _telemetry_setting OTEL_SDK_DISABLED
  _telemetry_trim "$_telemetry_val"
  disabled=$_telemetry_val
  _telemetry_setting OTEL_EXPORTER_OTLP_ENDPOINT
  _telemetry_trim "$_telemetry_val"
  endpoint=$_telemetry_val
  case "$disabled" in [Tt][Rr][Uu][Ee]) return 0 ;; esac
  if [ -n "$endpoint" ]; then _telemetry_on=1; fi
  return 0
}

# telemetry_source_env <file>: the bare `. file` replaces, in place, a variable that the
# environment gave and exported. The eight settings keep the value of the environment.
telemetry_source_env() {
  local _telemetry_name
  _telemetry_keep=""
  for _telemetry_name in OTEL_EXPORTER_OTLP_ENDPOINT OTEL_EXPORTER_OTLP_HEADERS OTEL_EXPORTER_OTLP_COMPRESSION \
    OTEL_EXPORTER_OTLP_TIMEOUT OTEL_SERVICE_NAME OTEL_RESOURCE_ATTRIBUTES OTEL_SDK_DISABLED FACTORY_OTEL_CAPTURE; do
    if [ -n "${!_telemetry_name+set}" ]; then
      eval "_telemetry_kept_$_telemetry_name=\${$_telemetry_name}"
      _telemetry_keep="$_telemetry_keep $_telemetry_name"
    fi
  done
  # shellcheck disable=SC1090
  . "$1"
  for _telemetry_name in $_telemetry_keep; do
    eval "export $_telemetry_name=\"\$_telemetry_kept_$_telemetry_name\""
  done
}

# telemetry_now <time name> [<id name>]: while enabled, one run of bin/telemetry.py --now whose
# two words go to the named variables. A run that fails turns telemetry off for the script.
telemetry_now() {
  local out
  if [ "$_telemetry_on" != 1 ]; then return 0; fi
  if out=$("$ROOT/bin/telemetry.py" --now) && [ -n "$out" ]; then
    printf -v "$1" '%s' "${out%% *}"
    if [ -n "${2:-}" ]; then printf -v "$2" '%s' "${out#* }"; fi
  else
    _telemetry_on=0
  fi
  return 0
}

# telemetry_emit <arguments of bin/telemetry.py --emit>: its errors pass to standard error.
telemetry_emit() {
  if [ "$_telemetry_on" != 1 ]; then return 0; fi
  "$ROOT/bin/telemetry.py" --emit "$@" > /dev/null || true
  return 0
}
