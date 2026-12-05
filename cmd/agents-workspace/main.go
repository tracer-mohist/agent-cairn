package main

import (
	"os"

	"agents-workspace/internal/cli"
)

func main() {
	os.Exit(cli.Main(os.Args[1:]))
}
