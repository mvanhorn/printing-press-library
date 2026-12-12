.PHONY: build test lint install clean

BIN_EXT := $(if $(filter windows,$(shell go env GOOS)),.exe,)

build:
	go build -trimpath -o bin/figshare-pp-cli$(BIN_EXT) ./cmd/figshare-pp-cli

test:
	go test ./...

lint:
	golangci-lint run

install:
	go install ./cmd/figshare-pp-cli

clean:
	rm -rf bin/

build-mcp:
	go build -trimpath -o bin/figshare-pp-mcp$(BIN_EXT) ./cmd/figshare-pp-mcp

install-mcp:
	go install ./cmd/figshare-pp-mcp

build-all: build build-mcp
