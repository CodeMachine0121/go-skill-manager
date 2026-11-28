BINARY  := bin/skillmgr
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -s -w -X main.version=$(VERSION)

.PHONY: build test lint fmt tidy check clean

build:
	go build -ldflags "$(LDFLAGS)" -o $(BINARY) ./cmd/skillmgr

test:
	go test -race ./...

lint:
	golangci-lint run

fmt:
	golangci-lint fmt

tidy:
	go mod tidy

check: lint test

clean:
	rm -rf bin
