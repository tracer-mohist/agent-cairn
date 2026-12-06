package main

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"
)

// RenderJSON writes the stable schema_version report as JSON.
func RenderJSON(w io.Writer, r Report) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	return enc.Encode(r)
}

// RenderText writes a human-readable report with the same facts as JSON.
func RenderText(w io.Writer, r Report) error {
	var b strings.Builder
	fmt.Fprintf(&b, "file-history schema_version=%s\n", r.SchemaVersion)
	fmt.Fprintf(&b, "queried_file: %s\n", r.QueriedFile)
	fmt.Fprintf(&b, "repository.root: %s\n", r.Repository.Root)
	if r.Repository.RemoteURL != "" {
		fmt.Fprintf(&b, "repository.remote_url: %s\n", r.Repository.RemoteURL)
	}
	if r.Repository.Head != "" || r.Repository.HeadSHA != "" {
		fmt.Fprintf(&b, "repository.head: %s (%s)\n", r.Repository.Head, r.Repository.HeadSHA)
	}
	fmt.Fprintf(&b, "completeness.git_status: %s\n", r.Completeness.GitStatus)
	fmt.Fprintf(&b, "completeness.platform_status: %s\n", r.Completeness.PlatformStatus)
	fmt.Fprintf(&b, "summary.commits: %d\n", r.Summary.CommitCount)
	fmt.Fprintf(&b, "summary.pull_requests: %d\n", r.Summary.PullRequestCount)
	fmt.Fprintf(&b, "summary.issues: %d\n", r.Summary.IssueCount)
	if len(r.Summary.HistoricalPaths) > 0 {
		fmt.Fprintf(&b, "summary.historical_paths:\n")
		for _, p := range r.Summary.HistoricalPaths {
			fmt.Fprintf(&b, "  - %s\n", p)
		}
	}
	if len(r.Summary.BranchesMentioned) > 0 {
		fmt.Fprintf(&b, "summary.branches: %s\n", strings.Join(r.Summary.BranchesMentioned, ", "))
	}
	if len(r.Summary.TagsMentioned) > 0 {
		fmt.Fprintf(&b, "summary.tags: %s\n", strings.Join(r.Summary.TagsMentioned, ", "))
	}

	fmt.Fprintf(&b, "\ncommits:\n")
	commitNodes := filterNodes(r.Nodes, NodeCommit)
	if len(commitNodes) == 0 {
		fmt.Fprintf(&b, "  (none)\n")
	}
	for _, n := range commitNodes {
		if v, ok := n.Data["ancestry_only"].(bool); ok && v {
			continue
		}
		sha, _ := n.Data["sha"].(string)
		subj, _ := n.Data["subject"].(string)
		when, _ := n.Data["committer_time"].(string)
		author, _ := n.Data["author_name"].(string)
		fmt.Fprintf(&b, "  - %s %s\n", shortSHA(sha), subj)
		fmt.Fprintf(&b, "      author=%s time=%s\n", author, when)
		if parents, ok := n.Data["parents"].([]string); ok && len(parents) > 0 {
			fmt.Fprintf(&b, "      parents=%s\n", strings.Join(shortSHAs(parents), ","))
		} else if parentsAny, ok := n.Data["parents"].([]any); ok && len(parentsAny) > 0 {
			ps := make([]string, 0, len(parentsAny))
			for _, p := range parentsAny {
				if s, ok := p.(string); ok {
					ps = append(ps, s)
				}
			}
			fmt.Fprintf(&b, "      parents=%s\n", strings.Join(shortSHAs(ps), ","))
		}
	}

	fmt.Fprintf(&b, "\nrelationships:\n")
	if len(r.Edges) == 0 {
		fmt.Fprintf(&b, "  (none)\n")
	}
	for _, e := range r.Edges {
		fmt.Fprintf(&b, "  - %s: %s -> %s\n", e.Kind, e.From, e.To)
		for _, ev := range e.Evidence {
			fmt.Fprintf(&b, "      evidence[%s] record=%s", ev.SourceSystem, ev.SourceRecord)
			if ev.SourceField != "" {
				fmt.Fprintf(&b, " field=%s", ev.SourceField)
			}
			if ev.Identifier != "" {
				fmt.Fprintf(&b, " id=%s", ev.Identifier)
			}
			fmt.Fprintf(&b, "\n")
		}
	}

	if len(r.Completeness.Limitations) > 0 {
		fmt.Fprintf(&b, "\nlimitations:\n")
		for _, lim := range r.Completeness.Limitations {
			fmt.Fprintf(&b, "  - %s\n", lim)
		}
	}
	if len(r.Completeness.UnresolvedRefs) > 0 {
		fmt.Fprintf(&b, "\nunresolved_refs:\n")
		for _, u := range r.Completeness.UnresolvedRefs {
			fmt.Fprintf(&b, "  - %s\n", u)
		}
	}

	_, err := io.WriteString(w, b.String())
	return err
}

func filterNodes(nodes []Node, kind NodeKind) []Node {
	var out []Node
	for _, n := range nodes {
		if n.Kind == kind {
			out = append(out, n)
		}
	}
	return out
}

func shortSHA(sha string) string {
	if len(sha) > 12 {
		return sha[:12]
	}
	return sha
}

func shortSHAs(shas []string) []string {
	out := make([]string, len(shas))
	for i, s := range shas {
		out[i] = shortSHA(s)
	}
	return out
}
