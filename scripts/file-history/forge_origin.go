package main

// collectOriginPlatformStub reports Origin collaboration bounds without claiming success.
// T2 verified: Issues unsupported; commit→PR / PR commit lists are documented surfaces but
// live non-empty payloads were UNVERIFIED on the researched remote. Do not invent Issue
// nodes or fake ok/partial success from empty stubs.
func collectOriginPlatformStub(git *GitCollection) PlatformResult {
	_ = git
	return PlatformResult{
		Status:   "unavailable",
		Provider: "origin",
		Limitations: []string{
			"Origin forge adapter not implemented as a live collector in T3",
			"T2: Origin has no Issues API — issue nodes/edges unsupported for this forge",
			"T2 UNVERIFIED: non-empty PR commit/review/comment payloads (repo had 0 PRs at research)",
			"T2 UNVERIFIED: mid-push (non-version-head) commit→PR association",
			"T2 UNVERIFIED: structured outgoing refs beyond stack parent; do not invent closes/depends as forge truth",
			"T2: prefer origin CLI --json; raw origin api may require CURSOR_API_KEY",
			"returning Git-only graph with explicit platform status (no fake Origin success)",
		},
	}
}
