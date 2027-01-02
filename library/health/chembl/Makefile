.PHONY: build test lint install clean

BIN_EXT := $(if $(filter windows,$(shell go env GOOS)),.exe,)

build:
	go build -trimpath -o bin/chembl-pp-cli$(BIN_EXT) ./cmd/chembl-pp-cli

test:
	go test ./...

lint:
	golangci-lint run

install:
	go install ./cmd/chembl-pp-cli

clean:
	rm -rf bin/

build-mcp:
	go build -trimpath -o bin/chembl-pp-mcp$(BIN_EXT) ./cmd/chembl-pp-mcp

install-mcp:
	go install ./cmd/chembl-pp-mcp

build-all: build build-mcp
