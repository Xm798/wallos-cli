BINARY    := wallos
PKG       := ./cmd/wallos
BUILD_DIR := bin
DIST_DIR  := dist
CLI_PKG   := github.com/cyrus/wallos-cli/internal/cli

VERSION = $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
COMMIT  = $(shell git rev-parse --short HEAD 2>/dev/null || echo none)
DATE    = $(shell date -u +"%Y-%m-%dT%H:%M:%SZ")

GOFLAGS := -buildvcs=false
LDFLAGS = -s -w \
	-X $(CLI_PKG).Version=$(VERSION) \
	-X $(CLI_PKG).Commit=$(COMMIT) \
	-X $(CLI_PKG).Date=$(DATE)

PLATFORMS := darwin/arm64 darwin/amd64 linux/amd64 linux/arm64 windows/amd64

.PHONY: build install test test-race vet fmt clean release

build:
	@mkdir -p $(BUILD_DIR)
	go build $(GOFLAGS) -ldflags "$(LDFLAGS)" -o $(BUILD_DIR)/$(BINARY) $(PKG)

install:
	go install $(GOFLAGS) -ldflags "$(LDFLAGS)" $(PKG)

test:
	go test $(GOFLAGS) ./...

test-race:
	go test $(GOFLAGS) -race ./...

vet:
	go vet $(GOFLAGS) ./...

fmt:
	gofmt -s -w .

clean:
	rm -rf $(BUILD_DIR) $(DIST_DIR) $(BINARY)

release:
	@mkdir -p $(DIST_DIR)
	@for platform in $(PLATFORMS); do \
		GOOS=$${platform%/*}; \
		GOARCH=$${platform#*/}; \
		EXT=""; \
		if [ "$$GOOS" = "windows" ]; then EXT=".exe"; fi; \
		OUT="$(DIST_DIR)/$(BINARY)-$$GOOS-$$GOARCH$$EXT"; \
		echo "Building $$OUT"; \
		CGO_ENABLED=0 GOOS=$$GOOS GOARCH=$$GOARCH go build $(GOFLAGS) -trimpath -ldflags "$(LDFLAGS)" -o "$$OUT" $(PKG) || exit 1; \
	done
