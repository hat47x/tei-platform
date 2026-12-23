package sourceedit

import (
	"os"
	"path/filepath"
	"testing"

	"tei/internal/sourceindex"
)

// 同じファイルの中で二つの場所の主体が入れ替わると、件数は変わらない。順序で見分ける。
func TestPlaceSequenceSeesPlacesThatTradeSubjects(t *testing.T) {
	index := func(first, second string) sourceindex.Index {
		at := func(id string, start int) sourceindex.Reference {
			r := sourceindex.Reference{Subject: sourceindex.Subject{Kind: "semantic-attribute", ID: id}, ArtifactPath: "a.tei"}
			r.Range.Start.Offset = start
			return r
		}
		return sourceindex.Index{References: []sourceindex.Reference{at(first, 1), at(second, 9)}}
	}
	same := func(_, id string) string { return id }
	a, b := placeSequence(index("s.o.x", "s.o.y"), same), placeSequence(index("s.o.y", "s.o.x"), same)
	if a[0].label == b[0].label {
		t.Fatalf("a swap inside one file is not seen: %v", a)
	}
}

func TestWorkspaceMatchesDigestsSeesEveryKindOfChange(t *testing.T) {
	for name, change := range map[string]func(root string) error{
		"changed": func(root string) error { return os.WriteFile(filepath.Join(root, "a.tei"), []byte("y"), 0o644) },
		"added":   func(root string) error { return os.WriteFile(filepath.Join(root, "b.tei"), []byte("x"), 0o644) },
		"removed": func(root string) error { return os.Remove(filepath.Join(root, "a.tei")) },
	} {
		root := t.TempDir()
		if err := os.WriteFile(filepath.Join(root, "a.tei"), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		digests, err := digestWorkspace(root, "")
		if err != nil {
			t.Fatal(err)
		}
		if err := WorkspaceMatchesDigests(root, digests); err != nil {
			t.Fatalf("unchanged: %v", err)
		}
		if err := change(root); err != nil {
			t.Fatal(err)
		}
		if WorkspaceMatchesDigests(root, digests) == nil {
			t.Errorf("%s: not refused", name)
		}
	}
}
