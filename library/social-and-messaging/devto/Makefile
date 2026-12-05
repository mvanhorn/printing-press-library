.PHONY: build test lint install clean

BIN_EXT := $(if $(filter windows,$(shell go env GOOS)),.exe,)

build:
	go build -trimpath -o bin/devto-pp-cli$(BIN_EXT) ./cmd/devto-pp-cli

test:
	go test ./...

lint:
	golangci-lint run

install:
	go install ./cmd/devto-pp-cli

clean:
	rm -rf bin/

build-mcp:
	go build -trimpath -o bin/devto-pp-mcp$(BIN_EXT) ./cmd/devto-pp-mcp

install-mcp:
	go install ./cmd/devto-pp-mcp

build-all: build build-mcp
