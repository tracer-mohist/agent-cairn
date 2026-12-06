package fsx

import (
	"os"
	"path/filepath"
	"testing"
)

func TestResolveUnderRejectsEscapeAndAbsolute(t *testing.T) {
	root := t.TempDir()
	if _, _, err := ResolveUnder(root, "../outside"); err == nil {
		t.Fatal("expected .. escape rejection")
	}
	// Unix-rooted form must be rejected on every OS (Windows Join would otherwise nest it).
	if _, _, err := ResolveUnder(root, "/etc/passwd"); err == nil {
		t.Fatal("expected absolute rejection")
	}
	if _, _, err := ResolveUnder(root, `\Windows\System32`); err == nil {
		t.Fatal("expected rooted-backslash rejection")
	}
	abs, rel, err := ResolveUnder(root, "ok/file.txt")
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(abs) != "file.txt" || rel == "" {
		t.Fatalf("abs=%s rel=%s", abs, rel)
	}
}

func TestRejectSymlink(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(root, "real")
	if err := os.Mkdir(target, 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, "link")
	if err := os.Symlink(target, link); err != nil {
		t.Skip("symlinks not supported:", err)
	}
	if err := RejectSymlink(link); err == nil {
		t.Fatal("expected symlink rejection")
	}
	if err := RejectSymlink(target); err != nil {
		t.Fatal(err)
	}
}

func TestAtomicWriteAndRenameNoOverwrite(t *testing.T) {
	root := t.TempDir()
	p := filepath.Join(root, "meta.toml")
	if err := WriteFileAtomic(p, []byte("a=1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(root, "dest")
	if err := os.WriteFile(dst, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(root, "src")
	if err := os.WriteFile(src, []byte("y"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := RenameNoReplace(src, dst); err == nil {
		t.Fatal("expected no-replace failure")
	}
}

func TestRenameNoReplaceSuccessAndNestedDest(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "src-dir")
	if err := os.Mkdir(src, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "f.txt"), []byte("ok"), 0o644); err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(root, "nested", "dest-dir")
	if err := RenameNoReplace(src, dst); err != nil {
		t.Fatal(err)
	}
	if !Exists(filepath.Join(dst, "f.txt")) {
		t.Fatal("expected renamed tree")
	}
	if Exists(src) {
		t.Fatal("expected src removed by rename")
	}
	// Existing destination still conflicts (Windows-safe Exists-then-act contract).
	again := filepath.Join(root, "again")
	if err := os.Mkdir(again, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := RenameNoReplace(again, dst); err == nil {
		t.Fatal("expected destination_exists")
	}
}

func TestCopyTreeConflict(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "tree")
	if err := EnsureDir(filepath.Join(src, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "sub", "a.txt"), []byte("a"), 0o644); err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(root, "out")
	if err := CopyTree(src, dst); err != nil {
		t.Fatal(err)
	}
	if err := CopyTree(src, dst); err == nil {
		t.Fatal("expected destination_exists on second CopyTree")
	}
}
