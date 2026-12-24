.PHONY: build test lint install clean

BIN_EXT := $(if $(filter windows,$(shell go env GOOS)),.exe,)

build:
	go build -trimpath -o bin/kraken-pp-cli$(BIN_EXT) ./cmd/kraken-pp-cli

test:
	go test ./...

lint:
	golangci-lint run

install:
	go install ./cmd/kraken-pp-cli

clean:
	rm -rf bin/

build-mcp:
	go build -trimpath -o bin/kraken-pp-mcp$(BIN_EXT) ./cmd/kraken-pp-mcp

install-mcp:
	go install ./cmd/kraken-pp-mcp

build-all: build build-mcp
