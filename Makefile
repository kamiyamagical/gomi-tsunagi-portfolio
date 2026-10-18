.PHONY: run build check db-up db-down db-status migrate import-calendar frontend-install frontend-dev frontend-check frontend-test frontend-build integration-test api-check
run:
	go run ./cmd/server
build:
	go build -o bin/server ./cmd/server
check:
	go test ./...
	go vet ./...
db-up:
	docker compose up -d --wait
db-down:
	docker compose down
db-status:
	docker compose ps
migrate:
	go run ./cmd/migrate
import-calendar:
	go run ./cmd/import-calendar
frontend-install:
	cd frontend && npm ci
frontend-dev:
	cd frontend && npm run dev
frontend-check:
	cd frontend && npm run typecheck
frontend-test:
	cd frontend && npm test
frontend-build:
	cd frontend && npm run build
integration-test:
	sh scripts/test-integration.sh
api-check:
	cd frontend && node scripts/validate-openapi.mjs

seed-demo:
	go run ./cmd/seed-demo
daily-job:
	go run ./cmd/daily-job
inspect-plans:
	go run ./cmd/inspect-plans
build-jobs:
	go build -o bin/daily-job ./cmd/daily-job
enable-demo-login:
	go run ./cmd/enable-demo-login
prepare-demo:
	go run ./cmd/prepare-demo
