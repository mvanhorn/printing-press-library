.PHONY: build test lint install clean

BIN_EXT := $(if $(filter windows,$(shell go env GOOS)),.exe,)

build:
	go build -trimpath -o bin/nhl-pp-cli$(BIN_EXT) ./cmd/nhl-pp-cli

test:
	go test ./...

lint:
	golangci-lint run

install:
	go install ./cmd/nhl-pp-cli

clean:
	rm -rf bin/

build-mcp:
	go build -trimpath -o bin/nhl-pp-mcp$(BIN_EXT) ./cmd/nhl-pp-mcp

install-mcp:
	go install ./cmd/nhl-pp-mcp

build-all: build build-mcp
