# agents-workspace — unified quality entry (project engineering only).
# Product Workspace roots are unrelated to these targets.
# Complex logic lives under scripts/continuous-integration and
# scripts/continuous-delivery; Make only invokes those scripts.
#
# Run `make` or `make help` to list the targets.

.DEFAULT_GOAL := help

GO ?= go
BIN_DIR := bin
DIST_DIR := dist
BINARY := agents-workspace
MODULE := ./cmd/agents-workspace

# Version for release-build artifacts (override: make release-build VERSION=v1.2.3)
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)

CI_SCRIPTS := ./scripts/continuous-integration
CD_SCRIPTS := ./scripts/continuous-delivery

.PHONY: help fmt fmt-check lint test test-race build verify verify-ci \
	govulncheck hooks-install hooks-uninstall release-build

# Getting started
# ---------------
help: ## show this help
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) \
		| awk 'BEGIN {FS = ":.*?## "}; {printf "  %-18s %s\n", $$1, $$2}'

# Code quality
# ------------
fmt: ## format Go sources with gofmt
	@$(CI_SCRIPTS)/fmt.sh

fmt-check: ## fail if any Go file needs gofmt
	@$(CI_SCRIPTS)/fmt-check.sh

lint: ## run pinned golangci-lint
	@GO=$(GO) $(CI_SCRIPTS)/lint.sh

# Testing
# -------
test: ## run go test ./...
	@GO=$(GO) $(CI_SCRIPTS)/test.sh

test-race: ## run go test -race ./...
	@GO=$(GO) $(CI_SCRIPTS)/test-race.sh

# Build and gates
# ---------------
build: ## build bin/agents-workspace
	@GO=$(GO) BIN_DIR=$(BIN_DIR) BINARY=$(BINARY) MODULE=$(MODULE) $(CI_SCRIPTS)/build.sh

verify: ## local gate: fmt-check + lint + test + build
	@GO=$(GO) BIN_DIR=$(BIN_DIR) BINARY=$(BINARY) MODULE=$(MODULE) $(CI_SCRIPTS)/verify.sh

verify-ci: ## CI gate: verify + test-race
	@GO=$(GO) BIN_DIR=$(BIN_DIR) BINARY=$(BINARY) MODULE=$(MODULE) $(CI_SCRIPTS)/verify-ci.sh

govulncheck: ## run pinned govulncheck ./...
	@GO=$(GO) $(CI_SCRIPTS)/govulncheck.sh

# Hooks
# -----
hooks-install: ## point core.hooksPath at .githooks
	@git config core.hooksPath .githooks
	@echo "hooks installed (core.hooksPath=.githooks)"

hooks-uninstall: ## unset core.hooksPath
	@git config --unset core.hooksPath || true
	@echo "hooks uninstalled"

# Release
# -------
release-build: ## cross-compile into dist/ with SHA256SUMS
	@GO=$(GO) DIST_DIR=$(DIST_DIR) BINARY=$(BINARY) MODULE=$(MODULE) VERSION=$(VERSION) \
		$(CD_SCRIPTS)/release-build.sh
