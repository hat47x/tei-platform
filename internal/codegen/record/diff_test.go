package record_test

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"tei/internal/codegen/record"
)

func manifestOf(files map[string]string) record.Manifest {
	var contents []record.FileContent
	for path, text := range files {
		contents = append(contents, record.FileContent{Path: path, Content: []byte(text)})
	}
	return record.NewManifest("", contents, "goemit", "")
}

// The four groups must cover every path exactly once: a diff that silently
// dropped a path would let a stale member survive a regeneration.
func TestCompareManifestsGroupsEveryPathOnce(t *testing.T) {
	previous := manifestOf(map[string]string{
		"kept.go":    "package p\n",
		"changed.go": "package p\n",
		"removed.go": "package p\n",
	})
	current := manifestOf(map[string]string{
		"kept.go":    "package p\n",
		"changed.go": "package p\n\n// revised\n",
		"added.go":   "package p\n",
	})
	diff, err := record.CompareManifests(previous, current)
	if err != nil {
		t.Fatal(err)
	}
	want := record.Diff{
		Added:   []string{"added.go"},
		Removed: []string{"removed.go"},
		Changed: []string{"changed.go"},
		Kept:    []string{"kept.go"},
	}
	if !reflect.DeepEqual(diff, want) {
		t.Fatalf("diff %+v, want %+v", diff, want)
	}
	if diff.Empty() {
		t.Fatal("a diff with changes reported itself empty")
	}
	seen := map[string]int{}
	for _, group := range [][]string{diff.Added, diff.Removed, diff.Changed, diff.Kept} {
		for _, path := range group {
			seen[path]++
		}
	}
	if len(seen) != 4 {
		t.Fatalf("groups covered %d paths, want 4: %v", len(seen), seen)
	}
	for path, count := range seen {
		if count != 1 {
			t.Fatalf("%s appears %d times", path, count)
		}
	}
}

func TestCompareManifestsOfIdenticalSetsIsEmpty(t *testing.T) {
	files := map[string]string{"a.go": "package p\n", "b.go": "package p\n"}
	diff, err := record.CompareManifests(manifestOf(files), manifestOf(files))
	if err != nil {
		t.Fatal(err)
	}
	if !diff.Empty() || len(diff.Kept) != 2 {
		t.Fatalf("identical manifests gave %+v", diff)
	}
	if diff.String() != "kept a.go\nkept b.go" {
		t.Fatalf("rendered diff %q", diff.String())
	}
}

// A member whose bytes agree but whose provenance fields differ is Kept: the
// bytes are what a reader consumes. The test pins that choice, because a
// future reader may want the opposite and must change this deliberately.
func TestCompareManifestsIgnoresProvenanceWhenBytesAgree(t *testing.T) {
	previous := record.NewManifest("", []record.FileContent{{Path: "a.go", Content: []byte("package p\n")}}, "goemit", "")
	current := record.NewManifest("", []record.FileContent{{Path: "a.go", Content: []byte("package p\n")}}, "other-writer", "rename")
	diff, err := record.CompareManifests(previous, current)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(diff.Kept, []string{"a.go"}) || diff.Empty() != true {
		t.Fatalf("provenance change gave %+v", diff)
	}
}

// A malformed manifest must not be compared: the result would describe a
// generation that could not have been written.
func TestCompareManifestsRefusesMalformedInput(t *testing.T) {
	good := manifestOf(map[string]string{"a.go": "package p\n"})
	bad := good
	bad.Files = []record.ManifestFile{{Path: "a.go", SHA256: "not-a-digest", Writer: "goemit"}}
	if _, err := record.CompareManifests(bad, good); err == nil {
		t.Fatal("a malformed previous manifest was compared")
	}
	if _, err := record.CompareManifests(good, bad); err == nil {
		t.Fatal("a malformed current manifest was compared")
	}
}

// Verify reads the files the manifest lists and reports the first whose bytes
// differ. It must not report success for a member it could not read.
func TestVerifyReportsChangedAndUnreadableMembers(t *testing.T) {
	manifest := manifestOf(map[string]string{"a.go": "package p\n", "b.go": "package p\n"})
	onDisk := map[string][]byte{"a.go": []byte("package p\n"), "b.go": []byte("package p\n")}
	read := func(path string) ([]byte, error) {
		content, ok := onDisk[path]
		if !ok {
			return nil, errors.New("not found")
		}
		return content, nil
	}
	if err := manifest.Verify(read); err != nil {
		t.Fatalf("unchanged members did not verify: %v", err)
	}
	onDisk["b.go"] = []byte("package p\n\n// edited by hand\n")
	err := manifest.Verify(read)
	if err == nil || !strings.Contains(err.Error(), "b.go") {
		t.Fatalf("edited member not reported: %v", err)
	}
	delete(onDisk, "b.go")
	err = manifest.Verify(read)
	if err == nil || !strings.Contains(err.Error(), "b.go") {
		t.Fatalf("unreadable member not reported: %v", err)
	}
}

// Verify observes only the members the manifest lists. A stale file the
// manifest never named is invisible to it, which is why a regeneration
// compares whole member sets. The test states that limit so a reader does not
// mistake Verify for a directory check.
func TestVerifyDoesNotSeeUnlistedFiles(t *testing.T) {
	manifest := manifestOf(map[string]string{"a.go": "package p\n"})
	onDisk := map[string][]byte{"a.go": []byte("package p\n"), "stale.go": []byte("package p\n")}
	if err := manifest.Verify(func(path string) ([]byte, error) { return onDisk[path], nil }); err != nil {
		t.Fatalf("unexpected failure: %v", err)
	}
	if _, listed := onDisk["stale.go"]; !listed {
		t.Fatal("fixture lost its stale file")
	}
}
