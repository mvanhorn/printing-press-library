.PHONY: build test test-live-contacts lint install clean

BIN_EXT := $(if $(filter windows,$(shell go env GOOS)),.exe,)

build:
	go build -trimpath -o bin/loops-pp-cli$(BIN_EXT) ./cmd/loops-pp-cli

test:
	go test ./...

test-live-contacts:
	LOOPS_LIVE_CONTACT_LIFECYCLE=1 go test ./internal/cli -run TestLoopsContactLifecycleLive -count=1 -v

lint:
	golangci-lint run

install:
	go install ./cmd/loops-pp-cli

clean:
	rm -rf bin/

build-mcp:
	go build -trimpath -o bin/loops-pp-mcp$(BIN_EXT) ./cmd/loops-pp-mcp

install-mcp:
	go install ./cmd/loops-pp-mcp

build-all: build build-mcp
