.PHONY: web server agent build run test tidy

web:
	cd web && npm install && npm run build

server:
	go build -o bin/status-server ./cmd/server

agent:
	go build -o bin/status-agent ./cmd/agent

build: web server agent

run: build
	DATA_DIR=./data ./bin/status-server

test:
	go test ./...

tidy:
	go mod tidy
