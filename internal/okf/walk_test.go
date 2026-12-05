package okf

import (
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func readWithin(t *testing.T, dir string) *Bundle {
	t.Helper()
	done := make(chan *Bundle, 1)
	go func() {
		b, err := Read(dir, Options{})
		if err != nil {
			t.Error(err)
		}
		done <- b
	}()
	select {
	case b := <-done:
		if b == nil {
			t.FailNow()
		}
		return b
	case <-time.After(5 * time.Second):
		t.Fatal("Read did not return; it must never open a non-regular entry")
		return nil
	}
}

func assertPartialButConformant(t *testing.T, b *Bundle, code, dir string) {
	t.Helper()
	if b.Completeness.Complete || b.Revision.Scope != "partial" || !hasCode(b.Completeness.Reasons, code) {
		t.Fatalf("complete=%v scope=%s reasons=%v, want partial with %s", b.Completeness.Complete, b.Revision.Scope, codes(b.Completeness.Reasons), code)
	}
	if !b.Format.Conformant {
		t.Fatalf("an unread entry must not change F0: %+v", b.Format.FormatErrors)
	}
	for _, d := range b.Diagnostics {
		if strings.Contains(d.Message, dir) || strings.Contains(d.Path, dir) {
			t.Fatalf("absolute path leaked: %+v", d)
		}
	}
}

func TestSymlinkedDirectoryIsIncomplete(t *testing.T) {
	outside := t.TempDir()
	writeFile(t, outside+"/secret.md", "---\ntype: Secret\n---\n\nbody\n")
	dir := t.TempDir()
	writeFile(t, dir+"/a.md", "---\ntype: A\n---\n\nbody\n")
	if err := os.MkdirAll(dir+"/real", 0o755); err != nil {
		t.Fatal(err)
	}
	for name, target := range map[string]string{"out": outside, "in": dir + "/real"} {
		if err := os.Symlink(target, filepath.Join(dir, name)); err != nil {
			t.Skipf("symlink unavailable: %v", err)
		}
	}
	b := readWithin(t, dir)
	assertPartialButConformant(t, b, CodeSymlinkNotFollowed, dir)
	if len(b.Concepts) != 1 || countCode(b.Diagnostics, CodeSymlinkNotFollowed) != 2 {
		t.Fatalf("concepts=%d, symlink diagnostics=%d", len(b.Concepts), countCode(b.Diagnostics, CodeSymlinkNotFollowed))
	}
	if strings.Contains(b.Revision.Value, outside) || findConcept(b, "out/secret") != nil {
		t.Fatal("content outside the root was read")
	}
}

func TestDanglingMarkdownSymlinkIsIncomplete(t *testing.T) {
	dir := t.TempDir()
	if err := os.Symlink(dir+"/missing.md", dir+"/link.md"); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	assertPartialButConformant(t, readWithin(t, dir), CodeSymlinkNotFollowed, dir)
}

func TestWalkEntryCapIsIncomplete(t *testing.T) {
	old := maxWalkEntries
	maxWalkEntries = 3
	t.Cleanup(func() { maxWalkEntries = old })
	dir := t.TempDir()
	for _, n := range []string{"a.md", "b.md", "c.txt", "d.txt", "e.txt"} {
		writeFile(t, dir+"/"+n, "---\ntype: A\n---\n\nbody\n")
	}
	assertPartialButConformant(t, readWithin(t, dir), CodeWalkEntriesExceeded, dir)
}

// The reader's non-effects, checked statically: no network, process, plugin or
// unsafe import in the non-test sources. It does not prove absence of file writes.
func TestNoNetworkProcessImports(t *testing.T) {
	forbidden := map[string]bool{"net": true, "net/http": true, "os/exec": true, "plugin": true, "unsafe": true}
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		parsed, err := parser.ParseFile(token.NewFileSet(), f, nil, parser.ImportsOnly)
		if err != nil {
			t.Fatal(err)
		}
		for _, imp := range parsed.Imports {
			p, _ := strconv.Unquote(imp.Path.Value)
			if forbidden[p] {
				t.Errorf("%s imports %s", f, p)
			}
		}
	}
}

func TestNoMojibakeInSources(t *testing.T) {
	files, _ := filepath.Glob("*.go")
	bad := []string{"�", "ゑ", "ｽ"}
	for _, f := range files {
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, b := range bad {
			// This file names the runes it forbids.
			if f != "walk_test.go" && strings.Contains(string(raw), b) {
				t.Errorf("%s contains mojibake rune %q", f, b)
			}
		}
	}
}
