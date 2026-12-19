.PHONY: build test lint install clean

BIN_EXT := $(if $(filter windows,$(shell go env GOOS)),.exe,)

build:
	go build -trimpath -o bin/osrm-pp-cli$(BIN_EXT) ./cmd/osrm-pp-cli

test:
	go test ./...

lint:
	golangci-lint run

install:
	go install ./cmd/osrm-pp-cli

clean:
	rm -rf bin/

build-mcp:
	go build -trimpath -o bin/osrm-pp-mcp$(BIN_EXT) ./cmd/osrm-pp-mcp

install-mcp:
	go install ./cmd/osrm-pp-mcp

build-all: build build-mcp
