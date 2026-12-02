.PHONY: build test lint install clean

BIN_EXT := $(if $(filter windows,$(shell go env GOOS)),.exe,)

build:
	go build -trimpath -o bin/news-rss-pp-cli$(BIN_EXT) ./cmd/news-rss-pp-cli

test:
	go test ./...

lint:
	golangci-lint run

install:
	go install ./cmd/news-rss-pp-cli

clean:
	rm -rf bin/

build-mcp:
	go build -trimpath -o bin/news-rss-pp-mcp$(BIN_EXT) ./cmd/news-rss-pp-mcp

install-mcp:
	go install ./cmd/news-rss-pp-mcp

build-all: build build-mcp
