.PHONY: build test lint install clean

BIN_EXT := $(if $(filter windows,$(shell go env GOOS)),.exe,)

build:
	go build -trimpath -o bin/us-treasury-fiscaldata-pp-cli$(BIN_EXT) ./cmd/us-treasury-fiscaldata-pp-cli

test:
	go test ./...

lint:
	golangci-lint run

install:
	go install ./cmd/us-treasury-fiscaldata-pp-cli

clean:
	rm -rf bin/

build-mcp:
	go build -trimpath -o bin/us-treasury-fiscaldata-pp-mcp$(BIN_EXT) ./cmd/us-treasury-fiscaldata-pp-mcp

install-mcp:
	go install ./cmd/us-treasury-fiscaldata-pp-mcp

build-all: build build-mcp
