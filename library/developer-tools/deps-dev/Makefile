.PHONY: build test lint install clean

BIN_EXT := $(if $(filter windows,$(shell go env GOOS)),.exe,)

build:
	go build -trimpath -o bin/deps-dev-pp-cli$(BIN_EXT) ./cmd/deps-dev-pp-cli

test:
	go test ./...

lint:
	golangci-lint run

install:
	go install ./cmd/deps-dev-pp-cli

clean:
	rm -rf bin/

build-mcp:
	go build -trimpath -o bin/deps-dev-pp-mcp$(BIN_EXT) ./cmd/deps-dev-pp-mcp

install-mcp:
	go install ./cmd/deps-dev-pp-mcp

build-all: build build-mcp
