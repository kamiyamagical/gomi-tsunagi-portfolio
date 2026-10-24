#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
# Each invocation owns its container, network and ephemeral host port. A fixed
# project lets concurrent runs delete each other's fixtures or stop their DB.
run_dir=$(mktemp -d "${TMPDIR:-/tmp}/gomi-integration.XXXXXXXX")
project="gomi-test-$(basename "$run_dir" | tr '[:upper:].' '[:lower:]-')"
compose() {
    docker compose -p "$project" -f compose.test.yaml "$@"
}
cleanup() {
    status=$?
    trap - EXIT
    compose down || status=1
    rmdir "$run_dir" || status=1
    exit "$status"
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM
compose up -d --wait
test_addr=$(compose port db 3306)
case "$test_addr" in
    127.0.0.1:[0-9]*) ;;
    *) echo "Unexpected test database address: $test_addr" >&2; exit 1 ;;
esac
printf 'Integration database: %s (%s)\n' "$test_addr" "$project"
# Packages share fixtures within one invocation, so keep them sequential.
TEST_MYSQL_ADDR="$test_addr" go test -p 1 -count=1 -v ./internal/calendar ./internal/httpapi ./internal/workflow ./internal/views -run TestMySQL
