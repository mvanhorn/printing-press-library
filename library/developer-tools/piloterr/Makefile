.PHONY: build test lint install clean

BIN_EXT := $(if $(filter windows,$(shell go env GOOS)),.exe,)

build:
	go build -trimpath -o bin/piloterr-pp-cli$(BIN_EXT) ./cmd/piloterr-pp-cli

test:
	go test ./...

lint:
	golangci-lint run

install:
	go install ./cmd/piloterr-pp-cli

clean:
	rm -rf bin/

build-mcp:
	go build -trimpath -o bin/piloterr-pp-mcp$(BIN_EXT) ./cmd/piloterr-pp-mcp

install-mcp:
	go install ./cmd/piloterr-pp-mcp

build-all: build build-mcp
