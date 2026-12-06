package main

import (
	"flag"
	"fmt"
	"os"
	"strconv"
)

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	fs := flag.NewFlagSet("file-history", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	jsonOut := fs.Bool("json", false, "emit stable JSON report")
	gitOnly := fs.Bool("git-only", false, "skip collaboration platform lookup")
	refs := fs.String("refs", "all", "Git reference scope: all|current")
	relationDepth := fs.Int("relation-depth", 1, "collaboration relationship expansion depth")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() != 1 {
		fmt.Fprintf(os.Stderr, "usage: file-history [options] <PATH>\n")
		fs.PrintDefaults()
		return 2
	}
	path := fs.Arg(0)

	var refsMode RefsMode
	switch *refs {
	case "all":
		refsMode = RefsAll
	case "current":
		refsMode = RefsCurrent
	default:
		fmt.Fprintf(os.Stderr, "invalid --refs %q (want all|current)\n", *refs)
		return 2
	}
	if *relationDepth < 0 {
		fmt.Fprintf(os.Stderr, "invalid --relation-depth %s (must be >= 0)\n", strconv.Itoa(*relationDepth))
		return 2
	}

	git, err := CollectGitHistory(path, refsMode)
	if err != nil {
		fmt.Fprintf(os.Stderr, "file-history: %v\n", err)
		return 1
	}

	platform := CollectPlatformHistory(git, *gitOnly, *relationDepth)
	report := BuildReport(git, platform, path)

	var renderErr error
	if *jsonOut {
		renderErr = RenderJSON(os.Stdout, report)
	} else {
		renderErr = RenderText(os.Stdout, report)
	}
	if renderErr != nil {
		fmt.Fprintf(os.Stderr, "file-history: render: %v\n", renderErr)
		return 1
	}
	return 0
}
