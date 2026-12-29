.PHONY: build test lint install clean

BIN_EXT := $(if $(filter windows,$(shell go env GOOS)),.exe,)

build:
	go build -trimpath -o bin/capturekit-pp-cli$(BIN_EXT) ./cmd/capturekit-pp-cli

test:
	go test ./...

lint:
	golangci-lint run

install:
	go install ./cmd/capturekit-pp-cli

clean:
	rm -rf bin/

build-mcp:
	go build -trimpath -o bin/capturekit-pp-mcp$(BIN_EXT) ./cmd/capturekit-pp-mcp

install-mcp:
	go install ./cmd/capturekit-pp-mcp

build-all: build build-mcp
