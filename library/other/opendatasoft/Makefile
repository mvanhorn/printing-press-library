.PHONY: build test lint install clean

BIN_EXT := $(if $(filter windows,$(shell go env GOOS)),.exe,)

build:
	go build -trimpath -o bin/opendatasoft-pp-cli$(BIN_EXT) ./cmd/opendatasoft-pp-cli

test:
	go test ./...

lint:
	golangci-lint run

install:
	go install ./cmd/opendatasoft-pp-cli

clean:
	rm -rf bin/

build-mcp:
	go build -trimpath -o bin/opendatasoft-pp-mcp$(BIN_EXT) ./cmd/opendatasoft-pp-mcp

install-mcp:
	go install ./cmd/opendatasoft-pp-mcp

build-all: build build-mcp
