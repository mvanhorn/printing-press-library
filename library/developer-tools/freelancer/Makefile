.PHONY: build test lint install clean

BIN_EXT := $(if $(filter windows,$(shell go env GOOS)),.exe,)

build:
	go build -trimpath -o bin/freelancer-pp-cli$(BIN_EXT) ./cmd/freelancer-pp-cli

test:
	go test ./...

lint:
	golangci-lint run

install:
	go install ./cmd/freelancer-pp-cli

clean:
	rm -rf bin/

build-mcp:
	go build -trimpath -o bin/freelancer-pp-mcp$(BIN_EXT) ./cmd/freelancer-pp-mcp

install-mcp:
	go install ./cmd/freelancer-pp-mcp

build-all: build build-mcp
