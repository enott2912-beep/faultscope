GO ?= go
BINARY ?= bin/faultscope

.PHONY: build fmt fmt-check vet lint test test-race test-cover fuzz bench check clean

build:
	$(GO) build -o $(BINARY) ./cmd/faultscope

fmt:
	gofmt -w .

fmt-check:
	@files="$$(gofmt -l .)"; \
	if [ -n "$$files" ]; then \
		echo "Unformatted files:"; \
		echo "$$files"; \
		exit 1; \
	fi

vet:
	$(GO) vet ./...

lint:
	$(GO) tool golangci-lint run

test:
	$(GO) test ./...

test-race:
	$(GO) test -race ./...

test-cover:
	$(GO) test -coverprofile=coverage.out ./...
	$(GO) tool cover -func=coverage.out | tail -1

fuzz:
	$(GO) test -fuzz=FuzzParseLine -fuzztime=30s ./internal/parser

bench:
	$(GO) test -run=^$$ -bench=. -benchmem ./internal/parser ./internal/stats ./internal/app

check: fmt-check vet lint test-race

clean:
	rm -rf bin coverage.out coverage.html
