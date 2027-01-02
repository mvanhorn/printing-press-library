.PHONY: build test lint install clean

BIN_EXT := $(if $(filter windows,$(shell go env GOOS)),.exe,)

build:
	go build -trimpath -o bin/npi-registry-pp-cli$(BIN_EXT) ./cmd/npi-registry-pp-cli

test:
	go test ./...

lint:
	golangci-lint run

install:
	go install ./cmd/npi-registry-pp-cli

clean:
	rm -rf bin/

build-mcp:
	go build -trimpath -o bin/npi-registry-pp-mcp$(BIN_EXT) ./cmd/npi-registry-pp-mcp

install-mcp:
	go install ./cmd/npi-registry-pp-mcp

build-all: build build-mcp
