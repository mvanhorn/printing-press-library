.PHONY: build test lint install clean

BIN_EXT := $(if $(filter windows,$(shell go env GOOS)),.exe,)

build:
	go build -trimpath -o bin/dexscreener-pp-cli$(BIN_EXT) ./cmd/dexscreener-pp-cli

test:
	go test ./...

lint:
	golangci-lint run

install:
	go install ./cmd/dexscreener-pp-cli

clean:
	rm -rf bin/

build-mcp:
	go build -trimpath -o bin/dexscreener-pp-mcp$(BIN_EXT) ./cmd/dexscreener-pp-mcp

install-mcp:
	go install ./cmd/dexscreener-pp-mcp

build-all: build build-mcp
