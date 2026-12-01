.PHONY: web server agent seed-bin build run seed test tidy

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

seed: seed-bin
	DATA_DIR=./data ./bin/status-seed

test:
	go test ./...

tidy:
	go mod tidy
