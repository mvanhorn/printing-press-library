.PHONY: build test lint install clean

BIN_EXT := $(if $(filter windows,$(shell go env GOOS)),.exe,)

build:
	go build -trimpath -o bin/datausa-pp-cli$(BIN_EXT) ./cmd/datausa-pp-cli

test:
	go test ./...

lint:
	golangci-lint run

install:
	go install ./cmd/datausa-pp-cli

clean:
	rm -rf bin/

build-mcp:
	go build -trimpath -o bin/datausa-pp-mcp$(BIN_EXT) ./cmd/datausa-pp-mcp

install-mcp:
	go install ./cmd/datausa-pp-mcp

build-all: build build-mcp
