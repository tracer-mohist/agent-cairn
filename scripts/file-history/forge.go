package main

import "strings"

// PlatformResult is the collaboration-platform adapter output.
// T3 will populate proven Origin surfaces only. This stub reports status from
// T2 research without inventing Issue APIs or unverified endpoints.
// See Project store docs/file-history-origin-capabilities.md.
type PlatformResult struct {
	Status         string // skipped | unavailable | unsupported | partial | ok
	Provider       string // e.g. origin, github, none, unknown
	Limitations    []string
	UnresolvedRefs []string
	Nodes          []Node
	Edges          []Edge
	PullRequests   int
	Issues         int
}

// CollectPlatformHistory is a stub until T3. It does not call Origin or invent Issues.
// When gitOnly is set, platform lookup is skipped. Otherwise status is unavailable
// with T2-derived limitations so Git-only results remain usable.
func CollectPlatformHistory(git *GitCollection, gitOnly bool, relationDepth int) PlatformResult {
	_ = relationDepth
	if gitOnly {
		return PlatformResult{
			Status:   "skipped",
			Provider: "none",
			Limitations: []string{
				"--git-only requested; collaboration platform lookup skipped",
			},
		}
	}
	provider := detectProviderHint(git)
	lim := []string{
		"collaboration platform adapter not implemented yet (T3 pending)",
		"returning Git-only graph with explicit platform status",
	}
	switch provider {
	case "origin":
		lim = append(lim,
			"T2: Origin has no Issues API — issue nodes/edges unsupported for this forge",
			"T2: commit→PR via origin pr search / mergeCommitShas available; mid-push commits unverified",
			"T2: PR commits/reviews/discussions surfaces available; live payload unverified (0 PRs on repo at research time)",
			"T2: stack parent available as structured relation; generic depends_on unsupported",
			"T2: prefer origin CLI --json; raw origin api may require CURSOR_API_KEY",
		)
	case "github":
		lim = append(lim,
			"remote looks like GitHub but this repository's authority is Origin (no-mirror); do not assume GitHub APIs",
		)
	default:
		lim = append(lim,
			"provider unknown; do not invent forge APIs until remote capabilities are verified",
		)
	}
	return PlatformResult{
		Status:      "unavailable",
		Provider:    provider,
		Limitations: lim,
	}
}

func detectProviderHint(git *GitCollection) string {
	if git == nil || git.RemoteURL == "" {
		return "unknown"
	}
	u := strings.ToLower(git.RemoteURL)
	switch {
	case strings.Contains(u, "origin.cursor.com"):
		return "origin"
	case strings.Contains(u, "github.com"):
		return "github"
	default:
		return "unknown"
	}
}
