// Package event implements auxiliary Event Notes under .layout/events/.
// Notes are not a fourth source of truth; write failures never roll back primary ops.
package event

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/tracer-mohist/agent-cairn/internal/fsx"
	"github.com/tracer-mohist/agent-cairn/internal/lock"
	"github.com/tracer-mohist/agent-cairn/internal/schema"

	"github.com/pelletier/go-toml/v2"
)

const (
	DirEvents      = "events"
	MaxNoteBytes   = 64 * 1024
	ActorWorkspace = "workspace"
)

// Closed set of auto-emit kinds for P3.
const (
	KindTaskCreated      = "task.created"
	KindTaskCompleted    = "task.completed"
	KindTaskCancelled    = "task.cancelled"
	KindTaskReopened     = "task.reopened"
	KindTaskArchived     = "task.archived"
	KindTaskRestored     = "task.restored"
	KindAgentJoined      = "agent.joined"
	KindAgentLeft        = "agent.left"
	KindAgentRoleSet     = "agent.role_set"
	KindProjectLinked    = "project.linked"
	KindProjectUnlinked  = "project.unlinked"
	KindResourceClaimed  = "resource.claimed"
	KindResourceRenewed  = "resource.renewed"
	KindResourceReleased = "resource.released"
	KindIntakeReceived   = "intake.received"
	KindInboxDiscarded   = "inbox.discarded"
	KindTaskImported     = "task.imported"
	KindPromotePublished = "promote.published"
	KindRecoverApplied   = "recover.applied"
	KindMigrateApplied   = "migrate.applied"
)

// Note is the on-disk TOML document for one event.
type Note struct {
	SchemaVersion int      `toml:"schema_version" json:"schema_version"`
	ID            string   `toml:"id" json:"id"`
	At            string   `toml:"at" json:"at"`
	Kind          string   `toml:"kind" json:"kind"`
	Actor         string   `toml:"actor" json:"actor"`
	Role          string   `toml:"role,omitempty" json:"role,omitempty"`
	Task          string   `toml:"task,omitempty" json:"task,omitempty"`
	Subject       string   `toml:"subject,omitempty" json:"subject,omitempty"`
	Result        string   `toml:"result" json:"result"`
	Reason        string   `toml:"reason,omitempty" json:"reason,omitempty"`
	Changes       []string `toml:"changes,omitempty" json:"changes,omitempty"`
	References    []string `toml:"references,omitempty" json:"references,omitempty"`
	Next          string   `toml:"next,omitempty" json:"next,omitempty"`
}

// Draft is input for Emit before id/at allocation.
type Draft struct {
	Kind       string
	Actor      string
	Role       string
	Task       string
	Subject    string
	Result     string
	Reason     string
	Changes    []string
	References []string
	Next       string
	At         time.Time // zero => now
}

var eventFileRE = regexp.MustCompile(`^event-(\d+)\.note$`)

// Dir returns the workspace-relative events root path components.
func Dir(wsRoot string) string {
	return filepath.Join(wsRoot, schema.DirLayout, DirEvents)
}

// EnsureLayout creates .layout/events/ if missing (idempotent).
func EnsureLayout(wsRoot string) error {
	return fsx.EnsureDir(Dir(wsRoot), 0o755)
}

func monthLock(wsRoot, yyyymm string) string {
	return lock.ResourcePath(wsRoot, "events", yyyymm)
}

func monthDir(wsRoot string, t time.Time) (abs string, yyyymm string, year, month string) {
	utc := t.UTC()
	year = utc.Format("2006")
	month = utc.Format("01")
	yyyymm = utc.Format("200601")
	abs = filepath.Join(Dir(wsRoot), year, month)
	return abs, yyyymm, year, month
}

func nextSeq(monthAbs string) (int, error) {
	entries, err := os.ReadDir(monthAbs)
	if err != nil {
		if os.IsNotExist(err) {
			return 1, nil
		}
		return 0, err
	}
	max := 0
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		m := eventFileRE.FindStringSubmatch(e.Name())
		if m == nil {
			continue
		}
		n, err := strconv.Atoi(m[1])
		if err != nil {
			continue
		}
		if n > max {
			max = n
		}
	}
	return max + 1, nil
}

func formatID(yyyymm string, seq int) string {
	return fmt.Sprintf("%s-%05d", yyyymm, seq)
}

func fileName(seq int) string {
	return fmt.Sprintf("event-%03d.note", seq)
}

// Emit allocates a month-local id under OS lock and creates the note file exclusively.
func Emit(wsRoot string, lp lock.Provider, d Draft) (Note, error) {
	if strings.TrimSpace(d.Kind) == "" {
		return Note{}, schema.Validation("event_kind_required", "event kind is required", nil)
	}
	actor := d.Actor
	if actor == "" {
		actor = ActorWorkspace
	}
	result := d.Result
	if result == "" {
		result = "ok"
	}
	at := d.At
	if at.IsZero() {
		at = time.Now().UTC()
	} else {
		at = at.UTC()
	}

	if err := EnsureLayout(wsRoot); err != nil {
		return Note{}, err
	}
	monthAbs, yyyymm, _, _ := monthDir(wsRoot, at)

	multi := lock.NewMulti(lp)
	if err := multi.AcquireAll(monthLock(wsRoot, yyyymm)); err != nil {
		return Note{}, err
	}
	defer multi.Release()

	if err := fsx.EnsureDir(monthAbs, 0o755); err != nil {
		return Note{}, err
	}

	const maxAttempts = 8
	var lastErr error
	for attempt := 0; attempt < maxAttempts; attempt++ {
		seq, err := nextSeq(monthAbs)
		if err != nil {
			return Note{}, err
		}
		n := Note{
			SchemaVersion: schema.SchemaVersion,
			ID:            formatID(yyyymm, seq),
			At:            at.Format(time.RFC3339),
			Kind:          d.Kind,
			Actor:         actor,
			Role:          d.Role,
			Task:          d.Task,
			Subject:       d.Subject,
			Result:        result,
			Reason:        d.Reason,
			Changes:       append([]string{}, d.Changes...),
			References:    append([]string{}, d.References...),
			Next:          d.Next,
		}
		b, err := toml.Marshal(n)
		if err != nil {
			return Note{}, err
		}
		if len(b) > MaxNoteBytes {
			return Note{}, schema.Validation("event_note_too_large", fmt.Sprintf("note exceeds %d bytes", MaxNoteBytes), nil)
		}
		dest := filepath.Join(monthAbs, fileName(seq))
		if err := writeExclusive(dest, b); err != nil {
			lastErr = err
			if e := schema.AsError(err); e != nil && e.Code == "destination_exists" {
				continue
			}
			if os.IsExist(err) {
				continue
			}
			return Note{}, err
		}
		return n, nil
	}
	if lastErr == nil {
		lastErr = schema.Operational("event_note_failed", "could not allocate unique event id", nil)
	}
	return Note{}, lastErr
}

func writeExclusive(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := fsx.EnsureDir(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".event-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	ok := false
	defer func() {
		if !ok {
			_ = os.Remove(tmpName)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Chmod(0o644); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := fsx.RenameNoReplace(tmpName, path); err != nil {
		return err
	}
	ok = true
	return nil
}

// TryEmit writes a note; on failure returns a warning string for the CLI envelope (never an error).
func TryEmit(wsRoot string, lp lock.Provider, d Draft) []string {
	if _, err := Emit(wsRoot, lp, d); err != nil {
		return []string{FormatWarning(err)}
	}
	return nil
}

// FormatWarning builds the stable warning text for a failed note write.
func FormatWarning(err error) string {
	if err == nil {
		return "event_note_failed"
	}
	if e := schema.AsError(err); e != nil {
		return fmt.Sprintf("event_note_failed: %s (%s)", e.Message, e.Code)
	}
	return fmt.Sprintf("event_note_failed: %v", err)
}

// ListFilters selects notes for list/show.
type ListFilters struct {
	Kind  string
	Task  string
	Actor string
	Limit int
	Year  string // optional YYYY
	Month string // optional MM (requires Year)
}

// List returns notes newest-first (by id descending within scan order).
func List(wsRoot string, f ListFilters) ([]Note, error) {
	root := Dir(wsRoot)
	if !fsx.Exists(root) {
		return nil, nil
	}
	limit := f.Limit
	if limit <= 0 {
		limit = 200
	}
	var notes []Note
	years, err := listDirNames(root)
	if err != nil {
		return nil, err
	}
	sort.Sort(sort.Reverse(sort.StringSlice(years)))
	for _, y := range years {
		if f.Year != "" && y != f.Year {
			continue
		}
		months, err := listDirNames(filepath.Join(root, y))
		if err != nil {
			continue
		}
		sort.Sort(sort.Reverse(sort.StringSlice(months)))
		for _, m := range months {
			if f.Month != "" && m != f.Month {
				continue
			}
			dir := filepath.Join(root, y, m)
			entries, err := os.ReadDir(dir)
			if err != nil {
				continue
			}
			// Collect then reverse so higher seq first within month.
			var files []string
			for _, e := range entries {
				if e.IsDir() || !eventFileRE.MatchString(e.Name()) {
					continue
				}
				files = append(files, e.Name())
			}
			sort.Sort(sort.Reverse(sort.StringSlice(files)))
			for _, name := range files {
				n, err := readFile(filepath.Join(dir, name))
				if err != nil {
					continue
				}
				if f.Kind != "" && n.Kind != f.Kind {
					continue
				}
				if f.Task != "" && n.Task != f.Task {
					continue
				}
				if f.Actor != "" && n.Actor != f.Actor {
					continue
				}
				notes = append(notes, n)
				if len(notes) >= limit {
					return notes, nil
				}
			}
		}
	}
	return notes, nil
}

// Show loads one note by id (e.g. 202612-00001).
func Show(wsRoot, id string) (Note, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return Note{}, schema.Usage("missing_id", "usage: note show <ID>", nil)
	}
	// id form YYYYMM-NNNNN
	parts := strings.SplitN(id, "-", 2)
	if len(parts) != 2 || len(parts[0]) != 6 {
		return Note{}, schema.Validation("event_id_invalid", "event id must look like YYYYMM-NNNNN", map[string]any{"id": id})
	}
	yyyymm := parts[0]
	year := yyyymm[:4]
	month := yyyymm[4:6]
	seq, err := strconv.Atoi(parts[1])
	if err != nil || seq < 1 {
		return Note{}, schema.Validation("event_id_invalid", "event id must look like YYYYMM-NNNNN", map[string]any{"id": id})
	}
	path := filepath.Join(Dir(wsRoot), year, month, fileName(seq))
	n, err := readFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return Note{}, schema.Operational("event_not_found", fmt.Sprintf("event %q not found", id), map[string]any{"id": id})
		}
		return Note{}, err
	}
	if n.ID != id {
		// filename seq matched but stored id differs — still return if file exists
		return n, nil
	}
	return n, nil
}

func readFile(path string) (Note, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return Note{}, err
	}
	if len(b) > MaxNoteBytes {
		return Note{}, schema.Validation("event_note_too_large", "note file exceeds size limit", map[string]any{"path": path})
	}
	var n Note
	if err := toml.Unmarshal(b, &n); err != nil {
		return Note{}, schema.Validation("event_note_invalid", err.Error(), map[string]any{"path": path})
	}
	return n, nil
}

func listDirNames(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, e := range entries {
		if e.IsDir() {
			out = append(out, e.Name())
		}
	}
	return out, nil
}

// ExpiryUnchanged reports whether a renew should skip a note (within 1s skew).
func ExpiryUnchanged(oldExp, newExp string) bool {
	a, err1 := time.Parse(time.RFC3339, oldExp)
	b, err2 := time.Parse(time.RFC3339, newExp)
	if err1 != nil || err2 != nil {
		return oldExp == newExp
	}
	d := a.Sub(b)
	if d < 0 {
		d = -d
	}
	return d <= time.Second
}

const warningsKey = "_event_warnings"

// WithWarnings embeds non-fatal event warnings into a result map for CLI extraction.
func WithWarnings(data map[string]any, warns []string) map[string]any {
	if len(warns) == 0 || data == nil {
		return data
	}
	data[warningsKey] = warns
	return data
}

// TakeWarnings removes and returns embedded event warnings from a result map.
func TakeWarnings(data map[string]any) []string {
	if data == nil {
		return nil
	}
	raw, ok := data[warningsKey]
	if !ok {
		return nil
	}
	delete(data, warningsKey)
	switch v := raw.(type) {
	case []string:
		return v
	default:
		return nil
	}
}
