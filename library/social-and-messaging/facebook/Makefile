.PHONY: build test lint install clean

BIN_EXT := $(if $(filter windows,$(shell go env GOOS)),.exe,)

build:
	go build -trimpath -o bin/facebook-pp-cli$(BIN_EXT) ./cmd/facebook-pp-cli

test:
	go test ./...

lint:
	golangci-lint run

install:
	go install ./cmd/facebook-pp-cli

clean:
	rm -rf bin/

build-mcp:
	go build -trimpath -o bin/facebook-pp-mcp$(BIN_EXT) ./cmd/facebook-pp-mcp

install-mcp:
	go install ./cmd/facebook-pp-mcp

build-all: build build-mcp
