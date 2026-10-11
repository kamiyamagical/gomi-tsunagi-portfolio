.PHONY: run build check db-up db-down db-status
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
