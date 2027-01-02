.PHONY: build test lint install clean

BIN_EXT := $(if $(filter windows,$(shell go env GOOS)),.exe,)

build:
	go build -trimpath -o bin/coinbase-exchange-pp-cli$(BIN_EXT) ./cmd/coinbase-exchange-pp-cli

test:
	go test ./...

lint:
	golangci-lint run

install:
	go install ./cmd/coinbase-exchange-pp-cli

clean:
	rm -rf bin/

build-mcp:
	go build -trimpath -o bin/coinbase-exchange-pp-mcp$(BIN_EXT) ./cmd/coinbase-exchange-pp-mcp

install-mcp:
	go install ./cmd/coinbase-exchange-pp-mcp

build-all: build build-mcp
