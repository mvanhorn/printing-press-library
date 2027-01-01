.PHONY: build test lint install clean

BIN_EXT := $(if $(filter windows,$(shell go env GOOS)),.exe,)

build:
	go build -trimpath -o bin/wikimedia-pageviews-pp-cli$(BIN_EXT) ./cmd/wikimedia-pageviews-pp-cli

test:
	go test ./...

lint:
	golangci-lint run

install:
	go install ./cmd/wikimedia-pageviews-pp-cli

clean:
	rm -rf bin/

build-mcp:
	go build -trimpath -o bin/wikimedia-pageviews-pp-mcp$(BIN_EXT) ./cmd/wikimedia-pageviews-pp-mcp

install-mcp:
	go install ./cmd/wikimedia-pageviews-pp-mcp

build-all: build build-mcp
