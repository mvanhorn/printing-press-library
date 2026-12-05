.PHONY: build test lint install clean

BIN_EXT := $(if $(filter windows,$(shell go env GOOS)),.exe,)

build:
	go build -trimpath -o bin/citybikes-pp-cli$(BIN_EXT) ./cmd/citybikes-pp-cli

test:
	go test ./...

lint:
	golangci-lint run

install:
	go install ./cmd/citybikes-pp-cli

clean:
	rm -rf bin/

build-mcp:
	go build -trimpath -o bin/citybikes-pp-mcp$(BIN_EXT) ./cmd/citybikes-pp-mcp

install-mcp:
	go install ./cmd/citybikes-pp-mcp

build-all: build build-mcp
