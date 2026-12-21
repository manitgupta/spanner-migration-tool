.PHONY: fmt lint test test-emulator build clean

GO ?= go
GOIMPORTS ?= goimports
STATICCHECK ?= staticcheck
GOLANGCI_LINT ?= golangci-lint

fmt:
	$(GOIMPORTS) -w .
	$(GO) fmt ./...

lint:
	@unformatted=$$($(GOIMPORTS) -l .); \
	if [ -n "$$unformatted" ]; then \
		echo "Unformatted files (run make fmt):"; \
		echo "$$unformatted"; \
		exit 1; \
	fi
	$(GO) vet ./...
	@if command -v $(STATICCHECK) >/dev/null 2>&1; then \
		$(STATICCHECK) ./...; \
	else \
		echo "staticcheck not found; skipping"; \
	fi
	@if command -v $(GOLANGCI_LINT) >/dev/null 2>&1; then \
		$(GOLANGCI_LINT) run ./...; \
	else \
		echo "golangci-lint not found; skipping"; \
	fi

test:
	$(GO) test -race -count=1 ./...

test-emulator:
	@if [ -z "$${SPANNER_EMULATOR_HOST}" ]; then \
		echo "SPANNER_EMULATOR_HOST is not set; start the Spanner emulator or set SPANNER_EMULATOR_HOST=localhost:9010"; \
		exit 1; \
	fi
	$(GO) test -race -count=1 ./...

build:
	CGO_ENABLED=0 $(GO) build -trimpath -ldflags="-s -w" -o bin/migration-core ./cmd/migration-core

clean:
	rm -rf bin/
