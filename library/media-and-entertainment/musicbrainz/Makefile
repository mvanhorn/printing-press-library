.PHONY: build test lint install clean

BIN_EXT := $(if $(filter windows,$(shell go env GOOS)),.exe,)

build:
	go build -trimpath -o bin/musicbrainz-pp-cli$(BIN_EXT) ./cmd/musicbrainz-pp-cli

test:
	go test ./...

lint:
	golangci-lint run

install:
	go install ./cmd/musicbrainz-pp-cli

clean:
	rm -rf bin/

build-mcp:
	go build -trimpath -o bin/musicbrainz-pp-mcp$(BIN_EXT) ./cmd/musicbrainz-pp-mcp

install-mcp:
	go install ./cmd/musicbrainz-pp-mcp

build-all: build build-mcp
