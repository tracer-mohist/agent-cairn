package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestParseGitHubOwnerRepo(t *testing.T) {
	cases := []struct {
		in          string
		owner, name string
		ok          bool
	}{
		{"https://github.com/tracer-mohist/agent-cairn.git", "tracer-mohist", "agent-cairn", true},
		{"https://github.com/tracer-mohist/agent-cairn", "tracer-mohist", "agent-cairn", true},
		{"git@github.com:tracer-mohist/agent-cairn.git", "tracer-mohist", "agent-cairn", true},
		{"https://x-access-token:secret@github.com/tracer-mohist/agent-cairn.git", "tracer-mohist", "agent-cairn", true},
		{"ssh://git@github.com/tracer-mohist/agent-cairn.git", "tracer-mohist", "agent-cairn", true},
		{"https://origin.cursor.com/git/sha-dow/agent-cairn.git", "", "", false},
		{"", "", "", false},
	}
	for _, tc := range cases {
		got, ok := parseGitHubOwnerRepo(tc.in)
		if ok != tc.ok {
			t.Fatalf("%q ok=%v want %v", tc.in, ok, tc.ok)
		}
		if !tc.ok {
			continue
		}
		if got.Owner != tc.owner || got.Name != tc.name {
			t.Fatalf("%q => %s/%s want %s/%s", tc.in, got.Owner, got.Name, tc.owner, tc.name)
		}
	}
}

func TestSanitizeRemoteURLStripsUserinfo(t *testing.T) {
	got := sanitizeRemoteURL("https://x-access-token:ghs_secret@github.com/o/r.git")
	if strings.Contains(got, "ghs_secret") || strings.Contains(got, "x-access-token") {
		t.Fatalf("credentials leaked: %s", got)
	}
	if !strings.Contains(got, "github.com/o/r.git") {
		t.Fatalf("unexpected sanitize: %s", got)
	}
}

func TestParseGitHubRefsClosesVsHeuristic(t *testing.T) {
	closes, refs := parseGitHubRefs("Fixes #12 and mentions #99.\nAlso close: #7")
	if len(closes) != 2 || closes[0] != 7 || closes[1] != 12 {
		t.Fatalf("closes=%v", closes)
	}
	if len(refs) != 1 || refs[0] != 99 {
		t.Fatalf("refs=%v", refs)
	}
}

func TestGitHubAdapterAssociatesPRIssueAndCommits(t *testing.T) {
	mux := http.NewServeMux()
	sha := "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"

	mux.HandleFunc("/repos/acme/demo/commits/"+sha+"/pulls", func(w http.ResponseWriter, r *http.Request) {
		assertGitHubHeaders(t, r)
		_ = json.NewEncoder(w).Encode([]map[string]any{
			{"number": 3, "title": "seed"},
		})
	})
	mux.HandleFunc("/repos/acme/demo/pulls/3", func(w http.ResponseWriter, r *http.Request) {
		assertGitHubHeaders(t, r)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"number":   3,
			"title":    "Add feature",
			"body":     "Fixes #9\nSee also #11",
			"state":    "closed",
			"html_url": "https://github.com/acme/demo/pull/3",
			"merged":   true,
		})
	})
	mux.HandleFunc("/repos/acme/demo/pulls/3/commits", func(w http.ResponseWriter, r *http.Request) {
		assertGitHubHeaders(t, r)
		_ = json.NewEncoder(w).Encode([]map[string]any{
			{"sha": sha},
			{"sha": "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"},
		})
	})
	mux.HandleFunc("/repos/acme/demo/issues/9", func(w http.ResponseWriter, r *http.Request) {
		assertGitHubHeaders(t, r)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"number":   9,
			"title":    "Bug",
			"body":     "Related to #11",
			"state":    "closed",
			"html_url": "https://github.com/acme/demo/issues/9",
		})
	})
	mux.HandleFunc("/repos/acme/demo/issues/11", func(w http.ResponseWriter, r *http.Request) {
		assertGitHubHeaders(t, r)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"number":   11,
			"title":    "Follow-up",
			"body":     "",
			"state":    "open",
			"html_url": "https://github.com/acme/demo/issues/11",
		})
	})

	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	prevBase, prevClient := githubAPIBase, githubHTTPClient
	githubAPIBase = srv.URL
	githubHTTPClient = srv.Client()
	t.Cleanup(func() {
		githubAPIBase = prevBase
		githubHTTPClient = prevClient
	})

	git := &GitCollection{
		RemoteURL: "https://github.com/acme/demo.git",
		Commits:   []CommitRecord{{SHA: sha, Subject: "work"}},
	}
	got := CollectPlatformHistory(git, false, 1)
	if got.Provider != "github" {
		t.Fatalf("provider=%s", got.Provider)
	}
	if got.Status != "ok" && got.Status != "partial" {
		t.Fatalf("status=%s limitations=%v", got.Status, got.Limitations)
	}
	if got.PullRequests != 1 {
		t.Fatalf("prs=%d", got.PullRequests)
	}
	if got.Issues < 2 {
		t.Fatalf("issues=%d nodes=%v", got.Issues, nodeIDs(got.Nodes))
	}

	var hasContains, hasCloses, hasRefs bool
	for _, e := range got.Edges {
		switch e.Kind {
		case EdgeContainsCommit:
			if e.From == "pull_request:github:3" && strings.HasPrefix(e.To, "commit:") {
				hasContains = true
			}
		case EdgeCloses:
			if e.From == "pull_request:github:3" && e.To == "issue:github:9" {
				hasCloses = true
				if len(e.Evidence) == 0 || e.Evidence[0].SourceField != "body_closing_keyword" {
					t.Fatalf("closes evidence=%v", e.Evidence)
				}
			}
		case EdgeReferences:
			if e.To == "issue:github:11" {
				hasRefs = true
				if len(e.Evidence) == 0 || e.Evidence[0].SourceField != "body_heuristic" {
					t.Fatalf("refs evidence=%v", e.Evidence)
				}
			}
		}
	}
	if !hasContains || !hasCloses || !hasRefs {
		t.Fatalf("edges missing contains=%v closes=%v refs=%v edges=%v", hasContains, hasCloses, hasRefs, got.Edges)
	}

	// Ensure graph merge keeps platform facts with Git-only commits.
	rep := BuildReport(git, got, "demo.txt")
	if rep.Summary.PullRequestCount < 1 || rep.Summary.IssueCount < 1 {
		t.Fatalf("report summary pr=%d issue=%d", rep.Summary.PullRequestCount, rep.Summary.IssueCount)
	}
	if rep.Completeness.PlatformStatus != got.Status {
		t.Fatalf("platform_status=%s", rep.Completeness.PlatformStatus)
	}
}

func TestGitHubAdapterAuthFailureUnavailable(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"message":"bad credentials"}`))
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	prevBase, prevClient := githubAPIBase, githubHTTPClient
	githubAPIBase = srv.URL
	githubHTTPClient = srv.Client()
	t.Cleanup(func() {
		githubAPIBase = prevBase
		githubHTTPClient = prevClient
	})

	git := &GitCollection{
		RemoteURL: "https://github.com/acme/demo.git",
		Commits:   []CommitRecord{{SHA: "cccccccccccccccccccccccccccccccccccccccc"}},
	}
	got := CollectPlatformHistory(git, false, 1)
	if got.Status != "unavailable" {
		t.Fatalf("status=%s want unavailable", got.Status)
	}
	joined := strings.Join(got.Limitations, "\n")
	if !strings.Contains(joined, "auth") && !strings.Contains(joined, "401") {
		t.Fatalf("expected auth limitation: %s", joined)
	}
	if len(got.Nodes) != 0 {
		t.Fatalf("must not invent nodes on auth failure: %v", got.Nodes)
	}
}

func TestGitHubAdapterNoLinkedPRsStillOK(t *testing.T) {
	mux := http.NewServeMux()
	sha := "dddddddddddddddddddddddddddddddddddddddd"
	mux.HandleFunc("/repos/acme/demo/commits/"+sha+"/pulls", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode([]any{})
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	prevBase, prevClient := githubAPIBase, githubHTTPClient
	githubAPIBase = srv.URL
	githubHTTPClient = srv.Client()
	t.Cleanup(func() {
		githubAPIBase = prevBase
		githubHTTPClient = prevClient
	})

	git := &GitCollection{
		RemoteURL: "https://github.com/acme/demo.git",
		Commits:   []CommitRecord{{SHA: sha}},
	}
	got := CollectPlatformHistory(git, false, 0)
	if got.Status != "ok" {
		t.Fatalf("status=%s limitations=%v", got.Status, got.Limitations)
	}
	if got.PullRequests != 0 {
		t.Fatalf("prs=%d", got.PullRequests)
	}
}

func TestOriginStubNoFakeSuccess(t *testing.T) {
	git := &GitCollection{RemoteURL: "https://origin.cursor.com/git/sha-dow/agent-cairn.git"}
	p := CollectPlatformHistory(git, false, 1)
	if p.Provider != "origin" || p.Status != "unavailable" {
		t.Fatalf("provider=%s status=%s", p.Provider, p.Status)
	}
	if len(p.Nodes) != 0 || len(p.Edges) != 0 {
		t.Fatal("Origin stub must not invent nodes/edges")
	}
	joined := strings.Join(p.Limitations, "\n")
	if !strings.Contains(joined, "UNVERIFIED") {
		t.Fatalf("expected UNVERIFIED notes: %s", joined)
	}
	if !strings.Contains(joined, "no Issues API") {
		t.Fatalf("expected Issues unsupported: %s", joined)
	}
}

func TestGitOnlyStillSkipped(t *testing.T) {
	git := &GitCollection{RemoteURL: "https://github.com/acme/demo.git"}
	p := CollectPlatformHistory(git, true, 1)
	if p.Status != "skipped" || p.Provider != "none" {
		t.Fatalf("status=%s provider=%s", p.Status, p.Provider)
	}
}

func assertGitHubHeaders(t *testing.T, r *http.Request) {
	t.Helper()
	if got := r.Header.Get("Accept"); !strings.Contains(got, "application/vnd.github") {
		t.Fatalf("Accept=%q", got)
	}
	if r.Header.Get("User-Agent") == "" {
		t.Fatal("missing User-Agent")
	}
}

func nodeIDs(nodes []Node) []string {
	out := make([]string, 0, len(nodes))
	for _, n := range nodes {
		out = append(out, n.ID)
	}
	return out
}
