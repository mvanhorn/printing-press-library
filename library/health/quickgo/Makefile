.PHONY: build test lint install clean

BIN_EXT := $(if $(filter windows,$(shell go env GOOS)),.exe,)

build:
	go build -trimpath -o bin/quickgo-pp-cli$(BIN_EXT) ./cmd/quickgo-pp-cli

test:
	go test ./...

lint:
	golangci-lint run

install:
	go install ./cmd/quickgo-pp-cli

clean:
	rm -rf bin/

build-mcp:
	go build -trimpath -o bin/quickgo-pp-mcp$(BIN_EXT) ./cmd/quickgo-pp-mcp

install-mcp:
	go install ./cmd/quickgo-pp-mcp

build-all: build build-mcp
