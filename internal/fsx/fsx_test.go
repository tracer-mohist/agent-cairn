package fsx

import (
	"os"
	"path/filepath"
	"testing"
)

func TestContainmentAndCopy(t *testing.T) {
	root := t.TempDir()
	inside := filepath.Join(root, "a", "b")
	if err := EnsureDir(inside, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := RelContained(root, inside); err != nil {
		t.Fatal(err)
	}
	// Missing leaf under an existing root must still contain (Windows short/long names).
	if _, _, err := ResolveUnder(root, "ok/file.txt"); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(root, "..", "escape")
	if _, err := RelContained(root, outside); err == nil {
		t.Fatal("expected escape error")
	}
	src := filepath.Join(root, "src.txt")
	dst := filepath.Join(root, "dst.txt")
	if err := os.WriteFile(src, []byte("hi"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := CopyFile(src, dst); err != nil {
		t.Fatal(err)
	}
	if err := CopyFile(src, dst); err == nil {
		t.Fatal("expected conflict on second copy")
	}
}
