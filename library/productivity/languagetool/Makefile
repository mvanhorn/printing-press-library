.PHONY: build test lint install clean

BIN_EXT := $(if $(filter windows,$(shell go env GOOS)),.exe,)

build:
	go build -trimpath -o bin/languagetool-pp-cli$(BIN_EXT) ./cmd/languagetool-pp-cli

test:
	go test ./...

lint:
	golangci-lint run

install:
	go install ./cmd/languagetool-pp-cli

clean:
	rm -rf bin/

build-mcp:
	go build -trimpath -o bin/languagetool-pp-mcp$(BIN_EXT) ./cmd/languagetool-pp-mcp

install-mcp:
	go install ./cmd/languagetool-pp-mcp

build-all: build build-mcp
