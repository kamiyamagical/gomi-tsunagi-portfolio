#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
export MYSQL_DATABASE=gomi_support_municipal_demo MYSQL_USER=municipal_demo MYSQL_PASSWORD=municipal_demo_local MYSQL_HOST=127.0.0.1 MYSQL_PORT=13317
export APP_ADDR=127.0.0.1:8082 ALLOWED_ORIGINS=http://127.0.0.1:8082,http://localhost:8082 DEV_ROLE_SWITCH=false
case "${1:-run}" in
 setup)
  docker compose -f compose.municipal-demo.yaml up -d --wait
  go run ./cmd/seed-municipal-demo
  ;;
 run) go run ./cmd/server ;;
 data) shift; go run ./cmd/municipal-data "$@" ;;
 stop) docker compose -f compose.municipal-demo.yaml stop ;;
 *) echo 'usage: municipal-demo.sh setup|run|data|stop' >&2; exit 1 ;;
esac
