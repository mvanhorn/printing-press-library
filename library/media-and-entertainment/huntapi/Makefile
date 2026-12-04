.PHONY: build test lint install clean

BIN_EXT := $(if $(filter windows,$(shell go env GOOS)),.exe,)

build:
	go build -trimpath -o bin/huntapi-pp-cli$(BIN_EXT) ./cmd/huntapi-pp-cli

test:
	go test ./...

lint:
	golangci-lint run

install:
	go install ./cmd/huntapi-pp-cli

clean:
	rm -rf bin/

build-mcp:
	go build -trimpath -o bin/huntapi-pp-mcp$(BIN_EXT) ./cmd/huntapi-pp-mcp

install-mcp:
	go install ./cmd/huntapi-pp-mcp

build-all: build build-mcp
