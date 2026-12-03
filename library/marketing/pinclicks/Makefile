.PHONY: build test lint install clean

BIN_EXT := $(if $(filter windows,$(shell go env GOOS)),.exe,)

build:
	go build -trimpath -o bin/pinclicks-pp-cli$(BIN_EXT) ./cmd/pinclicks-pp-cli

test:
	go test ./...

lint:
	golangci-lint run

install:
	go install ./cmd/pinclicks-pp-cli

clean:
	rm -rf bin/

build-mcp:
	go build -trimpath -o bin/pinclicks-pp-mcp$(BIN_EXT) ./cmd/pinclicks-pp-mcp

install-mcp:
	go install ./cmd/pinclicks-pp-mcp

build-all: build build-mcp
