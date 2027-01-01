.PHONY: build test lint install clean

BIN_EXT := $(if $(filter windows,$(shell go env GOOS)),.exe,)

build:
	go build -trimpath -o bin/ban-adresse-pp-cli$(BIN_EXT) ./cmd/ban-adresse-pp-cli

test:
	go test ./...

lint:
	golangci-lint run

install:
	go install ./cmd/ban-adresse-pp-cli

clean:
	rm -rf bin/

build-mcp:
	go build -trimpath -o bin/ban-adresse-pp-mcp$(BIN_EXT) ./cmd/ban-adresse-pp-mcp

install-mcp:
	go install ./cmd/ban-adresse-pp-mcp

build-all: build build-mcp
