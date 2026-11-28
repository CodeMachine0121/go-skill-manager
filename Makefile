BINARY  := bin/skillmgr
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -s -w -X main.version=$(VERSION)

.PHONY: build test test-linux demo cover lint fmt tidy check clean

build:
	go build -ldflags "$(LDFLAGS)" -o $(BINARY) ./cmd/skillmgr

test:
	go test -race ./...

# Runs the suite on Linux as a non-root user (root would bypass the permission checks the tests rely on).
test-linux:
	docker run --rm --user 1000:1000 -e HOME=/tmp/home -e GOCACHE=/tmp/cache -e GOPATH=/tmp/go -e GOFLAGS=-buildvcs=false \
		-v "$(CURDIR)":/src:ro -w /src golang:1.27 sh -c 'mkdir -p $$HOME && go test ./...'

# Walks the binary through a realistic session against a fresh home folder in a throw-away container.
demo:
	docker run --rm --user 1000:1000 -v "$(CURDIR)":/src:ro golang:1.27 sh /src/scripts/demo.sh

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
