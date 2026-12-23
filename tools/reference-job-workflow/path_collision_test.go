package jobflow

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

func enableCaseSensitiveDirectory(path string) error {
	if runtime.GOOS != "windows" {
		return nil
	}
	command := exec.Command("fsutil.exe", "file", "setCaseSensitiveInfo", path, "enable")
	if output, err := command.CombinedOutput(); err != nil {
		return fmt.Errorf("fsutil case sensitivity: %w: %s", err, output)
	}
	return nil
}

func TestPathsOverlapRespectsCaseSensitiveFilesystem(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("case-only aliases require a filesystem that supports per-directory case sensitivity")
	}
	root := t.TempDir()
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := enableCaseSensitiveDirectory(root); err != nil {
		t.Skipf("enable case sensitivity: %v", err)
	}
	lower := filepath.Join(root, "out")
	upper := filepath.Join(root, "OUT")
	if err := os.Mkdir(lower, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(upper, 0o755); err != nil {
		t.Skipf("create case-only sibling: %v", err)
	}
	// Case-only directories are distinct, but comparing a reserved directory
	// namespace against a leaf beneath the case-variant must fail closed.
	lowerInfo, err := os.Stat(lower)
	if err != nil {
		t.Fatal(err)
	}
	upperInfo, err := os.Stat(upper)
	if err != nil {
		t.Fatal(err)
	}
	if samePath(lower, upper) || os.SameFile(lowerInfo, upperInfo) {
		t.Fatalf("case-only directories unexpectedly alias: %q and %q", lower, upper)
	}
	if !pathsOverlap(lower, true, filepath.Join(upper, "child.txt"), false) {
		t.Fatalf("directory output namespace did not conservatively overlap a case-only descendant: %q and %q", lower, filepath.Join(upper, "child.txt"))
	}
	if pathsOverlap(lower, true, upper, true) {
		t.Fatalf("case-distinct existing directory outputs were treated as aliases: %q and %q", lower, upper)
	}

	lowerLeaf := filepath.Join(lower, "leaf.txt")
	upperLeaf := filepath.Join(upper, "leaf.txt")
	if err := os.WriteFile(lowerLeaf, []byte("lower"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(upperLeaf, []byte("upper"), 0o600); err != nil {
		t.Skipf("create case-only output leaves: %v", err)
	}
	if pathsOverlap(lowerLeaf, false, upperLeaf, false) {
		t.Fatalf("case-distinct existing leaves were treated as aliases: %q and %q", lowerLeaf, upperLeaf)
	}

	lowerFuture := filepath.Join(root, "future.txt")
	upperFuture := filepath.Join(root, "FUTURE.TXT")
	if !pathsOverlap(lowerFuture, false, upperFuture, false) {
		t.Fatalf("nonexistent case-only outputs were not conservatively treated as aliases: %q and %q", lowerFuture, upperFuture)
	}

	// An output can have an existing case-sensitive parent directory while the
	// leaf itself is not yet created; the check cannot infer the future leaf.
	lowerMissing := filepath.Join(lower, "missing.txt")
	upperMissing := filepath.Join(upper, "MISSING.TXT")
	if !pathsOverlap(lowerMissing, false, upperMissing, false) {
		t.Fatalf("case-only missing leaves were not conservatively treated as aliases: %q and %q", lowerMissing, upperMissing)
	}
}

func TestResolveExistingPathPrefixCanonicalizesSymlinkAlias(t *testing.T) {
	root := t.TempDir()
	realDir := filepath.Join(root, "real")
	if err := os.MkdirAll(realDir, 0o755); err != nil {
		t.Fatal(err)
	}
	aliasDir := filepath.Join(root, "alias")
	// filepath.EvalSymlinks follows symlinks only; Windows junctions are not
	// resolved by it, so the Windows run needs a symlink privilege to cover this.
	if err := os.Symlink(realDir, aliasDir); err != nil {
		t.Skipf("create symlink alias: %v", err)
	}

	realPath := filepath.Join(realDir, "out", "shared.txt")
	aliasPath := filepath.Join(aliasDir, "out", "shared.txt")
	resolvedReal := resolveExistingPathPrefix(realPath)
	resolvedAlias := resolveExistingPathPrefix(aliasPath)
	if resolvedReal != resolvedAlias {
		t.Fatalf("resolved paths differ: real=%q alias=%q", resolvedReal, resolvedAlias)
	}
	// The collision preflight compares the resolved forms, so the alias is
	// caught after canonicalization rather than by lexical equality.
	if !pathsOverlap(resolvedReal, false, resolvedAlias, false) {
		t.Fatalf("canonicalized symlink aliases not treated as same output: real=%q alias=%q", resolvedReal, resolvedAlias)
	}
}
