GO ?= go
BINARY := pirsch
PACKAGE := ./cmd/pirsch-tui
DIST := dist
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -s -w -X main.version=$(VERSION)
PLATFORMS := linux/amd64 linux/arm64 darwin/amd64 darwin/arm64 windows/amd64 windows/arm64

# URL of the local development server
DEV_URL ?= https://localhost.com:9999

.PHONY: run run-dev build release test lint clean

# Starts the TUI using the Pirsch API.
run:
	$(GO) run $(PACKAGE)

# Starts the TUI using the local development server.
run-dev:
	$(GO) run $(PACKAGE) -url $(DEV_URL) -insecure

# Builds the binary for the current platform.
build:
	CGO_ENABLED=0 $(GO) build -trimpath -ldflags "$(LDFLAGS)" -o $(BINARY) $(PACKAGE)

# Builds the release binaries for all platforms and creates the checksums.
release: clean
	@mkdir -p $(DIST)
	@for platform in $(PLATFORMS); do \
		os=$${platform%/*}; arch=$${platform#*/}; \
		out=$(DIST)/$(BINARY)_$(VERSION)_$${os}_$${arch}; \
		if [ "$$os" = "windows" ]; then out=$$out.exe; fi; \
		echo "Building $$out"; \
		CGO_ENABLED=0 GOOS=$$os GOARCH=$$arch $(GO) build -trimpath -ldflags "$(LDFLAGS)" -o $$out $(PACKAGE) || exit 1; \
	done
	@cd $(DIST) && sha256sum * > checksums.txt
	@echo "Release $(VERSION) built in $(DIST)/"

test:
	$(GO) vet ./...
	$(GO) test ./...

lint:
	golangci-lint run ./...

clean:
	rm -rf $(DIST) $(BINARY)
