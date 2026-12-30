package workspace

import (
	"os"
	"path/filepath"
	"testing"

	"tei/internal/sourceindex"
)

// The names a decision table writes are usages, so a source read and a rename
// reach them (#2482).
func TestSourceIndexCarriesWhatADecisionTableNames(t *testing.T) {
	root := filepath.Join("..", "..", "examples", "regulation-governance")
	result, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	idx, err := BuildSourceIndex(root, result)
	if err != nil {
		t.Fatal(err)
	}
	const table = "semantic/governance/exception-coverage.tei.md"
	content, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(table)))
	if err != nil {
		t.Fatal(err)
	}
	count := map[string]int{}
	for _, ref := range idx.References {
		if ref.ArtifactPath != table || ref.Role != sourceindex.RoleUsage {
			continue
		}
		if got := string(content[ref.Range.Start.Offset:ref.Range.End.Offset]); got != ref.Subject.ID {
			t.Errorf("usage of %s covers %q", ref.Subject.ID, got)
		}
		count[ref.Subject.Kind]++
	}
	if count["semantic-validation"] != 12 || count["semantic-operator"] != 1 {
		t.Errorf("usages in the table: %v, want 12 rules and 1 operator", count)
	}
}
