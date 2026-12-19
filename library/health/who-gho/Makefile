.PHONY: build test lint install clean

BIN_EXT := $(if $(filter windows,$(shell go env GOOS)),.exe,)

build:
	go build -trimpath -o bin/who-gho-pp-cli$(BIN_EXT) ./cmd/who-gho-pp-cli

test:
	go test ./...

lint:
	golangci-lint run

install:
	go install ./cmd/who-gho-pp-cli

clean:
	rm -rf bin/

build-mcp:
	go build -trimpath -o bin/who-gho-pp-mcp$(BIN_EXT) ./cmd/who-gho-pp-mcp

install-mcp:
	go install ./cmd/who-gho-pp-mcp

build-all: build build-mcp
