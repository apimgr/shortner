#!/usr/bin/env bash
# @@License      : MIT
# @@Description  : Explicit isolated capacity or 24-hour Go server performance run
#
# Run one performance mode explicitly:
#   SHORTNER_PERF_CAPACITY_HOLD=10m bash tests/performance-test.sh capacity
#   bash tests/performance-test.sh soak
#
# This long-running resource test is never part of CI or the default test gate.

set -euo pipefail

perf_script_path="${BASH_SOURCE[0]}"
case "$perf_script_path" in
  /*) ;;
  *) perf_script_path="$PWD/$perf_script_path" ;;
esac
perf_script_dir="$(cd "${perf_script_path%/*}" && pwd -P)"
# shellcheck source=tests/common.sh
. "$perf_script_dir/common.sh"

if ! __have_cmd docker; then
  printf 'ERROR: docker is required for the isolated performance test\n' >&2
  exit 69
fi

mode="${1:-}"
case "$mode" in
  capacity)
    if [ -z "${SHORTNER_PERF_CAPACITY_HOLD:-}" ]; then
      printf 'ERROR: set SHORTNER_PERF_CAPACITY_HOLD to explicitly select the capacity-check duration\n' >&2
      exit 64
    fi
    hold_duration="$SHORTNER_PERF_CAPACITY_HOLD"
    idle_timeout="${SHORTNER_PERF_IDLE_TIMEOUT:-120s}"
    test_name="TestPerformanceConnectionCapacity"
    test_timeout="${SHORTNER_PERF_TEST_TIMEOUT:-2h}"
    docker_timeout="${SHORTNER_PERF_DOCKER_TIMEOUT:-9000}"
    ;;
  soak)
    hold_duration="${SHORTNER_PERF_SOAK_HOLD:-24h}"
    idle_timeout="${SHORTNER_PERF_IDLE_TIMEOUT:-26h}"
    test_name="TestPerformanceTwentyFourHourSoak"
    test_timeout="${SHORTNER_PERF_TEST_TIMEOUT:-25h}"
    docker_timeout="${SHORTNER_PERF_DOCKER_TIMEOUT:-93600}"
    ;;
  *)
    printf 'Usage: SHORTNER_PERF_CAPACITY_HOLD=10m bash tests/performance-test.sh capacity\n'
    printf '       bash tests/performance-test.sh soak\n'
    exit 64
    ;;
esac

connection_count="${SHORTNER_PERF_CONNECTIONS:-500000}"
case "$connection_count" in
  '' | *[!0-9]*)
    printf 'ERROR: SHORTNER_PERF_CONNECTIONS must be a positive integer\n' >&2
    exit 64
    ;;
esac
if [ "$connection_count" -lt 500000 ] && [ "${SHORTNER_PERF_ALLOW_SMALL:-}" != 1 ]; then
  printf 'ERROR: runs below 500000 connections require SHORTNER_PERF_ALLOW_SMALL=1 and are diagnostic only\n' >&2
  exit 64
fi
# shellcheck disable=SC2154
container_name="$project_name-perf-$mode-$(__random_suffix)"
network_name="$container_name-net"
network_created=0
test_dir=""

__cleanup() {
  local exit_code="$?"
  local cleanup_failed=0
  trap - EXIT INT TERM
  if docker container inspect "$container_name" >/dev/null 2>&1; then
    if ! docker stop --time 10 "$container_name" >/dev/null; then
      printf 'ERROR: could not stop performance container %s\n' "$container_name" >&2
      cleanup_failed=1
    elif docker container inspect "$container_name" >/dev/null 2>&1 && ! docker rm -v "$container_name" >/dev/null; then
      printf 'ERROR: could not remove performance container %s\n' "$container_name" >&2
      cleanup_failed=1
    fi
  fi
  if [ -n "$test_dir" ] && [ -d "$test_dir" ]; then
    if ! rm -r -- "$test_dir"; then
      printf 'ERROR: could not remove performance test directory %s\n' "$test_dir" >&2
      cleanup_failed=1
    fi
  fi
  if [ "$network_created" -eq 1 ] && docker network inspect "$network_name" >/dev/null 2>&1; then
    if ! docker network rm "$network_name" >/dev/null; then
      printf 'ERROR: could not remove performance test network %s\n' "$network_name" >&2
      cleanup_failed=1
    fi
  fi
  if [ "$cleanup_failed" -ne 0 ] && [ "$exit_code" -eq 0 ]; then exit_code=1; fi
  exit "$exit_code"
}
trap __cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

test_dir="$(__make_temp_dir)"
# shellcheck disable=SC2154
mkdir -p "$go_cache" "$go_build_cache"
export DOCKER_TIMEOUT="$docker_timeout"
__docker network create --driver bridge "$network_name" >/dev/null
network_created=1

printf 'Running %s with %s server connections for %s in Docker.\n' \
  "$mode" "$connection_count" "$hold_duration"
# shellcheck disable=SC2154
printf 'Idle timeout: %s; toolchain: %s\n' "$idle_timeout" "$go_image"

# shellcheck disable=SC2154
__docker run --rm --no-healthcheck \
  --name "$container_name" \
  --network "$network_name" \
  --memory="${SHORTNER_PERF_MEMORY:-32g}" \
  --cpus="${SHORTNER_PERF_CPUS:-4}" \
  --ulimit nofile=1100000:1100000 \
  -v "$project_dir:/app" \
  -v "$go_cache:/usr/local/share/go/pkg/mod" \
  -v "$go_build_cache:/usr/local/share/go/cache" \
  -v "$test_dir:/testtmp" \
  -w /app \
  -e CGO_ENABLED=0 \
  -e GOMODCACHE=/usr/local/share/go/pkg/mod \
  -e GOCACHE=/usr/local/share/go/cache \
  -e GOFLAGS=-buildvcs=false \
  -e TMPDIR=/testtmp \
  -e SHORTNER_PERF_CONNECTIONS="$connection_count" \
  -e SHORTNER_PERF_ALLOW_SMALL="${SHORTNER_PERF_ALLOW_SMALL:-}" \
  -e SHORTNER_PERF_CAPACITY_HOLD="$hold_duration" \
  -e SHORTNER_PERF_SOAK_HOLD="$hold_duration" \
  -e SHORTNER_PERF_IDLE_TIMEOUT="$idle_timeout" \
  "$go_image" \
  go test ./src/server -run "^${test_name}$" \
  -count=1 -timeout "$test_timeout"
