.PHONY: build test lint install clean

BIN_EXT := $(if $(filter windows,$(shell go env GOOS)),.exe,)

build:
	go build -trimpath -o bin/nominatim-pp-cli$(BIN_EXT) ./cmd/nominatim-pp-cli

test:
	go test ./...

lint:
	golangci-lint run

install:
	go install ./cmd/nominatim-pp-cli

clean:
	rm -rf bin/

build-mcp:
	go build -trimpath -o bin/nominatim-pp-mcp$(BIN_EXT) ./cmd/nominatim-pp-mcp

install-mcp:
	go install ./cmd/nominatim-pp-mcp

build-all: build build-mcp
