.PHONY: build test lint install clean

BIN_EXT := $(if $(filter windows,$(shell go env GOOS)),.exe,)

build:
	go build -trimpath -o bin/aviationweather-pp-cli$(BIN_EXT) ./cmd/aviationweather-pp-cli

test:
	go test ./...

lint:
	golangci-lint run

install:
	go install ./cmd/aviationweather-pp-cli

clean:
	rm -rf bin/

build-mcp:
	go build -trimpath -o bin/aviationweather-pp-mcp$(BIN_EXT) ./cmd/aviationweather-pp-mcp

install-mcp:
	go install ./cmd/aviationweather-pp-mcp

build-all: build build-mcp
