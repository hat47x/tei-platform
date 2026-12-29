package workspace_test

import (
	"testing"

	"tei/internal/sourceindex"
	"tei/internal/workspace"
)

// #2482: what the Source Index already holds for a derived decision table.
func TestReview2482Index(t *testing.T) {
	root := "../../examples/regulation-governance"
	result, err := workspace.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	index, err := workspace.BuildSourceIndex(root, result)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []sourceindex.Subject{{Kind: "semantic-operator", ID: "governance.exception_coverage"}, {Kind: "semantic-validation", ID: "governance.exception.approved_on_is_stated"}} {
		for _, r := range index.ReferencesFor(s) {
			t.Logf("SAYS %s | %s %s line %d", s.ID, r.Role, r.ArtifactPath, r.Range.Start.Line)
		}
	}
	for _, table := range result.DecisionTables {
		for _, d := range table.Derivations {
			t.Logf("SAYS derives %s of %s | file=%s line=%d rules=%d ranges=%d", d.Input, table.Operator, table.File, d.At.Start.Line, len(d.Rules), len(d.RuleRanges))
		}
	}
}
