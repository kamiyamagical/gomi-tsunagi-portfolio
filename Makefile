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

.PHONY: seed-realistic
seed-realistic:
	go run ./cmd/seed-realistic

.PHONY: seed-operations
seed-operations:
	go run ./cmd/seed-operations

.PHONY: clean-presentation-data
clean-presentation-data:
	go run ./cmd/clean-presentation-data -apply

.PHONY: dev-preview
dev-preview: frontend-build
	DEV_ROLE_SWITCH=true APP_ADDR=127.0.0.1:8081 ALLOWED_ORIGINS=http://127.0.0.1:8081,http://localhost:8081 go run ./cmd/server

.PHONY: municipal-demo-setup municipal-demo municipal-demo-stop municipal-status
municipal-demo-setup:
	sh scripts/municipal-demo.sh setup
municipal-demo: frontend-build
	sh scripts/municipal-demo.sh run
municipal-demo-stop:
	sh scripts/municipal-demo.sh stop
municipal-status:
	go run ./cmd/municipal-data -action status
