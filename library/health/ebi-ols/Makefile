.PHONY: build test lint install clean

BIN_EXT := $(if $(filter windows,$(shell go env GOOS)),.exe,)

build:
	go build -trimpath -o bin/ebi-ols-pp-cli$(BIN_EXT) ./cmd/ebi-ols-pp-cli

test:
	go test ./...

lint:
	golangci-lint run

install:
	go install ./cmd/ebi-ols-pp-cli

clean:
	rm -rf bin/

build-mcp:
	go build -trimpath -o bin/ebi-ols-pp-mcp$(BIN_EXT) ./cmd/ebi-ols-pp-mcp

install-mcp:
	go install ./cmd/ebi-ols-pp-mcp

build-all: build build-mcp
