.PHONY: build test lint install clean

BIN_EXT := $(if $(filter windows,$(shell go env GOOS)),.exe,)

build:
	go build -trimpath -o bin/endoflife-pp-cli$(BIN_EXT) ./cmd/endoflife-pp-cli

test:
	go test ./...

lint:
	golangci-lint run

install:
	go install ./cmd/endoflife-pp-cli

clean:
	rm -rf bin/

build-mcp:
	go build -trimpath -o bin/endoflife-pp-mcp$(BIN_EXT) ./cmd/endoflife-pp-mcp

install-mcp:
	go install ./cmd/endoflife-pp-mcp

build-all: build build-mcp
