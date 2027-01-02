.PHONY: build test lint install clean

BIN_EXT := $(if $(filter windows,$(shell go env GOOS)),.exe,)

build:
	go build -trimpath -o bin/upwork-pp-cli$(BIN_EXT) ./cmd/upwork-pp-cli

test:
	go test ./...

lint:
	golangci-lint run

install:
	go install ./cmd/upwork-pp-cli

clean:
	rm -rf bin/

build-mcp:
	go build -trimpath -o bin/upwork-pp-mcp$(BIN_EXT) ./cmd/upwork-pp-mcp

install-mcp:
	go install ./cmd/upwork-pp-mcp

build-all: build build-mcp
