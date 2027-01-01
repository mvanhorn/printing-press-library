.PHONY: build test lint install clean

BIN_EXT := $(if $(filter windows,$(shell go env GOOS)),.exe,)

build:
	go build -trimpath -o bin/opendota-pp-cli$(BIN_EXT) ./cmd/opendota-pp-cli

test:
	go test ./...

lint:
	golangci-lint run

install:
	go install ./cmd/opendota-pp-cli

clean:
	rm -rf bin/

build-mcp:
	go build -trimpath -o bin/opendota-pp-mcp$(BIN_EXT) ./cmd/opendota-pp-mcp

install-mcp:
	go install ./cmd/opendota-pp-mcp

build-all: build build-mcp
