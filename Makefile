BINARY  := bin/skillmgr
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -s -w -X main.version=$(VERSION)

.PHONY: build test cover lint fmt tidy check clean

build:
	go build -ldflags "$(LDFLAGS)" -o $(BINARY) ./cmd/skillmgr

test:
	go test -race ./...

cover:
	rm -rf .cover && mkdir -p .cover/binary
	go test -race -coverpkg=./... -coverprofile=.cover/unit.out ./...
	GOCOVERDIR=$(CURDIR)/.cover/binary go test -count=1 ./test/
	go tool covdata textfmt -i=.cover/binary -o .cover/binary.out
	tail -n +2 .cover/binary.out | cat .cover/unit.out - > .cover/all.out
	go tool cover -func=.cover/all.out | tail -1

lint:
	golangci-lint run

fmt:
	golangci-lint fmt

tidy:
	go mod tidy

check: lint test

clean:
	rm -rf bin .cover
