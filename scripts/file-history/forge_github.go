package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	githubProvider   = "github"
	githubAPIDefault = "https://api.github.com"
	githubMaxCommits = 40 // cap commit→PR lookups; report truncation beyond this
	githubUserAgent  = "agent-cairn-file-history"
)

// Overridable in tests (httptest).
var (
	githubHTTPClient = &http.Client{Timeout: 30 * time.Second}
	githubAPIBase    = githubAPIDefault
	githubTokenEnv   = []string{"GITHUB_TOKEN", "GH_TOKEN"}
)

var (
	reCloseIssue = regexp.MustCompile(`(?i)\b(?:close[sd]?|fix(?:e[sd])?|resolve[sd]?)\s*:?\s+#(\d+)\b`)
	reHashRef    = regexp.MustCompile(`#(\d+)\b`)
)

type githubRepo struct {
	Owner string
	Name  string
}

type githubPR struct {
	Number  int    `json:"number"`
	Title   string `json:"title"`
	Body    string `json:"body"`
	State   string `json:"state"`
	HTMLURL string `json:"html_url"`
	Merged  bool   `json:"merged"`
}

type githubIssue struct {
	Number  int    `json:"number"`
	Title   string `json:"title"`
	Body    string `json:"body"`
	State   string `json:"state"`
	HTMLURL string `json:"html_url"`
	// PullRequest is non-nil when the "issue" is actually a PR.
	PullRequest *struct{} `json:"pull_request,omitempty"`
}

type githubCommitRef struct {
	SHA string `json:"sha"`
}

type githubClient struct {
	base   string
	token  string
	client *http.Client
	owner  string
	repo   string
}

type githubCollectState struct {
	nodes       map[string]Node
	edges       map[string]Edge
	limitations []string
	unresolved  []string
	truncated   bool
	authFailed  bool
	hadSuccess  bool
	hadError    bool
}

func collectGitHubPlatform(git *GitCollection, relationDepth int) PlatformResult {
	ownerRepo, ok := parseGitHubOwnerRepo(git.RemoteURL)
	if !ok {
		return PlatformResult{
			Status:   "unavailable",
			Provider: githubProvider,
			Limitations: []string{
				"could not parse GitHub owner/repo from remote URL",
				"remote=" + sanitizeRemoteURL(git.RemoteURL),
			},
		}
	}

	token := githubTokenFromEnv()
	gc := &githubClient{
		base:   strings.TrimRight(githubAPIBase, "/"),
		token:  token,
		client: githubHTTPClient,
		owner:  ownerRepo.Owner,
		repo:   ownerRepo.Name,
	}

	st := &githubCollectState{
		nodes: map[string]Node{},
		edges: map[string]Edge{},
	}
	if token == "" {
		st.limitations = append(st.limitations,
			"no GITHUB_TOKEN/GH_TOKEN set; using unauthenticated GitHub API (lower rate limits)",
		)
	}

	shas := uniqueCommitSHAs(git)
	if len(shas) > githubMaxCommits {
		st.truncated = true
		st.limitations = append(st.limitations,
			fmt.Sprintf("commit→PR lookup truncated to first %d of %d file-touching commits", githubMaxCommits, len(shas)),
		)
		shas = shas[:githubMaxCommits]
	}

	prNumbers := map[int]struct{}{}
	for _, sha := range shas {
		prs, err := gc.listCommitPRs(sha)
		if err != nil {
			st.noteErr(err)
			if st.authFailed {
				break
			}
			continue
		}
		st.hadSuccess = true
		for _, pr := range prs {
			prNumbers[pr.Number] = struct{}{}
		}
	}
	if st.authFailed {
		return PlatformResult{
			Status:      "unavailable",
			Provider:    githubProvider,
			Limitations: uniqueStrings(append(st.limitations, "GitHub authentication failed; Git-only result retained")),
		}
	}

	// Seed queue with discovered PRs at depth 0; expand issue/PR refs up to relationDepth.
	type item struct {
		kind   string // "pr" | "issue"
		number int
		depth  int
	}
	seenPR := map[int]struct{}{}
	seenIssue := map[int]struct{}{}
	var queue []item
	for n := range prNumbers {
		queue = append(queue, item{kind: "pr", number: n, depth: 0})
	}
	sort.Slice(queue, func(i, j int) bool { return queue[i].number < queue[j].number })

	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		switch cur.kind {
		case "pr":
			if _, ok := seenPR[cur.number]; ok {
				continue
			}
			seenPR[cur.number] = struct{}{}
			pr, err := gc.getPullRequest(cur.number)
			if err != nil {
				st.noteErr(err)
				st.unresolved = append(st.unresolved, fmt.Sprintf("pull_request:github:%d", cur.number))
				continue
			}
			st.hadSuccess = true
			st.addPRNode(pr)
			commits, truncated, err := gc.listPRCommits(cur.number)
			if err != nil {
				st.noteErr(err)
			} else {
				if truncated {
					st.truncated = true
					st.limitations = append(st.limitations,
						fmt.Sprintf("PR #%d commit list truncated by GitHub pagination/cap", cur.number),
					)
				}
				for _, c := range commits {
					st.addContainsCommit(pr, c.SHA)
				}
			}
			closeNums, refNums := parseGitHubRefs(pr.Title + "\n" + pr.Body)
			for _, n := range closeNums {
				st.addCloses(pr, n)
				if cur.depth < relationDepth {
					if _, ok := seenIssue[n]; !ok {
						queue = append(queue, item{kind: "issue", number: n, depth: cur.depth + 1})
					}
				}
			}
			for _, n := range refNums {
				st.addReferences(platformNodeID(NodePullRequest, githubProvider, strconv.Itoa(pr.Number)), "pull_request", pr.Number, n, "body_heuristic")
				if cur.depth < relationDepth {
					if _, ok := seenIssue[n]; !ok {
						queue = append(queue, item{kind: "issue", number: n, depth: cur.depth + 1})
					}
				}
			}

		case "issue":
			if _, ok := seenIssue[cur.number]; ok {
				continue
			}
			seenIssue[cur.number] = struct{}{}
			iss, err := gc.getIssue(cur.number)
			if err != nil {
				st.noteErr(err)
				st.unresolved = append(st.unresolved, fmt.Sprintf("issue:github:%d", cur.number))
				continue
			}
			st.hadSuccess = true
			if iss.PullRequest != nil {
				// Referenced number is a PR, not an Issue — drop any issue placeholder.
				st.dropIssuePlaceholder(iss.Number)
				st.limitations = append(st.limitations,
					fmt.Sprintf("#%d resolves to a pull request, not an issue", iss.Number),
				)
				if _, ok := seenPR[iss.Number]; !ok && cur.depth <= relationDepth {
					queue = append(queue, item{kind: "pr", number: iss.Number, depth: cur.depth})
				}
				continue
			}
			st.addIssueNode(iss)
			if cur.depth >= relationDepth {
				continue
			}
			_, refNums := parseGitHubRefs(iss.Title + "\n" + iss.Body)
			for _, n := range refNums {
				st.addReferences(platformNodeID(NodeIssue, githubProvider, strconv.Itoa(iss.Number)), "issue", iss.Number, n, "body_heuristic")
				if _, ok := seenIssue[n]; !ok {
					queue = append(queue, item{kind: "issue", number: n, depth: cur.depth + 1})
				}
			}
		}
	}

	status := "ok"
	switch {
	case st.authFailed:
		status = "unavailable"
	case !st.hadSuccess && st.hadError:
		status = "unavailable"
	case st.hadError || st.truncated || len(st.unresolved) > 0:
		status = "partial"
	case len(seenPR) == 0:
		status = "ok"
		st.limitations = append(st.limitations,
			"GitHub adapter ran; no pull requests associated with collected commits",
		)
	}

	nodes := make([]Node, 0, len(st.nodes))
	for _, n := range st.nodes {
		nodes = append(nodes, n)
	}
	sort.Slice(nodes, func(i, j int) bool {
		if nodes[i].Kind != nodes[j].Kind {
			return nodes[i].Kind < nodes[j].Kind
		}
		return nodes[i].ID < nodes[j].ID
	})
	edges := make([]Edge, 0, len(st.edges))
	for _, e := range st.edges {
		edges = append(edges, e)
	}
	sort.Slice(edges, func(i, j int) bool {
		if edges[i].Kind != edges[j].Kind {
			return edges[i].Kind < edges[j].Kind
		}
		if edges[i].From != edges[j].From {
			return edges[i].From < edges[j].From
		}
		return edges[i].To < edges[j].To
	})

	prCount, issueCount := 0, 0
	for _, n := range nodes {
		switch n.Kind {
		case NodePullRequest:
			prCount++
		case NodeIssue:
			issueCount++
		}
	}

	return PlatformResult{
		Status:         status,
		Provider:       githubProvider,
		Limitations:    uniqueStrings(st.limitations),
		UnresolvedRefs: uniqueStrings(st.unresolved),
		Nodes:          nodes,
		Edges:          edges,
		PullRequests:   prCount,
		Issues:         issueCount,
	}
}

func (st *githubCollectState) noteErr(err error) {
	st.hadError = true
	msg := err.Error()
	if strings.Contains(msg, "status 401") || strings.Contains(msg, "status 403") {
		st.authFailed = true
		st.limitations = append(st.limitations, "GitHub API auth/permission failure: "+msg)
		return
	}
	st.limitations = append(st.limitations, "GitHub API error: "+msg)
}

func (st *githubCollectState) addPRNode(pr githubPR) {
	id := platformNodeID(NodePullRequest, githubProvider, strconv.Itoa(pr.Number))
	st.nodes[id] = Node{
		ID:       id,
		Kind:     NodePullRequest,
		SourceID: strconv.Itoa(pr.Number),
		Data: map[string]any{
			"provider": githubProvider,
			"number":   pr.Number,
			"title":    pr.Title,
			"state":    pr.State,
			"merged":   pr.Merged,
			"url":      pr.HTMLURL,
		},
	}
}

func (st *githubCollectState) addIssueNode(iss githubIssue) {
	id := platformNodeID(NodeIssue, githubProvider, strconv.Itoa(iss.Number))
	st.nodes[id] = Node{
		ID:       id,
		Kind:     NodeIssue,
		SourceID: strconv.Itoa(iss.Number),
		Data: map[string]any{
			"provider": githubProvider,
			"number":   iss.Number,
			"title":    iss.Title,
			"state":    iss.State,
			"url":      iss.HTMLURL,
		},
	}
}

func (st *githubCollectState) dropIssuePlaceholder(number int) {
	id := platformNodeID(NodeIssue, githubProvider, strconv.Itoa(number))
	delete(st.nodes, id)
	for eid, e := range st.edges {
		if e.To == id || e.From == id {
			delete(st.edges, eid)
		}
	}
}

func (st *githubCollectState) addContainsCommit(pr githubPR, sha string) {
	if sha == "" {
		return
	}
	prID := platformNodeID(NodePullRequest, githubProvider, strconv.Itoa(pr.Number))
	commitID := nodeID(NodeCommit, sha)
	// Ensure commit node exists even if not in Git collection (PR-only SHA).
	if _, ok := st.nodes[commitID]; !ok {
		st.nodes[commitID] = Node{
			ID:       commitID,
			Kind:     NodeCommit,
			SourceID: sha,
			Data: map[string]any{
				"sha":           sha,
				"from_platform": true,
				"platform_note": "commit listed on PR; may be outside file-touching Git collection",
			},
		}
	}
	eid := edgeID(EdgeContainsCommit, prID, commitID)
	st.edges[eid] = Edge{
		ID:   eid,
		Kind: EdgeContainsCommit,
		From: prID,
		To:   commitID,
		Evidence: []Evidence{{
			SourceSystem: githubProvider,
			SourceRecord: fmt.Sprintf("pulls/%d/commits", pr.Number),
			SourceField:  "commits",
			URL:          pr.HTMLURL,
			Identifier:   sha,
		}},
	}
}

func (st *githubCollectState) addCloses(pr githubPR, issueNum int) {
	prID := platformNodeID(NodePullRequest, githubProvider, strconv.Itoa(pr.Number))
	issueID := platformNodeID(NodeIssue, githubProvider, strconv.Itoa(issueNum))
	if _, ok := st.nodes[issueID]; !ok {
		// Placeholder until/unless fetched; still record the typed edge.
		st.nodes[issueID] = Node{
			ID:       issueID,
			Kind:     NodeIssue,
			SourceID: strconv.Itoa(issueNum),
			Data: map[string]any{
				"provider":      githubProvider,
				"number":        issueNum,
				"placeholder":   true,
				"platform_note": "referenced by closing keyword; details may load via relation-depth",
			},
		}
	}
	eid := edgeID(EdgeCloses, prID, issueID)
	st.edges[eid] = Edge{
		ID:   eid,
		Kind: EdgeCloses,
		From: prID,
		To:   issueID,
		Evidence: []Evidence{{
			SourceSystem: githubProvider,
			SourceRecord: fmt.Sprintf("pulls/%d", pr.Number),
			SourceField:  "body_closing_keyword",
			URL:          pr.HTMLURL,
			Identifier:   fmt.Sprintf("#%d", issueNum),
		}},
	}
}

func (st *githubCollectState) addReferences(fromID, fromKind string, fromNum, toIssue int, field string) {
	toID := platformNodeID(NodeIssue, githubProvider, strconv.Itoa(toIssue))
	if _, ok := st.nodes[toID]; !ok {
		st.nodes[toID] = Node{
			ID:       toID,
			Kind:     NodeIssue,
			SourceID: strconv.Itoa(toIssue),
			Data: map[string]any{
				"provider":      githubProvider,
				"number":        toIssue,
				"placeholder":   true,
				"platform_note": "textual reference; not forge-authoritative relationship",
			},
		}
	}
	eid := edgeID(EdgeReferences, fromID, toID)
	st.edges[eid] = Edge{
		ID:   eid,
		Kind: EdgeReferences,
		From: fromID,
		To:   toID,
		Evidence: []Evidence{{
			SourceSystem: githubProvider,
			SourceRecord: fmt.Sprintf("%s/%d", fromKind, fromNum),
			SourceField:  field,
			Identifier:   fmt.Sprintf("#%d", toIssue),
		}},
	}
}

func githubTokenFromEnv() string {
	for _, k := range githubTokenEnv {
		if v := strings.TrimSpace(os.Getenv(k)); v != "" {
			return v
		}
	}
	return ""
}

func uniqueCommitSHAs(git *GitCollection) []string {
	seen := map[string]struct{}{}
	var out []string
	for _, c := range git.Commits {
		sha := strings.TrimSpace(c.SHA)
		if sha == "" {
			continue
		}
		if _, ok := seen[sha]; ok {
			continue
		}
		seen[sha] = struct{}{}
		out = append(out, sha)
	}
	return out
}

// parseGitHubOwnerRepo extracts owner/name from common GitHub remote URL forms.
func parseGitHubOwnerRepo(remote string) (githubRepo, bool) {
	raw := strings.TrimSpace(remote)
	if raw == "" {
		return githubRepo{}, false
	}
	cleaned := sanitizeRemoteURL(raw)

	// scp-like: git@github.com:owner/repo.git
	if strings.HasPrefix(cleaned, "git@") || (!strings.Contains(cleaned, "://") && strings.Contains(cleaned, ":")) {
		hostPath := cleaned
		if at := strings.Index(cleaned, "@"); at >= 0 {
			hostPath = cleaned[at+1:]
		}
		hostPath = strings.Replace(hostPath, ":", "/", 1)
		cleaned = "https://" + hostPath
	}

	u, err := url.Parse(cleaned)
	if err != nil {
		return githubRepo{}, false
	}
	host := strings.ToLower(u.Host)
	if host != "github.com" && !strings.HasSuffix(host, ".github.com") {
		// Also accept api-less hosts that contain github.com already handled by detect.
		if !strings.Contains(strings.ToLower(cleaned), "github.com") {
			return githubRepo{}, false
		}
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(parts) < 2 {
		return githubRepo{}, false
	}
	owner := parts[0]
	name := strings.TrimSuffix(parts[1], ".git")
	if owner == "" || name == "" {
		return githubRepo{}, false
	}
	return githubRepo{Owner: owner, Name: name}, true
}

// parseGitHubRefs extracts closing-keyword issue numbers and other #N heuristic refs.
// Closing numbers are excluded from the heuristic set.
func parseGitHubRefs(text string) (closes []int, refs []int) {
	closeSet := map[int]struct{}{}
	for _, m := range reCloseIssue.FindAllStringSubmatch(text, -1) {
		if len(m) < 2 {
			continue
		}
		n, err := strconv.Atoi(m[1])
		if err != nil || n <= 0 {
			continue
		}
		closeSet[n] = struct{}{}
	}
	refSet := map[int]struct{}{}
	for _, m := range reHashRef.FindAllStringSubmatch(text, -1) {
		if len(m) < 2 {
			continue
		}
		n, err := strconv.Atoi(m[1])
		if err != nil || n <= 0 {
			continue
		}
		if _, ok := closeSet[n]; ok {
			continue
		}
		refSet[n] = struct{}{}
	}
	closes = sortedInts(closeSet)
	refs = sortedInts(refSet)
	return closes, refs
}

func sortedInts(set map[int]struct{}) []int {
	out := make([]int, 0, len(set))
	for n := range set {
		out = append(out, n)
	}
	sort.Ints(out)
	return out
}

func (gc *githubClient) listCommitPRs(sha string) ([]githubPR, error) {
	path := fmt.Sprintf("/repos/%s/%s/commits/%s/pulls", gc.owner, gc.repo, url.PathEscape(sha))
	var prs []githubPR
	truncated, err := gc.getJSON(path, &prs)
	if err != nil {
		return nil, err
	}
	_ = truncated // single-page for commit pulls; rare to exceed one page for file history
	return prs, nil
}

func (gc *githubClient) getPullRequest(number int) (githubPR, error) {
	path := fmt.Sprintf("/repos/%s/%s/pulls/%d", gc.owner, gc.repo, number)
	var pr githubPR
	_, err := gc.getJSON(path, &pr)
	return pr, err
}

func (gc *githubClient) getIssue(number int) (githubIssue, error) {
	path := fmt.Sprintf("/repos/%s/%s/issues/%d", gc.owner, gc.repo, number)
	var iss githubIssue
	_, err := gc.getJSON(path, &iss)
	return iss, err
}

func (gc *githubClient) listPRCommits(number int) ([]githubCommitRef, bool, error) {
	path := fmt.Sprintf("/repos/%s/%s/pulls/%d/commits?per_page=100", gc.owner, gc.repo, number)
	var commits []githubCommitRef
	truncated, err := gc.getJSON(path, &commits)
	if err != nil {
		return nil, false, err
	}
	// GitHub documents at most 250 commits via this API; one page of 100 is a soft cap here.
	if len(commits) >= 100 {
		truncated = true
	}
	return commits, truncated, nil
}

func (gc *githubClient) getJSON(path string, dest any) (truncated bool, err error) {
	reqURL := gc.base + path
	req, err := http.NewRequest(http.MethodGet, reqURL, nil)
	if err != nil {
		return false, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	req.Header.Set("User-Agent", githubUserAgent)
	if gc.token != "" {
		req.Header.Set("Authorization", "Bearer "+gc.token)
	}

	resp, err := gc.client.Do(req)
	if err != nil {
		return false, err
	}
	defer func() { _ = resp.Body.Close() }()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return false, err
	}
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return false, fmt.Errorf("status %d for %s", resp.StatusCode, redactGitHubURL(reqURL))
	}
	if resp.StatusCode == http.StatusNotFound {
		return false, fmt.Errorf("status 404 for %s", redactGitHubURL(reqURL))
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return false, fmt.Errorf("status %d for %s", resp.StatusCode, redactGitHubURL(reqURL))
	}
	if link := resp.Header.Get("Link"); strings.Contains(link, `rel="next"`) {
		truncated = true
	}
	if len(body) == 0 || string(body) == "null" {
		return truncated, nil
	}
	if err := json.Unmarshal(body, dest); err != nil {
		return truncated, fmt.Errorf("decode %s: %w", redactGitHubURL(reqURL), err)
	}
	return truncated, nil
}

func redactGitHubURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return "<url>"
	}
	u.User = nil
	u.RawQuery = ""
	u.Fragment = ""
	return u.String()
}
