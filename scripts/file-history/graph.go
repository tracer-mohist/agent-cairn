package main

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

// BuildReport normalizes Git and platform collections into the public Report contract.
func BuildReport(git *GitCollection, platform PlatformResult, queriedInput string) Report {
	nodes := map[string]Node{}
	edges := map[string]Edge{}

	addNode := func(n Node) {
		if _, ok := nodes[n.ID]; !ok {
			nodes[n.ID] = n
		}
	}
	addEdge := func(e Edge) {
		if existing, ok := edges[e.ID]; ok {
			existing.Evidence = mergeEvidence(existing.Evidence, e.Evidence)
			edges[e.ID] = existing
			return
		}
		edges[e.ID] = e
	}

	fileID := nodeID(NodeFile, git.QueriedRelPath)
	addNode(Node{
		ID:       fileID,
		Kind:     NodeFile,
		SourceID: git.QueriedRelPath,
		Data: map[string]any{
			"path":             git.QueriedRelPath,
			"historical_paths": append([]string(nil), git.HistoricalPaths...),
		},
	})
	for _, p := range git.HistoricalPaths {
		if p == git.QueriedRelPath {
			continue
		}
		id := nodeID(NodeFile, p)
		addNode(Node{
			ID:       id,
			Kind:     NodeFile,
			SourceID: p,
			Data: map[string]any{
				"path": p,
			},
		})
	}

	for _, c := range git.Commits {
		cid := nodeID(NodeCommit, c.SHA)
		addNode(Node{
			ID:       cid,
			Kind:     NodeCommit,
			SourceID: c.SHA,
			Data: map[string]any{
				"sha":             c.SHA,
				"parents":         append([]string(nil), c.Parents...),
				"is_merge":        c.IsMerge,
				"author_name":     c.AuthorName,
				"author_email":    c.AuthorEmail,
				"author_time":     formatTime(c.AuthorTime),
				"committer_name":  c.CommitterName,
				"committer_email": c.CommitterEmail,
				"committer_time":  formatTime(c.CommitterTime),
				"subject":         c.Subject,
			},
		})

		for _, p := range c.Parents {
			pid := nodeID(NodeCommit, p)
			// Parent commits may not themselves modify the file; still record ancestry
			// when parent SHAs are known from the touching commit.
			if _, ok := nodes[pid]; !ok {
				addNode(Node{
					ID:       pid,
					Kind:     NodeCommit,
					SourceID: p,
					Data: map[string]any{
						"sha":           p,
						"ancestry_only": true,
						"note":          "parent referenced by a file-touching commit; may not modify the queried path",
					},
				})
			}
			addEdge(Edge{
				ID:   edgeID(EdgeParentOf, pid, cid),
				Kind: EdgeParentOf,
				From: pid,
				To:   cid,
				Evidence: []Evidence{{
					SourceSystem: "git",
					SourceRecord: c.SHA,
					SourceField:  "parents",
					Identifier:   p,
				}},
			})
		}

		for _, ch := range c.Changes {
			switch ch.Status {
			case "R", "C":
				oldID := nodeID(NodeFile, ch.OldPath)
				newID := nodeID(NodeFile, ch.Path)
				addNode(Node{ID: oldID, Kind: NodeFile, SourceID: ch.OldPath, Data: map[string]any{"path": ch.OldPath}})
				addNode(Node{ID: newID, Kind: NodeFile, SourceID: ch.Path, Data: map[string]any{"path": ch.Path}})
				addEdge(Edge{
					ID:   edgeID(EdgeRenamesTo, oldID, newID) + ":" + c.SHA,
					Kind: EdgeRenamesTo,
					From: oldID,
					To:   newID,
					Evidence: []Evidence{{
						SourceSystem: "git",
						SourceRecord: c.SHA,
						SourceField:  "name-status",
						Identifier:   fmt.Sprintf("%s%d %s -> %s", ch.Status, ch.Similarity, ch.OldPath, ch.Path),
					}},
				})
				// The commit modifies the resulting path (and historically the old path).
				addEdge(modifiesEdge(cid, newID, c.SHA, ch))
				addEdge(modifiesEdge(cid, oldID, c.SHA, ch))
			default:
				path := ch.Path
				if path == "" {
					continue
				}
				fid := nodeID(NodeFile, path)
				addNode(Node{ID: fid, Kind: NodeFile, SourceID: path, Data: map[string]any{"path": path}})
				addEdge(modifiesEdge(cid, fid, c.SHA, ch))
			}
		}
	}

	for _, n := range platform.Nodes {
		addNode(n)
	}
	for _, e := range platform.Edges {
		addEdge(e)
	}

	limitations := append([]string(nil), git.Limitations...)
	limitations = append(limitations, platform.Limitations...)
	unresolved := append([]string(nil), platform.UnresolvedRefs...)

	gitStatus := git.Status
	if gitStatus == "" {
		gitStatus = "complete"
	}

	rep := Report{
		SchemaVersion: SchemaVersion,
		QueriedFile:   queriedInput,
		Repository: RepositoryInfo{
			Root:      git.RepoRoot,
			RemoteURL: git.RemoteURL,
			Head:      git.Head,
			HeadSHA:   git.HeadSHA,
		},
		Completeness: Completeness{
			GitStatus:      gitStatus,
			PlatformStatus: platform.Status,
			Limitations:    uniqueStrings(limitations),
			UnresolvedRefs: uniqueStrings(unresolved),
		},
		Summary: ReportSummary{
			// File-touching commits from the collector (excludes ancestry-only placeholders).
			CommitCount:       len(git.Commits),
			PullRequestCount:  maxInt(platform.PullRequests, countKind(nodes, NodePullRequest)),
			IssueCount:        maxInt(platform.Issues, countKind(nodes, NodeIssue)),
			HistoricalPaths:   append([]string(nil), git.HistoricalPaths...),
			BranchesMentioned: append([]string(nil), git.Branches...),
			TagsMentioned:     append([]string(nil), git.Tags...),
		},
		Nodes: sortedNodes(nodes),
		Edges: sortedEdges(edges),
	}
	return rep
}

func modifiesEdge(commitID, fileID, sha string, ch FileChange) Edge {
	return Edge{
		ID:   edgeID(EdgeModifies, commitID, fileID),
		Kind: EdgeModifies,
		From: commitID,
		To:   fileID,
		Evidence: []Evidence{{
			SourceSystem: "git",
			SourceRecord: sha,
			SourceField:  "name-status",
			Identifier:   ch.Status + " " + ch.Path,
		}},
	}
}

func nodeID(kind NodeKind, sourceID string) string {
	return string(kind) + ":" + sourceID
}

func edgeID(kind EdgeKind, from, to string) string {
	return string(kind) + ":" + from + "->" + to
}

func formatTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}

func mergeEvidence(a, b []Evidence) []Evidence {
	seen := map[string]struct{}{}
	var out []Evidence
	key := func(e Evidence) string {
		return e.SourceSystem + "|" + e.SourceRecord + "|" + e.SourceField + "|" + e.Identifier + "|" + e.URL
	}
	for _, e := range a {
		k := key(e)
		if _, ok := seen[k]; ok {
			continue
		}
		seen[k] = struct{}{}
		out = append(out, e)
	}
	for _, e := range b {
		k := key(e)
		if _, ok := seen[k]; ok {
			continue
		}
		seen[k] = struct{}{}
		out = append(out, e)
	}
	return out
}

func sortedNodes(m map[string]Node) []Node {
	out := make([]Node, 0, len(m))
	for _, n := range m {
		out = append(out, n)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Kind != out[j].Kind {
			return out[i].Kind < out[j].Kind
		}
		return out[i].ID < out[j].ID
	})
	return out
}

func sortedEdges(m map[string]Edge) []Edge {
	out := make([]Edge, 0, len(m))
	for _, e := range m {
		out = append(out, e)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Kind != out[j].Kind {
			return out[i].Kind < out[j].Kind
		}
		if out[i].From != out[j].From {
			return out[i].From < out[j].From
		}
		return out[i].To < out[j].To
	})
	return out
}

func countKind(nodes map[string]Node, kind NodeKind) int {
	n := 0
	for _, node := range nodes {
		if node.Kind == kind {
			// Skip ancestry-only placeholder commits in the summary count of
			// file-touching commits? Spec wants commit identifiers collected;
			// summary commit_count should reflect file-related commits primarily.
			if kind == NodeCommit {
				if v, ok := node.Data["ancestry_only"].(bool); ok && v {
					continue
				}
			}
			n++
		}
	}
	return n
}

func uniqueStrings(in []string) []string {
	seen := map[string]struct{}{}
	var out []string
	for _, s := range in {
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}
		if _, ok := seen[s]; ok {
			continue
		}
		seen[s] = struct{}{}
		out = append(out, s)
	}
	sort.Strings(out)
	return out
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// WalkRelated performs bounded traversal with visited-set cycle protection.
// Used by tests and future relation expansion; depth 0 returns only start.
func WalkRelated(edges []Edge, start string, depth int) []string {
	if depth < 0 {
		return nil
	}
	visited := map[string]struct{}{start: {}}
	type item struct {
		id    string
		depth int
	}
	queue := []item{{start, 0}}
	var order []string
	adj := map[string][]string{}
	for _, e := range edges {
		adj[e.From] = append(adj[e.From], e.To)
		adj[e.To] = append(adj[e.To], e.From)
	}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		order = append(order, cur.id)
		if cur.depth >= depth {
			continue
		}
		for _, next := range adj[cur.id] {
			if _, ok := visited[next]; ok {
				continue
			}
			visited[next] = struct{}{}
			queue = append(queue, item{next, cur.depth + 1})
		}
	}
	return order
}
