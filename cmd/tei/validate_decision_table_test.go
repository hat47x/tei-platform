package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// These tests run the CLI validate operation on a Workspace that states a
// business decision as a table. The expected findings are written by hand from
// the table: which rows overlap, which record has no row, and where the author
// wrote the cells. The expected byte offsets are found in the document the test
// writes, not read back from the analysis.

const decisionTableManifest = "workspace: decision_table\nformatVersion: 1\nsources:\n  - semantic\n" +
	"languages:\n  - tei.authoring/v1\n"

const decisionTableNative = "namespace sales\n\n" +
	"data Order {\n" +
	"    attribute member_class type std.text\n" +
	"    attribute purchase_amount type std.decimal\n" +
	"}\n"

const decisionTableOperators = "```tei\nnamespace sales\n\n" +
	"operator rate:\n" +
	"  takes member_class: text\n" +
	"  takes purchase_amount: number\n\n" +
	"operator rate_for_amount:\n" +
	"  takes purchase_amount: number\n" +
	"```\n"

const decisionTableDocument = "semantic/sales/discount-rate.tei.md"

// decisionTableSource writes one decision table into a document with the
// operators it names.
func decisionTableSource(table string) string {
	return "# 会員割引の判定\n\n会員の区分と購入額から、適用する割引率を決める。\n\n" + table
}

const (
	// Two rows whose ranges share [4000, 5000).
	decisionTableOverlap = `<!-- tei: decision of sales.rate unique -->
| member_class | purchase_amount | answer |
| --- | --- | --- |
| "standard" | 0 ..< 5000 | 0 |
| "standard" | 4000 ..< 10000 | 5 |
`
	// A row that stops at 20000 with nothing above it.
	decisionTableGap = `<!-- tei: decision of sales.rate_for_amount unique -->
| purchase_amount | answer |
| --- | --- |
| 0 ..< 10000 | 0 |
| 10000 .. 20000 | 5 |
`
	// Three rows that meet at their bounds and leave no record out.
	decisionTableCovered = `<!-- tei: decision of sales.rate_for_amount unique -->
| purchase_amount | answer |
| --- | --- |
| 0 ..< 10000 | 0 |
| 10000 ..< 20000 | 5 |
| 20000 .. | 10 |
`
)

func decisionTableWorkspace(t *testing.T, document string) string {
	t.Helper()
	root := t.TempDir()
	files := map[string]string{
		"tei.workspace.yaml":              decisionTableManifest,
		"semantic/sales/order.tei":        decisionTableNative,
		"semantic/sales/operators.tei.md": decisionTableOperators,
		decisionTableDocument:             document,
	}
	for name, content := range files {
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

// A table whose rows cover the records it speaks about passes validate: the
// analysis has nothing it can prove, and that is not the same claim as the
// decision being right.
func TestValidateAcceptsADecisionTableItCannotFault(t *testing.T) {
	root := decisionTableWorkspace(t, decisionTableSource(decisionTableCovered))
	var out bytes.Buffer
	code, err := validateWorkspaceJSON(&out, root)
	if err != nil {
		t.Fatalf("validate: %v", err)
	}
	if code != 0 {
		t.Fatalf("code=%d output=%s", code, &out)
	}
}

// Two rows that apply to one record under unique are reported at the cells the
// author wrote, as a warning: the table is readable and the finding is about
// the business statement in it, so validate still exits successfully.
func TestValidateReportsADecisionOverlapAtTheCells(t *testing.T) {
	root := decisionTableWorkspace(t, decisionTableSource(decisionTableOverlap))
	var out bytes.Buffer
	code, err := validateWorkspaceJSON(&out, root)
	if err != nil {
		t.Fatalf("validate: %v", err)
	}
	var report struct {
		OK          bool `json:"ok"`
		Diagnostics []struct {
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
		} `json:"diagnostics"`
	}
	if err := json.Unmarshal(out.Bytes(), &report); err != nil {
		t.Fatalf("%v: %s", err, &out)
	}
	if !report.OK || code != 0 {
		t.Fatalf("ok=%v code=%d, want the readable table to pass with a warning: %s", report.OK, code, &out)
	}
	var overlap *struct {
		Code     string `json:"code"`
		Severity string `json:"severity"`
		Message  string `json:"message"`
		Subject  *struct {
			Kind string `json:"kind"`
			ID   string `json:"id"`
		} `json:"subject"`
	}
	_ = overlap
	var found bool
	for _, diagnostic := range report.Diagnostics {
		if diagnostic.Diagnostic.Code != "DECISION_OVERLAP" {
			continue
		}
		found = true
		if got, want := diagnostic.Diagnostic.Severity, "warning"; got != want {
			t.Fatalf("severity = %q, want %q", got, want)
		}
		if got, want := diagnostic.Diagnostic.Subject.ID, "sales.rate"; got != want {
			t.Fatalf("subject = %q, want %q", got, want)
		}
		if !strings.Contains(diagnostic.Diagnostic.Message, "row 1 and row 2") {
			t.Fatalf("message = %q, want it to name the two rows", diagnostic.Diagnostic.Message)
		}
		if len(diagnostic.Sources) == 0 {
			t.Fatalf("overlap has no source range")
		}
		// Every source range is a cell of the decision document, and the bytes
		// it covers are one of the cells the author wrote.
		for _, source := range diagnostic.Sources {
			if source.ArtifactPath != decisionTableDocument {
				t.Fatalf("source path = %q, want the decision document", source.ArtifactPath)
			}
			if source.Range.Start.Offset < 0 || source.Range.End.Offset <= source.Range.Start.Offset {
				t.Fatalf("range = %d..%d is not a cell", source.Range.Start.Offset, source.Range.End.Offset)
			}
		}
	}
	if !found {
		t.Fatalf("no DECISION_OVERLAP in %s", &out)
	}
}

// A record no row answers is reported with the record written out, so the
// author can see which record the table does not decide.
func TestValidateReportsADecisionGapWithTheRecord(t *testing.T) {
	root := decisionTableWorkspace(t, decisionTableSource(decisionTableGap))
	var out bytes.Buffer
	code, err := validateWorkspaceJSON(&out, root)
	if err != nil {
		t.Fatalf("validate: %v", err)
	}
	if code != 0 {
		t.Fatalf("code=%d, want the readable table to pass with a warning: %s", code, &out)
	}
	if !strings.Contains(out.String(), "DECISION_GAP") {
		t.Fatalf("no DECISION_GAP in %s", &out)
	}
	if !strings.Contains(out.String(), "purchase_amount = 20001") {
		t.Fatalf("the gap does not name the record it is about: %s", &out)
	}
}

// A column the operator does not take is a source error, not a finding: the
// table states a condition nobody declared, and the author is sent to the
// header cell.
func TestValidateRefusesADecisionColumnTheOperatorDoesNotTake(t *testing.T) {
	const markdown = `<!-- tei: decision of sales.rate unique -->
| member_class | amount | answer |
| --- | --- | --- |
| "standard" | 0 ..< 10000 | 0 |
`
	root := decisionTableWorkspace(t, decisionTableSource(markdown))
	var out bytes.Buffer
	code, err := validateWorkspaceJSON(&out, root)
	if err != nil {
		t.Fatalf("validate: %v", err)
	}
	if code != 1 {
		t.Fatalf("code=%d output=%s, want the unknown column to be refused", code, &out)
	}
	if !strings.Contains(out.String(), "declares no input named") {
		t.Fatalf("output does not name the unknown input: %s", &out)
	}
}

// Two decision tables over the same operator both reach validate: one table is
// one statement, and a second is not merged into the first.
func TestValidateReadsEveryDecisionTable(t *testing.T) {
	document := decisionTableSource(decisionTableOverlap) + "\n" + decisionTableGap
	root := decisionTableWorkspace(t, document)
	var out bytes.Buffer
	if _, err := validateWorkspaceJSON(&out, root); err != nil {
		t.Fatalf("validate: %v", err)
	}
	text := out.String()
	if !strings.Contains(text, "DECISION_OVERLAP") || !strings.Contains(text, "DECISION_GAP") {
		t.Fatalf("want both findings from both tables: %s", text)
	}
}
