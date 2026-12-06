package main

import (
	"os"

	"github.com/tracer-mohist/agent-cairn/internal/cli"
)

func main() {
	os.Exit(cli.Main(os.Args[1:]))
}
