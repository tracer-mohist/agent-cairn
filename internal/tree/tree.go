package tree

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/tracer-mohist/agent-cairn/internal/fsx"
	"github.com/tracer-mohist/agent-cairn/internal/root"
	"github.com/tracer-mohist/agent-cairn/internal/schema"
)

type Node struct {
	Name      string `json:"name"`
	Path      string `json:"path"`
	Kind      string `json:"kind"`
	Children  []Node `json:"children,omitempty"`
	Truncated bool   `json:"truncated,omitempty"`
}

func Build(ws *root.Workspace, rel string, depth, limit int) (Node, error) {
	if depth <= 0 {
		depth = 3
	}
	if limit <= 0 {
		limit = 200
	}
	start := ws.Root
	if rel != "" && rel != "." {
		abs, clean, err := fsx.ResolveUnder(ws.Root, rel)
		if err != nil {
			return Node{}, err
		}
		start = abs
		rel = clean
	} else {
		rel = "."
	}
	counter := 0
	node, err := walk(ws.Root, start, rel, depth, limit, &counter)
	if err != nil {
		return Node{}, err
	}
	return node, nil
}

func walk(rootAbs, abs, rel string, depth, limit int, counter *int) (Node, error) {
	info, err := os.Lstat(abs)
	if err != nil {
		return Node{}, err
	}
	kind := "file"
	if info.IsDir() {
		kind = "dir"
	}
	if info.Mode()&os.ModeSymlink != 0 {
		kind = "symlink"
	}
	n := Node{Name: filepath.Base(abs), Path: rel, Kind: kind}
	if !info.IsDir() || depth == 0 {
		return n, nil
	}
	// Do not deep-dump projects by default beyond first level listing names.
	if isHeavyProjectPath(rel) && depth > 1 {
		depth = 1
	}
	entries, err := os.ReadDir(abs)
	if err != nil {
		return n, err
	}
	for _, e := range entries {
		if *counter >= limit {
			n.Truncated = true
			break
		}
		*counter++
		childAbs := filepath.Join(abs, e.Name())
		childRel := filepath.ToSlash(filepath.Join(rel, e.Name()))
		if rel == "." {
			childRel = e.Name()
		}
		child, err := walk(rootAbs, childAbs, childRel, depth-1, limit, counter)
		if err != nil {
			continue
		}
		n.Children = append(n.Children, child)
	}
	return n, nil
}

func isHeavyProjectPath(rel string) bool {
	slash := filepath.ToSlash(rel)
	return slash == schema.DirProjects || strings.HasPrefix(slash, schema.DirProjects+"/")
}

func FormatText(n Node) string {
	var b strings.Builder
	formatNode(&b, n, "", true)
	return b.String()
}

func formatNode(b *strings.Builder, n Node, prefix string, isRoot bool) {
	if isRoot {
		b.WriteString(n.Path)
		if n.Truncated {
			b.WriteString(" [truncated]")
		}
		b.WriteString("\n")
	}
	for i, c := range n.Children {
		last := i == len(n.Children)-1
		branch := "├── "
		next := prefix + "│   "
		if last {
			branch = "└── "
			next = prefix + "    "
		}
		b.WriteString(prefix)
		b.WriteString(branch)
		b.WriteString(c.Name)
		if c.Kind == "dir" {
			b.WriteString("/")
		}
		if c.Truncated {
			b.WriteString(" [truncated]")
		}
		b.WriteString("\n")
		if len(c.Children) > 0 {
			formatNode(b, c, next, false)
		}
	}
}

// Silence unused import if root not used
var _ = root.Rel
