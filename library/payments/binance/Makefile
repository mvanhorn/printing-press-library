.PHONY: build test lint install clean

BIN_EXT := $(if $(filter windows,$(shell go env GOOS)),.exe,)

build:
	go build -trimpath -o bin/binance-pp-cli$(BIN_EXT) ./cmd/binance-pp-cli

test:
	go test ./...

lint:
	golangci-lint run

install:
	go install ./cmd/binance-pp-cli

clean:
	rm -rf bin/

build-mcp:
	go build -trimpath -o bin/binance-pp-mcp$(BIN_EXT) ./cmd/binance-pp-mcp

install-mcp:
	go install ./cmd/binance-pp-mcp

build-all: build build-mcp
