.PHONY: build test lint install clean

BIN_EXT := $(if $(filter windows,$(shell go env GOOS)),.exe,)

build:
	go build -trimpath -o bin/elcorteingles-supermercado-pp-cli$(BIN_EXT) ./cmd/elcorteingles-supermercado-pp-cli

test:
	go test ./...

lint:
	golangci-lint run

install:
	go install ./cmd/elcorteingles-supermercado-pp-cli

clean:
	rm -rf bin/

build-mcp:
	go build -trimpath -o bin/elcorteingles-supermercado-pp-mcp$(BIN_EXT) ./cmd/elcorteingles-supermercado-pp-mcp

install-mcp:
	go install ./cmd/elcorteingles-supermercado-pp-mcp

build-all: build build-mcp
