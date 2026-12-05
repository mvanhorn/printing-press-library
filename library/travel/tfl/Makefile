.PHONY: build test lint install clean

BIN_EXT := $(if $(filter windows,$(shell go env GOOS)),.exe,)

build:
	go build -trimpath -o bin/tfl-pp-cli$(BIN_EXT) ./cmd/tfl-pp-cli

test:
	go test ./...

lint:
	golangci-lint run

install:
	go install ./cmd/tfl-pp-cli

clean:
	rm -rf bin/

build-mcp:
	go build -trimpath -o bin/tfl-pp-mcp$(BIN_EXT) ./cmd/tfl-pp-mcp

install-mcp:
	go install ./cmd/tfl-pp-mcp

build-all: build build-mcp
