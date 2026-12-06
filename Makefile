# agents-workspace — unified quality entry (project engineering only).
# Product Workspace roots are unrelated to these targets.

GO ?= go
GOLANGCI_LINT_PKG := github.com/golangci/golangci-lint/cmd/golangci-lint
BIN_DIR := bin
DIST_DIR := dist
BINARY := agents-workspace
MODULE := ./cmd/agents-workspace

# Version for release-build artifacts (override: make release-build VERSION=v1.2.3)
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)

# Portable file list for gofmt (exclude generated/output dirs).
GO_FIND = find . -name '*.go' -not -path './.git/*' -not -path './bin/*' -not -path './dist/*'

.PHONY: fmt fmt-check lint test test-race build verify verify-ci \
	hooks-install hooks-uninstall release-build help

help:
	@echo "Targets: fmt fmt-check lint test test-race build verify verify-ci"
	@echo "         hooks-install hooks-uninstall release-build"

fmt:
	@$(GO_FIND) -exec gofmt -w {} +

fmt-check:
	@unformatted=$$($(GO_FIND) -exec gofmt -l {} +); \
	if [ -n "$$unformatted" ]; then \
		echo "gofmt needed on:"; \
		echo "$$unformatted"; \
		exit 1; \
	fi

lint:
	@$(GO) run $(GOLANGCI_LINT_PKG) run ./...

test:
	@$(GO) test ./...

test-race:
	@$(GO) test -race ./...

build:
	@mkdir -p $(BIN_DIR)
	@$(GO) build -o $(BIN_DIR)/$(BINARY) $(MODULE)

verify: fmt-check lint test build
	@echo "verify OK"

verify-ci: verify test-race
	@echo "verify-ci OK"

hooks-install:
	@git config core.hooksPath .githooks
	@echo "hooks installed (core.hooksPath=.githooks)"

hooks-uninstall:
	@git config --unset core.hooksPath || true
	@echo "hooks uninstalled"

release-build:
	@mkdir -p $(DIST_DIR)
	@set -e; \
	ver="$(VERSION)"; \
	ver="$${ver#v}"; \
	for spec in \
		"linux amd64" \
		"darwin amd64" \
		"darwin arm64" \
		"windows amd64"; do \
		set -- $$spec; \
		os=$$1; arch=$$2; \
		ext=""; \
		if [ "$$os" = "windows" ]; then ext=".exe"; fi; \
		out="$(DIST_DIR)/$(BINARY)_$${ver}_$${os}_$${arch}$$ext"; \
		echo "building $$out"; \
		GOOS=$$os GOARCH=$$arch CGO_ENABLED=0 $(GO) build -trimpath -ldflags="-s -w" -o "$$out" $(MODULE); \
	done; \
	(cd $(DIST_DIR) && sha256sum $(BINARY)_$${ver}_* > SHA256SUMS); \
	echo "artifacts in $(DIST_DIR)/"; \
	cat $(DIST_DIR)/SHA256SUMS
