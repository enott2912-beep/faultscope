GO ?= go
BINARY ?= bin/faultscope

.PHONY: build fmt fmt-check vet lint test test-race check clean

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

check: fmt-check vet lint test-race

clean:
	rm -rf bin coverage.out coverage.html
