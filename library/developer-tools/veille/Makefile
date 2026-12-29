.PHONY: build test lint install clean

BIN_EXT := $(if $(filter windows,$(shell go env GOOS)),.exe,)

build:
	go build -trimpath -o bin/veille-pp-cli$(BIN_EXT) ./cmd/veille-pp-cli

test:
	go test ./...

lint:
	golangci-lint run

install:
	go install ./cmd/veille-pp-cli

clean:
	rm -rf bin/

build-mcp:
	go build -trimpath -o bin/veille-pp-mcp$(BIN_EXT) ./cmd/veille-pp-mcp

install-mcp:
	go install ./cmd/veille-pp-mcp

build-all: build build-mcp
