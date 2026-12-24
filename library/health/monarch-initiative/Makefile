.PHONY: build test lint install clean

BIN_EXT := $(if $(filter windows,$(shell go env GOOS)),.exe,)

build:
	go build -trimpath -o bin/monarch-initiative-pp-cli$(BIN_EXT) ./cmd/monarch-initiative-pp-cli

test:
	go test ./...

lint:
	golangci-lint run

install:
	go install ./cmd/monarch-initiative-pp-cli

clean:
	rm -rf bin/

build-mcp:
	go build -trimpath -o bin/monarch-initiative-pp-mcp$(BIN_EXT) ./cmd/monarch-initiative-pp-mcp

install-mcp:
	go install ./cmd/monarch-initiative-pp-mcp

build-all: build build-mcp
