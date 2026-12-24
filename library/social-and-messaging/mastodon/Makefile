.PHONY: build test lint install clean

BIN_EXT := $(if $(filter windows,$(shell go env GOOS)),.exe,)

build:
	go build -trimpath -o bin/mastodon-pp-cli$(BIN_EXT) ./cmd/mastodon-pp-cli

test:
	go test ./...

lint:
	golangci-lint run

install:
	go install ./cmd/mastodon-pp-cli

clean:
	rm -rf bin/

build-mcp:
	go build -trimpath -o bin/mastodon-pp-mcp$(BIN_EXT) ./cmd/mastodon-pp-mcp

install-mcp:
	go install ./cmd/mastodon-pp-mcp

build-all: build build-mcp
