.PHONY: build test lint install clean

BIN_EXT := $(if $(filter windows,$(shell go env GOOS)),.exe,)

build:
	go build -trimpath -o bin/asin-pp-cli$(BIN_EXT) ./cmd/asin-pp-cli

test:
	go test ./...

lint:
	golangci-lint run

install:
	go install ./cmd/asin-pp-cli

clean:
	rm -rf bin/

build-mcp:
	go build -trimpath -o bin/asin-pp-mcp$(BIN_EXT) ./cmd/asin-pp-mcp

install-mcp:
	go install ./cmd/asin-pp-mcp

build-all: build build-mcp
