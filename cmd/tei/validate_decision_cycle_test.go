package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Two decisions that wait for each other are reported by `tei validate`. The
// expected findings are written by hand from the tables: the code, the
// severity, the decision the finding is about, and the words the author wrote
// for the order that makes the ring. The expected byte offsets are found in the
// document the test writes, not read back from the analysis.

const decisionCycleDocument = "semantic/sales/discount-rate.tei.md"

// decisionCycleSource states two decisions that each wait for the other.
const decisionCycleSource = `# 会員割引の判定

会員の区分と購入額から、適用する割引率を決める。

<!-- tei: decision of sales.rate unique after sales.rate_for_amount -->
| member_class | purchase_amount | answer |
| --- | --- | --- |
| "standard" | 0 .. | 0 |

<!-- tei: decision of sales.rate_for_amount unique after sales.rate -->
| purchase_amount | answer |
| --- | --- |
| 0 .. | 5 |
`

// validateDiagnostic is one diagnostic of the validate report.
type validateDiagnostic struct {
	Diagnostic struct {
		Code     string `json:"code"`
		Severity string `json:"severity"`
		Message  string `json:"message"`
		Subject  *struct {
			Kind string `json:"kind"`
			ID   string `json:"id"`
		} `json:"subject"`
	} `json:"diagnostic"`
	Sources []struct {
		ArtifactPath string `json:"artifactPath"`
		Range        struct {
			Start struct {
				Offset int `json:"offset"`
			} `json:"start"`
			End struct {
				Offset int `json:"offset"`
			} `json:"end"`
		} `json:"range"`
	} `json:"sources"`
}

// A ring of decisions is reported by validate, as a warning: the tables are
// readable, and what they say is that the chain has no first decision, so
// validate still exits successfully.
func TestValidateReportsADecisionCycle(t *testing.T) {
	root := decisionTableWorkspace(t, decisionCycleSource)
	var out bytes.Buffer
	code, err := validateWorkspaceJSON(&out, root)
	if err != nil {
		t.Fatalf("validate: %v", err)
	}
	var report struct {
		OK          bool                 `json:"ok"`
		Diagnostics []validateDiagnostic `json:"diagnostics"`
	}
	if err := json.Unmarshal(out.Bytes(), &report); err != nil {
		t.Fatalf("%v: %s", err, &out)
	}
	if !report.OK || code != 0 {
		t.Fatalf("ok=%v code=%d, want the readable tables to pass with a warning: %s", report.OK, code, &out)
	}
	var cycle *validateDiagnostic
	for i := range report.Diagnostics {
		if report.Diagnostics[i].Diagnostic.Code == "DECISION_CYCLE" {
			cycle = &report.Diagnostics[i]
			break
		}
	}
	if cycle == nil {
		t.Fatalf("no DECISION_CYCLE was reported: %s", &out)
	}
	if cycle.Diagnostic.Severity != "warning" {
		t.Fatalf("severity = %q, want a warning: the tables are readable", cycle.Diagnostic.Severity)
	}
	if cycle.Diagnostic.Subject == nil || cycle.Diagnostic.Subject.ID != "sales.rate" {
		t.Fatalf("subject = %+v, want sales.rate", cycle.Diagnostic.Subject)
	}
	if !strings.Contains(cycle.Diagnostic.Message, "sales.rate_for_amount") ||
		!strings.Contains(cycle.Diagnostic.Message, "sales.rate") {
		t.Fatalf("message = %q, want it to name both decisions", cycle.Diagnostic.Message)
	}
	// The finding points at the words the author wrote for the order, one per
	// step of the ring.
	if len(cycle.Sources) != 2 {
		t.Fatalf("sources = %d, want the two orders of the ring", len(cycle.Sources))
	}
	document, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(decisionCycleDocument)))
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"sales.rate_for_amount", "sales.rate"}
	for i, source := range cycle.Sources {
		if source.ArtifactPath != decisionCycleDocument {
			t.Fatalf("source %d path = %q, want %q", i, source.ArtifactPath, decisionCycleDocument)
		}
		got := string(document[source.Range.Start.Offset:source.Range.End.Offset])
		if got != want[i] {
			t.Fatalf("source %d points at %q, want %q", i, got, want[i])
		}
	}
}
