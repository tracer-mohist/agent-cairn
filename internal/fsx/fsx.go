package fsx

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/tracer-mohist/agent-cairn/internal/schema"
)

func Abs(path string) (string, error) {
	return filepath.Abs(path)
}

func Exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

func EnsureDir(path string, mode os.FileMode) error {
	return os.MkdirAll(path, mode)
}

func WriteFileAtomic(path string, data []byte, mode os.FileMode) error {
	dir := filepath.Dir(path)
	if err := EnsureDir(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".tmp-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Chmod(mode); err != nil {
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
	if err := os.Rename(tmpName, path); err != nil {
		return err
	}
	cleanup = false
	return nil
}

func MkdirNew(path string, mode os.FileMode) error {
	err := os.Mkdir(path, mode)
	if err == nil {
		return nil
	}
	if os.IsExist(err) {
		return schema.Conflict("already_exists", fmt.Sprintf("path already exists: %s", path), map[string]any{"path": path})
	}
	return err
}

func ContainmentError(root, candidate string) error {
	rel, err := RelContained(root, candidate)
	if err != nil {
		return err
	}
	_ = rel
	return nil
}

// Canonicalize returns an absolute path whose longest existing prefix has been
// resolved with EvalSymlinks. On Windows this collapses 8.3 short names
// (e.g. RUNNER~1) to the long form so containment checks stay consistent.
func Canonicalize(path string) (string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	var missing []string
	cur := abs
	for {
		if resolved, err := filepath.EvalSymlinks(cur); err == nil {
			if len(missing) == 0 {
				return resolved, nil
			}
			parts := make([]string, 0, 1+len(missing))
			parts = append(parts, resolved)
			for i := len(missing) - 1; i >= 0; i-- {
				parts = append(parts, missing[i])
			}
			return filepath.Join(parts...), nil
		}
		dir := filepath.Dir(cur)
		if dir == cur {
			return abs, nil
		}
		missing = append(missing, filepath.Base(cur))
		cur = dir
	}
}

func RelContained(root, candidate string) (string, error) {
	absRoot, err := Canonicalize(root)
	if err != nil {
		return "", err
	}
	absCand, err := Canonicalize(candidate)
	if err != nil {
		return "", err
	}
	rel, err := filepath.Rel(absRoot, absCand)
	if err != nil {
		return "", schema.Validation("path_escape", "path escapes workspace", map[string]any{
			"root": absRoot, "path": absCand,
		})
	}
	if rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		return "", schema.Validation("path_escape", "path escapes workspace", map[string]any{
			"root": absRoot, "path": absCand,
		})
	}
	return rel, nil
}

func ResolveUnder(root, relOrAbs string) (string, string, error) {
	if relOrAbs == "" {
		return "", "", schema.Usage("missing_path", "path is required", nil)
	}
	var candidate string
	if isAbsoluteInput(relOrAbs) {
		candidate = relOrAbs
	} else {
		candidate = filepath.Join(root, relOrAbs)
	}
	rel, err := RelContained(root, candidate)
	if err != nil {
		return "", "", err
	}
	abs := filepath.Join(root, filepath.FromSlash(rel))
	return abs, filepath.ToSlash(rel), nil
}

// isAbsoluteInput reports paths that must not be joined under a workspace root.
// On Windows, filepath.IsAbs is false for Unix-rooted inputs like "/etc/passwd",
// and filepath.Join would nest them inside the root; treat leading / or \ as absolute.
func isAbsoluteInput(p string) bool {
	if filepath.IsAbs(p) {
		return true
	}
	return p != "" && (p[0] == '/' || p[0] == '\\')
}

// CopyFile copies src to a new dst. Exists-then-rename is not atomic versus
// concurrent creators; callers that need exclusive create semantics must hold
// the workspace locks that cover dst for the duration of the call.
func CopyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	info, err := in.Stat()
	if err != nil {
		return err
	}
	if err := EnsureDir(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(dst), ".copy-*")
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
	if _, err := io.Copy(tmp, in); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Chmod(info.Mode()); err != nil {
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
	if Exists(dst) {
		return schema.Conflict("destination_exists", fmt.Sprintf("destination already exists: %s", dst), map[string]any{"path": dst})
	}
	if err := os.Rename(tmpName, dst); err != nil {
		return err
	}
	ok = true
	return nil
}

// CopyTree copies a file or directory tree to a new dst. Same lock invariant as
// CopyFile: exclusive create requires caller-held locks covering dst.
func CopyTree(src, dst string) error {
	info, err := os.Lstat(src)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return CopyFile(src, dst)
	}
	if Exists(dst) {
		return schema.Conflict("destination_exists", fmt.Sprintf("destination already exists: %s", dst), map[string]any{"path": dst})
	}
	parent := filepath.Dir(dst)
	tmp, err := os.MkdirTemp(parent, ".tree-*")
	if err != nil {
		return err
	}
	ok := false
	defer func() {
		if !ok {
			_ = os.RemoveAll(tmp)
		}
	}()
	if err := copyDirContents(src, tmp); err != nil {
		return err
	}
	if Exists(dst) {
		return schema.Conflict("destination_exists", fmt.Sprintf("destination already exists: %s", dst), map[string]any{"path": dst})
	}
	if err := os.Rename(tmp, dst); err != nil {
		return err
	}
	ok = true
	return nil
}

func copyDirContents(src, dst string) error {
	if err := EnsureDir(dst, 0o755); err != nil {
		return err
	}
	entries, err := os.ReadDir(src)
	if err != nil {
		return err
	}
	for _, e := range entries {
		s := filepath.Join(src, e.Name())
		d := filepath.Join(dst, e.Name())
		info, err := os.Lstat(s)
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return schema.Validation("symlink_rejected", "symlinks are not copied", map[string]any{"path": s})
		}
		if info.IsDir() {
			if err := copyDirContents(s, d); err != nil {
				return err
			}
			continue
		}
		if err := CopyFile(s, d); err != nil {
			return err
		}
	}
	return nil
}

// RenameNoReplace renames src to dst only when dst does not already exist.
// Exists-then-rename is not atomic versus concurrent creators; callers that need
// exclusive create semantics must hold the workspace locks that cover dst (and
// typically src) for the duration of the call. Product paths such as archive,
// restore, and promote acquire those locks before invoking this helper.
func RenameNoReplace(src, dst string) error {
	if Exists(dst) {
		return schema.Conflict("destination_exists", fmt.Sprintf("destination already exists: %s", dst), map[string]any{"path": dst})
	}
	if err := EnsureDir(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	if err := os.Rename(src, dst); err != nil {
		return schema.Operational("rename_failed", err.Error(), map[string]any{"from": src, "to": dst})
	}
	return nil
}

func IsSymlink(path string) (bool, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return false, err
	}
	return info.Mode()&os.ModeSymlink != 0, nil
}

func RejectSymlink(path string) error {
	ok, err := IsSymlink(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	if ok {
		return schema.Validation("symlink_rejected", fmt.Sprintf("symbolic link not allowed: %s", path), map[string]any{"path": path})
	}
	return nil
}

func ValidatePathSegment(seg string) error {
	if seg == "" || seg == "." || seg == ".." {
		return schema.Validation("invalid_path_segment", fmt.Sprintf("invalid path segment %q", seg), nil)
	}
	if strings.ContainsAny(seg, `\/`) {
		return schema.Validation("invalid_path_segment", fmt.Sprintf("invalid path segment %q", seg), nil)
	}
	return schema.ValidateID(seg)
}

func ValidateRelProjectPath(rel string) error {
	rel = filepath.ToSlash(rel)
	if rel == "" || strings.HasPrefix(rel, "/") || strings.Contains(rel, ":") {
		return schema.Validation("invalid_project_path", "project path must be relative", map[string]any{"path": rel})
	}
	parts := strings.Split(rel, "/")
	seen := map[string]string{}
	for _, p := range parts {
		if err := ValidatePathSegment(p); err != nil {
			return err
		}
		fold := schema.FoldKey(p)
		if prev, ok := seen[fold]; ok && prev != p {
			return schema.Validation("case_conflict", "path has case-insensitive conflict", map[string]any{"a": prev, "b": p})
		}
		seen[fold] = p
	}
	return nil
}
