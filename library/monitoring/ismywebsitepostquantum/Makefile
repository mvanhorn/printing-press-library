.PHONY: build test lint install clean

BIN_EXT := $(if $(filter windows,$(shell go env GOOS)),.exe,)

build:
	go build -trimpath -o bin/ismywebsitepostquantum-pp-cli$(BIN_EXT) ./cmd/ismywebsitepostquantum-pp-cli

test:
	go test ./...

lint:
	golangci-lint run

install:
	go install ./cmd/ismywebsitepostquantum-pp-cli

clean:
	rm -rf bin/

build-mcp:
	go build -trimpath -o bin/ismywebsitepostquantum-pp-mcp$(BIN_EXT) ./cmd/ismywebsitepostquantum-pp-mcp

install-mcp:
	go install ./cmd/ismywebsitepostquantum-pp-mcp

build-all: build build-mcp
