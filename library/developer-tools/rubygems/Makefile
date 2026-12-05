.PHONY: build test lint install clean

BIN_EXT := $(if $(filter windows,$(shell go env GOOS)),.exe,)

build:
	go build -trimpath -o bin/rubygems-pp-cli$(BIN_EXT) ./cmd/rubygems-pp-cli

test:
	go test ./...

lint:
	golangci-lint run

install:
	go install ./cmd/rubygems-pp-cli

clean:
	rm -rf bin/

build-mcp:
	go build -trimpath -o bin/rubygems-pp-mcp$(BIN_EXT) ./cmd/rubygems-pp-mcp

install-mcp:
	go install ./cmd/rubygems-pp-mcp

build-all: build build-mcp
