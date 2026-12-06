package main

import (
	"net/url"
	"strings"
)

// PlatformResult is the collaboration-platform adapter output.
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

// CollectPlatformHistory routes to a provider-specific adapter.
// --git-only skips platform lookup. GitHub uses the REST API (fakeable in tests).
// Origin remains a stub: Issues unsupported; PR surfaces UNVERIFIED — no fake success.
func CollectPlatformHistory(git *GitCollection, gitOnly bool, relationDepth int) PlatformResult {
	if gitOnly {
		return PlatformResult{
			Status:   "skipped",
			Provider: "none",
			Limitations: []string{
				"--git-only requested; collaboration platform lookup skipped",
			},
		}
	}
	if git == nil {
		return PlatformResult{
			Status:   "unavailable",
			Provider: "unknown",
			Limitations: []string{
				"no Git collection available; collaboration platform lookup skipped",
			},
		}
	}

	provider := detectProviderHint(git)
	switch provider {
	case "github":
		return collectGitHubPlatform(git, relationDepth)
	case "origin":
		return collectOriginPlatformStub(git)
	default:
		return PlatformResult{
			Status:   "unavailable",
			Provider: provider,
			Limitations: []string{
				"provider unknown; do not invent forge APIs until remote capabilities are verified",
				"returning Git-only graph with explicit platform status",
			},
		}
	}
}

func detectProviderHint(git *GitCollection) string {
	if git == nil || git.RemoteURL == "" {
		return "unknown"
	}
	u := strings.ToLower(sanitizeRemoteURL(git.RemoteURL))
	switch {
	case strings.Contains(u, "origin.cursor.com"):
		return "origin"
	case strings.Contains(u, "github.com"):
		return "github"
	default:
		return "unknown"
	}
}

// sanitizeRemoteURL strips userinfo so credentials never appear in reports.
func sanitizeRemoteURL(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if u, err := url.Parse(raw); err == nil && u.Scheme != "" && u.Host != "" {
		u.User = nil
		return u.String()
	}
	// git@host:path form — no embedded password typically; still strip userinfo-style prefixes.
	if at := strings.Index(raw, "@"); at >= 0 && !strings.Contains(raw[:at], "://") {
		// Keep host:path after user@ for scp-like URLs without rewriting to include tokens.
		return raw
	}
	// https://token:x-oauth-basic@host/... without successful url.Parse edge cases
	if i := strings.Index(raw, "://"); i >= 0 {
		rest := raw[i+3:]
		if at := strings.Index(rest, "@"); at >= 0 {
			return raw[:i+3] + rest[at+1:]
		}
	}
	return raw
}

func platformNodeID(kind NodeKind, provider, sourceID string) string {
	return string(kind) + ":" + provider + ":" + sourceID
}
