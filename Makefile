# agents-workspace — unified quality entry (project engineering only).
# Product Workspace roots are unrelated to these targets.
# Complex logic lives under scripts/continuous-integration and
# scripts/continuous-delivery; Make only invokes those scripts.

GO ?= go
BIN_DIR := bin
DIST_DIR := dist
BINARY := agents-workspace
MODULE := ./cmd/agents-workspace

# Version for release-build artifacts (override: make release-build VERSION=v1.2.3)
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)

CI_SCRIPTS := ./scripts/continuous-integration
CD_SCRIPTS := ./scripts/continuous-delivery

.PHONY: fmt fmt-check lint test test-race build verify verify-ci \
	hooks-install hooks-uninstall release-build help

help:
	@echo "Targets: fmt fmt-check lint test test-race build verify verify-ci"
	@echo "         hooks-install hooks-uninstall release-build"

fmt:
	@$(CI_SCRIPTS)/fmt.sh

fmt-check:
	@$(CI_SCRIPTS)/fmt-check.sh

lint:
	@GO=$(GO) $(CI_SCRIPTS)/lint.sh

test:
	@GO=$(GO) $(CI_SCRIPTS)/test.sh

test-race:
	@GO=$(GO) $(CI_SCRIPTS)/test-race.sh

build:
	@GO=$(GO) BIN_DIR=$(BIN_DIR) BINARY=$(BINARY) MODULE=$(MODULE) $(CI_SCRIPTS)/build.sh

verify:
	@GO=$(GO) BIN_DIR=$(BIN_DIR) BINARY=$(BINARY) MODULE=$(MODULE) $(CI_SCRIPTS)/verify.sh

verify-ci:
	@GO=$(GO) BIN_DIR=$(BIN_DIR) BINARY=$(BINARY) MODULE=$(MODULE) $(CI_SCRIPTS)/verify-ci.sh

hooks-install:
	@git config core.hooksPath .githooks
	@echo "hooks installed (core.hooksPath=.githooks)"

hooks-uninstall:
	@git config --unset core.hooksPath || true
	@echo "hooks uninstalled"

release-build:
	@GO=$(GO) DIST_DIR=$(DIST_DIR) BINARY=$(BINARY) MODULE=$(MODULE) VERSION=$(VERSION) \
		$(CD_SCRIPTS)/release-build.sh
