package workspace

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/sourceindex"
)

const decisionUsageManifest = "workspace: decision_usages_test\nformatVersion: 1\nsources:\n  - semantic\nlanguages:\n  - tei.authoring/v1\n"

const decisionUsageOperators = "```tei\nnamespace sales\n\noperator rate:\n  takes purchase_amount: number\n\noperator final_rate:\n  takes purchase_amount: number\n  takes band: number\n```\n"

const decisionUsageTables = `<!-- tei: decision of sales.rate unique -->
| purchase_amount | answer |
| --- | --- |
| 0 ..< 10000 | 1 |
| 10000 .. | 2 |

<!-- tei: decision of sales.final_rate unique after sales.rate takes band -->
| purchase_amount | band | answer |
| --- | --- | --- |
| 0 ..< 10000 | 1 | 10 |
`

// writeDecisionUsageWorkspace lays out the operators and the two ordered
// decision tables. It returns the root so a test can Load it.
func writeDecisionUsageWorkspace(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	for name, content := range map[string]string{
		"tei.workspace.yaml":              decisionUsageManifest,
		"semantic/sales/operators.tei.md": decisionUsageOperators,
		"semantic/sales/decisions.tei.md": decisionUsageTables,
	} {
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func TestDecisionSubjectUsagesReportWhereATableNamesAnOperator(t *testing.T) {
	root := writeDecisionUsageWorkspace(t)
	loaded, err := Load(root)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	uses := loaded.DecisionSubjectUsages(sourceindex.Subject{Kind: "semantic-operator", ID: "sales.rate"})
	if len(uses) != 2 {
		t.Fatalf("uses=%+v, want the table it is of and the table that waits for it", uses)
	}
	for _, use := range uses {
		if use.ArtifactPath != "semantic/sales/decisions.tei.md" {
			t.Fatalf("use artifact=%q, want the decision document", use.ArtifactPath)
		}
		if use.Role != sourceindex.RoleUsage {
			t.Fatalf("use role=%q, want usage", use.Role)
		}
		// The two tokens are on different lines: one names the decision it
		// is of, the other names the decision it is applied after.
	}
	if uses[0].Range.Start.Line == uses[1].Range.Start.Line {
		t.Fatalf("both uses are at line %d; the operator is named twice in one table", uses[0].Range.Start.Line)
	}
}

func TestDecisionSubjectUsagesLeaveTheOperatorOnlyInItsDeclaration(t *testing.T) {
	root := writeDecisionUsageWorkspace(t)
	loaded, err := Load(root)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	uses := loaded.DecisionSubjectUsages(sourceindex.Subject{Kind: "semantic-operator", ID: "sales.final_rate"})
	if len(uses) != 1 {
		t.Fatalf("uses=%+v, want only the table it is of", uses)
	}
	if uses[0].Range.Start.Line < 1 {
		t.Fatalf("use has no position: %+v", uses[0])
	}
}

func TestDecisionSubjectUsagesDoNotEnterTheRecordedSourceIndex(t *testing.T) {
	root := writeDecisionUsageWorkspace(t)
	loaded, err := Load(root)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	idx, err := BuildSourceIndex(root, loaded)
	if err != nil {
		t.Fatalf("BuildSourceIndex: %v", err)
	}
	// The decision tables are parsed Markdown, but their operator tokens are
	// a comment in a table, not an editable identifier. Recording them in the
	// index would let a rename plan claim coverage it cannot deliver.
	for _, reference := range idx.References {
		if reference.Subject.Kind != "semantic-operator" {
			continue
		}
		if strings.HasSuffix(reference.ArtifactPath, "decisions.tei.md") {
			t.Fatalf("a decision-table operator token entered the recorded index: %+v", reference)
		}
	}
	// The declaration is still there: the index answers where the operator
	// is defined, it just does not claim the table can be rewritten.
	found := false
	for _, reference := range idx.References {
		if reference.Subject.Kind == "semantic-operator" && reference.Subject.ID == "sales.rate" &&
			reference.Role == sourceindex.RoleDefinition {
			found = true
		}
	}
	if !found {
		t.Fatal("the operator declaration is missing from the recorded index")
	}
}

func TestDecisionSubjectUsagesAreAbsentWhenNoDecisionNamesTheSubject(t *testing.T) {
	root := writeDecisionUsageWorkspace(t)
	loaded, err := Load(root)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if uses := loaded.DecisionSubjectUsages(sourceindex.Subject{Kind: "semantic-attribute", ID: "sales.order.purchase_amount"}); len(uses) != 0 {
		t.Fatalf("uses=%+v, want none: a condition column is not an operator token", uses)
	}
}
