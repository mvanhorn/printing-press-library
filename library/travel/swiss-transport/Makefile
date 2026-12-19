.PHONY: build test lint install clean

BIN_EXT := $(if $(filter windows,$(shell go env GOOS)),.exe,)

build:
	go build -trimpath -o bin/swiss-transport-pp-cli$(BIN_EXT) ./cmd/swiss-transport-pp-cli

test:
	go test ./...

lint:
	golangci-lint run

install:
	go install ./cmd/swiss-transport-pp-cli

clean:
	rm -rf bin/

build-mcp:
	go build -trimpath -o bin/swiss-transport-pp-mcp$(BIN_EXT) ./cmd/swiss-transport-pp-mcp

install-mcp:
	go install ./cmd/swiss-transport-pp-mcp

build-all: build build-mcp
