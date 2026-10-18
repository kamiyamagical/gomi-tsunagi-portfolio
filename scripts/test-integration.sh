#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
trap 'docker compose -f compose.test.yaml down' EXIT
docker compose -f compose.test.yaml up -d --wait
TEST_MYSQL_ADDR=127.0.0.1:13307 go test -p 1 -count=1 -v ./internal/calendar ./internal/httpapi ./internal/workflow ./internal/views -run TestMySQL
