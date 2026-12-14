package operations

import (
	"strings"
	"testing"

	"tei/internal/workspace"
)

// Two decisions that wait for each other are reported to `tei validate`. The
// expected findings are written in this file before the analysis runs: the
// code, the severity, the decision the finding is about, and the words the
// author wrote for the order that makes the ring.

const decisionCycleTables = "# discount decision\n\n" + `<!-- tei: decision of sales.rate unique after sales.rate_for_amount -->
| member_class | purchase_amount | answer |
| --- | --- | --- |
| "standard" | 0 .. | 0 |

<!-- tei: decision of sales.rate_for_amount unique after sales.rate -->
| purchase_amount | answer |
| --- | --- |
| 0 .. | 5 |
`

// The ring is reported as a warning on the first decision it names, and the
// sources are the two orders the author wrote.
func TestCheckDecisionTablesReportsACycleBetweenTwoDecisions(t *testing.T) {
	root := writeDecisionWorkspace(t, decisionCycleTables)
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	// The finding is a cycle and not an "unproved": the analysis proved that
	// the tables wait for each other. What cannot be decided is the answer, and
	// that is a consequence of the defect rather than the defect itself.
	var cycleFinding bool
	for _, finding := range workspace.DecisionGraphFindings(workspace.BuildDecisionGraph(loaded)) {
		if finding.Kind == workspace.DecisionFindingCycle {
			cycleFinding = true
		}
		if finding.Kind == workspace.DecisionFindingUnproved {
			t.Fatalf("the cycle was reported as an unproved question: %+v", finding)
		}
	}
	if !cycleFinding {
		t.Fatalf("the cycle was not reported as a cycle")
	}
	diagnostics := CheckDecisionTables(loaded)
	var cycle *workspace.ProjectedDiagnostic
	for i := range diagnostics {
		if diagnostics[i].Diagnostic.Code == workspace.DecisionCycleCode {
			cycle = &diagnostics[i]
			break
		}
	}
	if cycle == nil {
		t.Fatalf("no %s was reported: %+v", workspace.DecisionCycleCode, diagnostics)
	}
	if cycle.Diagnostic.Severity != "warning" {
		t.Fatalf("severity = %v, want a warning: the tables are readable", cycle.Diagnostic.Severity)
	}
	if cycle.Diagnostic.Subject == nil || cycle.Diagnostic.Subject.ID != "sales.rate" {
		t.Fatalf("subject = %+v, want sales.rate", cycle.Diagnostic.Subject)
	}
	if !strings.Contains(cycle.Diagnostic.Message, "sales.rate_for_amount") ||
		!strings.Contains(cycle.Diagnostic.Message, "sales.rate") {
		t.Fatalf("message = %q, want it to name both decisions", cycle.Diagnostic.Message)
	}
	if len(cycle.Sources) != 2 {
		t.Fatalf("sources = %d, want the two orders of the ring", len(cycle.Sources))
	}
	for _, source := range cycle.Sources {
		if source.ArtifactPath == "" {
			t.Fatalf("a source has no file: %+v", cycle.Sources)
		}
	}
}

// A Workspace whose decisions do not wait for each other reports no cycle.
func TestCheckDecisionTablesReportsNoCycleForTablesThatDoNotWaitForEachOther(t *testing.T) {
	markdown := "# two decisions\n\n" + `<!-- tei: decision of sales.rate unique -->
| member_class | purchase_amount | answer |
| --- | --- | --- |
| "standard" | 0 .. | 0 |

<!-- tei: decision of sales.rate_for_amount unique after sales.rate -->
| purchase_amount | answer |
| --- | --- |
| 0 .. | 5 |
`
	root := writeDecisionWorkspace(t, markdown)
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	for _, diagnostic := range CheckDecisionTables(loaded) {
		if diagnostic.Diagnostic.Code == workspace.DecisionCycleCode {
			t.Fatalf("a chain that does not come back to its start was called a cycle: %+v", diagnostic)
		}
	}
}
