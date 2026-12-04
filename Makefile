.PHONY: web server agent seed-bin build run dev seed test test-web tidy govulncheck

GOPATH_BIN := $(shell go env GOPATH)/bin
AIR := $(shell command -v air 2>/dev/null || echo $(GOPATH_BIN)/air)

web:
	cd web && npm install && npm run build

server:
	go build -o bin/status-server ./cmd/server

agent:
	go build -o bin/status-agent ./cmd/agent

seed-bin:
	go build -o bin/status-seed ./cmd/seed

build: web server agent

run: build
	DATA_DIR=./data ./bin/status-server

# Live reload: air rebuilds the Go server; Vite HMR for the UI (use :5173).
dev:
	@test -x "$(AIR)" || go install github.com/air-verse/air@latest
	cd web && npm install
	@echo "API  http://127.0.0.1:8080  (air)"
	@echo "UI   http://127.0.0.1:5173  (vite — use this)"
	@trap 'kill 0' INT TERM EXIT; \
		"$(AIR)" & \
		(cd web && npm run dev) & \
		wait

seed: seed-bin
	DATA_DIR=./data ./bin/status-seed

test:
	go test ./...

test-web:
	cd web && npm test

govulncheck:
	go run golang.org/x/vuln/cmd/govulncheck@latest ./...

tidy:
	go mod tidy
