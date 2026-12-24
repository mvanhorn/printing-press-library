.PHONY: build test lint install clean

BIN_EXT := $(if $(filter windows,$(shell go env GOOS)),.exe,)

build:
	go build -trimpath -o bin/adsb-lol-pp-cli$(BIN_EXT) ./cmd/adsb-lol-pp-cli

test:
	go test ./...

lint:
	golangci-lint run

install:
	go install ./cmd/adsb-lol-pp-cli

clean:
	rm -rf bin/

build-mcp:
	go build -trimpath -o bin/adsb-lol-pp-mcp$(BIN_EXT) ./cmd/adsb-lol-pp-mcp

install-mcp:
	go install ./cmd/adsb-lol-pp-mcp

build-all: build build-mcp
