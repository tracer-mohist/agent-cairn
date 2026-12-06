// Package main implements the file-history development utility.
// Public graph and report contracts are frozen here for Git-only and
// later forge-backed milestones. This is repository engineering
// infrastructure, not part of the agents-workspace product binary.
package main

// SchemaVersion is the stable JSON report schema identifier.
const SchemaVersion = "1.0.0"

// NodeKind enumerates supported graph node kinds.
type NodeKind string

const (
	NodeFile        NodeKind = "file"
	NodeCommit      NodeKind = "commit"
	NodePullRequest NodeKind = "pull_request"
	NodeIssue       NodeKind = "issue"
)

// EdgeKind enumerates typed relationships. Kinds are not interchangeable.
type EdgeKind string

const (
	EdgeModifies       EdgeKind = "modifies"        // commit modifies file path
	EdgeParentOf       EdgeKind = "parent_of"       // commit ancestry (includes merges)
	EdgeRenamesTo      EdgeKind = "renames_to"      // file path rename
	EdgeContainsCommit EdgeKind = "contains_commit" // PR contains commit
	EdgeReferences     EdgeKind = "references"      // textual/platform reference
	EdgeDependsOn      EdgeKind = "depends_on"      // explicit dependency
	EdgeCloses         EdgeKind = "closes"          // closes/resolves relationship
)

// Evidence records why an edge exists without inventing causality.
type Evidence struct {
	SourceSystem string `json:"source_system"`
	SourceRecord string `json:"source_record"`
	SourceField  string `json:"source_field,omitempty"`
	URL          string `json:"url,omitempty"`
	Identifier   string `json:"identifier,omitempty"`
}

// Node is a stable graph entity.
type Node struct {
	ID       string         `json:"id"`
	Kind     NodeKind       `json:"kind"`
	SourceID string         `json:"source_id"`
	Data     map[string]any `json:"data,omitempty"`
}

// Edge is a typed relationship with preserved evidence.
type Edge struct {
	ID       string     `json:"id"`
	Kind     EdgeKind   `json:"kind"`
	From     string     `json:"from"`
	To       string     `json:"to"`
	Evidence []Evidence `json:"evidence"`
}

// RepositoryInfo identifies the local Git repository under analysis.
type RepositoryInfo struct {
	Root      string `json:"root"`
	RemoteURL string `json:"remote_url,omitempty"`
	Head      string `json:"head,omitempty"`
	HeadSHA   string `json:"head_sha,omitempty"`
}

// Completeness reports known gaps instead of silent inference.
type Completeness struct {
	GitStatus      string   `json:"git_status"`
	PlatformStatus string   `json:"platform_status"`
	Limitations    []string `json:"limitations,omitempty"`
	UnresolvedRefs []string `json:"unresolved_refs,omitempty"`
	Truncated      bool     `json:"truncated,omitempty"`
}

// ReportSummary holds aggregate facts shared by text and JSON output.
type ReportSummary struct {
	CommitCount       int      `json:"commit_count"`
	PullRequestCount  int      `json:"pull_request_count"`
	IssueCount        int      `json:"issue_count"`
	HistoricalPaths   []string `json:"historical_paths,omitempty"`
	BranchesMentioned []string `json:"branches_mentioned,omitempty"`
	TagsMentioned     []string `json:"tags_mentioned,omitempty"`
}

// Report is the stable top-level output contract for both text and JSON modes.
type Report struct {
	SchemaVersion string         `json:"schema_version"`
	QueriedFile   string         `json:"queried_file"`
	Repository    RepositoryInfo `json:"repository"`
	Completeness  Completeness   `json:"completeness"`
	Summary       ReportSummary  `json:"summary"`
	Nodes         []Node         `json:"nodes"`
	Edges         []Edge         `json:"edges"`
}
