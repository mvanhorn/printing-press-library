.PHONY: build test lint install clean

BIN_EXT := $(if $(filter windows,$(shell go env GOOS)),.exe,)

build:
	go build -trimpath -o bin/alphafold-db-pp-cli$(BIN_EXT) ./cmd/alphafold-db-pp-cli

test:
	go test ./...

lint:
	golangci-lint run

install:
	go install ./cmd/alphafold-db-pp-cli

clean:
	rm -rf bin/

build-mcp:
	go build -trimpath -o bin/alphafold-db-pp-mcp$(BIN_EXT) ./cmd/alphafold-db-pp-mcp

install-mcp:
	go install ./cmd/alphafold-db-pp-mcp

build-all: build build-mcp
