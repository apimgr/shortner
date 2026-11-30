#!/usr/bin/env bash
# shellcheck shell=bash
# - - - - - - - - - - - - - - - - - - - - - - - - -
##@Version           :  202611301115-git
# @@Author           :  Jason Hempstead
# @@Contact          :  git-admin@casjaysdev.pro
# @@License          :  MIT
# @@ReadME            :  README.md
# @@Copyright        :  Copyright: (c) 2026 Jason Hempstead, Casjays Developments
# @@Created          :  Sunday, November 29, 2026 07:25 EST
# @@File             :  verify-licenses.sh
# @@Description      :  Verify shipped Go dependency licenses
# @@Changelog         :  Check standard and GUI dependency licenses
# @@Usage            :  bash scripts/verify-licenses.sh
# @@sudo/root        :  no
# @@Template         :  shell/bash
# - - - - - - - - - - - - - - - - - - - - - - - - -
# shellcheck disable=SC1001,SC1003,SC2001,SC2003,SC2016,SC2031,SC2034,SC2090,SC2115,SC2120,SC2155,SC2199,SC2229,SC2317,SC2329
# - - - - - - - - - - - - - - - - - - - - - - - - -
APPNAME="${0##*/}"
VERSION="202611301115-git"
RUN_USER="${USER}"
SET_UID="${UID}"
SCRIPT_SRC_DIR="${BASH_SOURCE%/*}"

set -eo pipefail

PROJECT_ORG="$(awk -F: '$1 == "project_org" && !found { gsub(/[[:space:]]/, "", $2); value = $2; found = 1 } END { print value }' IDEA.md)"
INTERNAL_NAME="$(awk -F: '$1 == "internal_name" && !found { gsub(/[[:space:]]/, "", $2); value = $2; found = 1 } END { print value }' IDEA.md)"
TMP_ROOT="${TMPDIR:-$HOME/.local/tmp}"
PROJECT_TMP_DIR="${PROJECT_TMP_DIR:-$TMP_ROOT/$PROJECT_ORG/$INTERNAL_NAME}"

if ! command -v go-licenses >/dev/null 2>&1; then
  printf 'ERROR: go-licenses not found; run inside casjaysdev/go:latest\n' >&2
  exit 69
fi

mkdir -p "$PROJECT_TMP_DIR/runs"
LICENSE_RUN_DIR=$(mktemp -d "$PROJECT_TMP_DIR/runs/$INTERNAL_NAME-XXXXXX")
trap 'if [ -d "$LICENSE_RUN_DIR" ]; then rm -r -- "$LICENSE_RUN_DIR"; fi' EXIT INT TERM

IGNORE_ARGS=()
if [ -r .github/license-overrides.txt ]; then
  while read -r module _; do
    [[ -z "$module" || "$module" == \#* ]] && continue
    IGNORE_ARGS+=(--ignore "$module")
  done <.github/license-overrides.txt
fi
LICENSES=$(go-licenses csv ./src/... "${IGNORE_ARGS[@]}")
GUI_GOFLAGS="${GOFLAGS:+$GOFLAGS }-tags=gui"
GUI_LICENSES=$(GOFLAGS="$GUI_GOFLAGS" go-licenses csv ./src/... "${IGNORE_ARGS[@]}")
LICENSES="$LICENSES"$'\n'"$GUI_LICENSES"$'\n'"$(awk 'NF && $1 !~ /^#/ { print $1 "," $2 }' .github/license-overrides.txt 2>/dev/null || true)"
if printf '%s\n' "$LICENSES" | grep -iE -- 'GPL|AGPL|LGPL'; then
  printf 'ERROR: copyleft license detected\n' >&2
  exit 1
fi

go-licenses csv ./src/... "${IGNORE_ARGS[@]}" >"$LICENSE_RUN_DIR/licenses.csv"
GOFLAGS="$GUI_GOFLAGS" go-licenses csv ./src/... "${IGNORE_ARGS[@]}" >"$LICENSE_RUN_DIR/gui-licenses.csv"
go-licenses save ./src/... "${IGNORE_ARGS[@]}" --save_path="$LICENSE_RUN_DIR/third_party_licenses"
GOFLAGS="$GUI_GOFLAGS" go-licenses save ./src/... "${IGNORE_ARGS[@]}" --save_path="$LICENSE_RUN_DIR/gui_third_party_licenses"
cat "$LICENSE_RUN_DIR/licenses.csv" "$LICENSE_RUN_DIR/gui-licenses.csv"

# ex: ts=2 sw=2 et filetype=sh
