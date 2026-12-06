//go:build tools

package tools

// Pinned development tools. Versions live in go.mod — never use @latest in Makefile/CI.
import (
	_ "github.com/golangci/golangci-lint/v2/cmd/golangci-lint"
	_ "golang.org/x/vuln/cmd/govulncheck"
)
