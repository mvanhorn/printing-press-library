.PHONY: build test lint install clean

BIN_EXT := $(if $(filter windows,$(shell go env GOOS)),.exe,)

build:
	go build -trimpath -o bin/yir-pp-cli$(BIN_EXT) ./cmd/yir-pp-cli

test:
	go test ./...

lint:
	golangci-lint run

install:
	go install ./cmd/yir-pp-cli

clean:
	rm -rf bin/

build-mcp:
	go build -trimpath -o bin/yir-pp-mcp$(BIN_EXT) ./cmd/yir-pp-mcp

install-mcp:
	go install ./cmd/yir-pp-mcp

build-all: build build-mcp
