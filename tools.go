//go:build tools

package tools

// Pinned development tools. Versions live in go.mod — never use @latest in Makefile/CI.
import (
	_ "honnef.co/go/tools/cmd/staticcheck"
)
