.PHONY: build test lint install clean

BIN_EXT := $(if $(filter windows,$(shell go env GOOS)),.exe,)

build:
	go build -trimpath -o bin/bluesky-pp-cli$(BIN_EXT) ./cmd/bluesky-pp-cli

test:
	go test ./...

lint:
	golangci-lint run

install:
	go install ./cmd/bluesky-pp-cli

clean:
	rm -rf bin/

build-mcp:
	go build -trimpath -o bin/bluesky-pp-mcp$(BIN_EXT) ./cmd/bluesky-pp-mcp

install-mcp:
	go install ./cmd/bluesky-pp-mcp

build-all: build build-mcp
