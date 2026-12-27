.PHONY: build test lint install clean

BIN_EXT := $(if $(filter windows,$(shell go env GOOS)),.exe,)

build:
	go build -trimpath -o bin/meetup-pp-cli$(BIN_EXT) ./cmd/meetup-pp-cli

test:
	go test ./...

lint:
	golangci-lint run

install:
	go install ./cmd/meetup-pp-cli

clean:
	rm -rf bin/

build-mcp:
	go build -trimpath -o bin/meetup-pp-mcp$(BIN_EXT) ./cmd/meetup-pp-mcp

install-mcp:
	go install ./cmd/meetup-pp-mcp

build-all: build build-mcp
