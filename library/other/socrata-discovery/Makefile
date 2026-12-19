.PHONY: build test lint install clean

BIN_EXT := $(if $(filter windows,$(shell go env GOOS)),.exe,)

build:
	go build -trimpath -o bin/socrata-discovery-pp-cli$(BIN_EXT) ./cmd/socrata-discovery-pp-cli

test:
	go test ./...

lint:
	golangci-lint run

install:
	go install ./cmd/socrata-discovery-pp-cli

clean:
	rm -rf bin/

build-mcp:
	go build -trimpath -o bin/socrata-discovery-pp-mcp$(BIN_EXT) ./cmd/socrata-discovery-pp-mcp

install-mcp:
	go install ./cmd/socrata-discovery-pp-mcp

build-all: build build-mcp
