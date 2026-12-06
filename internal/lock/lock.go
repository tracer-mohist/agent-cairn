package lock

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/tracer-mohist/agent-cairn/internal/schema"
)

// Lock represents an held exclusive lock that must be released.
type Lock interface {
	Release() error
	Path() string
}

type Provider interface {
	Acquire(path string) (Lock, error)
	TryAcquire(path string) (Lock, error)
}

type Multi struct {
	provider Provider
	locks    []Lock
}

func NewMulti(p Provider) *Multi {
	return &Multi{provider: p}
}

func (m *Multi) AcquireAll(paths ...string) error {
	uniq := uniqueSorted(paths)
	for _, p := range uniq {
		l, err := m.provider.Acquire(p)
		if err != nil {
			_ = m.Release()
			return err
		}
		m.locks = append(m.locks, l)
	}
	return nil
}

func (m *Multi) Release() error {
	var first error
	for i := len(m.locks) - 1; i >= 0; i-- {
		if err := m.locks[i].Release(); err != nil && first == nil {
			first = err
		}
	}
	m.locks = nil
	return first
}

func uniqueSorted(paths []string) []string {
	set := map[string]struct{}{}
	out := make([]string, 0, len(paths))
	for _, p := range paths {
		p = filepath.Clean(p)
		if _, ok := set[p]; ok {
			continue
		}
		set[p] = struct{}{}
		out = append(out, p)
	}
	sort.Strings(out)
	return out
}

func ResourcePath(root, kind, id string) string {
	safe := strings.ReplaceAll(id, string(os.PathSeparator), "_")
	return filepath.Join(root, schema.DirLayout, schema.DirLocks, fmt.Sprintf("%s-%s.lock", kind, safe))
}

func TaskLock(root, taskID string) string {
	return ResourcePath(root, "task", taskID)
}

func AgentLock(root, taskID, agentID string) string {
	return ResourcePath(root, "agent", taskID+"__"+agentID)
}

func PathLock(root, rel string) string {
	safe := strings.ReplaceAll(filepath.ToSlash(rel), "/", "__")
	return ResourcePath(root, "path", safe)
}

func IDLock(root, id string) string {
	return ResourcePath(root, "id", id)
}
