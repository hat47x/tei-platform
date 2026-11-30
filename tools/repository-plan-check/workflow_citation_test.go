// This file checks that a document does not point a reader at a CI workflow by
// line number.
//
// docs/postgres-local-suites.md re-creates a workflow step by step and cited it
// by line ("workflow の `:297` 付近") in 8 places. Measured on 2026-12-01, every
// one of those numbers had already drifted by 2 lines: the workflow gained
// lines above them (the step names moved from 297 to 299, from 347 to 349, and
// so on). A drift of two lines usually still lands the reader near the step,
// which is why nobody noticed, but the same mechanism sends them somewhere else
// entirely once the number is stale enough — and the text still reads as
// authoritative.
//
// Naming the step ("workflow の「実PostgreSQLの試験を実行」ステップ") survives an edit
// above it. The check therefore fails on a line-number citation and checks that
// each step named in the document is a step the workflow carries.
//
// What it does not do: it does not read citations in other documents, and it
// cannot tell whether the doc's claim about a step is right.
package plancheck

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// workflowLineNumberCitationRe finds a citation of a workflow by line number:
// the word `workflow` followed, later in the same line, by a code span holding
// `:NNN` or `:NNN-MMM`.
var workflowLineNumberCitationRe = regexp.MustCompile("workflow[^`\n]*?`:\\d+(?:-\\d+)?`")

// workflowStepNameCitationRe finds a citation that names the step:
// `workflow の「STEP NAME」ステップ`.
var workflowStepNameCitationRe = regexp.MustCompile("workflow[^`\n]*?「([^」]+)」ステップ")

// workflowLineNumberCitations returns the 1-based line numbers of a document
// that cite a workflow by line number.
func workflowLineNumberCitations(text string) []int {
	var lines []int
	for i, line := range strings.Split(strings.ReplaceAll(text, "\r", ""), "\n") {
		if workflowLineNumberCitationRe.MatchString(line) {
			lines = append(lines, i+1)
		}
	}
	return lines
}

// citedStepNames returns the step names a document cites by name.
func citedStepNames(text string) []string {
	var names []string
	for _, m := range workflowStepNameCitationRe.FindAllStringSubmatch(
		strings.ReplaceAll(text, "\r", ""), -1) {
		if name := strings.TrimSpace(m[1]); name != "" {
			names = append(names, name)
		}
	}
	return names
}

// docThatCitesTheWorkflow is the document this check reads. Keeping it a single
// constant states the scope: one procedure document, one workflow.
const docThatCitesTheWorkflow = "docs/postgres-local-suites.md"

// theWorkflowTheDocCites is the workflow that document re-creates.
const theWorkflowTheDocCites = ".github/workflows/tei-postgres-unrun-suites-ci.yml"

// TestDocumentsCiteWorkflowStepsByNameNotByLineNumber reports a line-number
// citation, and a step name the workflow does not carry.
func TestDocumentsCiteWorkflowStepsByNameNotByLineNumber(t *testing.T) {
	root := filepath.Join("..", "..")
	raw, err := os.ReadFile(filepath.Join(root, docThatCitesTheWorkflow))
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)

	if cited := workflowLineNumberCitations(text); len(cited) > 0 {
		t.Errorf("%s が workflow を行番号で引用している（行 %v）。workflow は手順や試験名を"+
			"足すたびに行が増えるので、番号は黙ってズレる（2026-12-01 の実測では8箇所すべてが"+
			"2行ズレていた）。ステップ名で指すこと", docThatCitesTheWorkflow, cited)
	}

	names := citedStepNames(text)
	if len(names) == 0 {
		t.Fatal("no step names found; a check that reads none would pass by accident")
	}
	workflowRaw, err := os.ReadFile(filepath.Join(root, theWorkflowTheDocCites))
	if err != nil {
		t.Fatal(err)
	}
	workflowText := strings.ReplaceAll(string(workflowRaw), "\r", "")
	for _, name := range names {
		if !strings.Contains(workflowText, name) {
			t.Errorf("%s が名指すステップ「%s」が workflow に無い", docThatCitesTheWorkflow, name)
		}
	}
}

// The check has to fail on the shape it was written for: a line-number
// citation, and only on a citation of a workflow.
func TestLineNumberCitationIsDetected(t *testing.T) {
	cases := []struct {
		line string
		want bool
	}{
		{"workflow の「実PostgreSQLの試験を実行」ステップ（`:297` 付近）と同じコマンドです。", true},
		{"workflow `:199-200` のコメント。", true},
		{"workflow の「実PostgreSQLの試験を実行」ステップと同じコマンドです。", false},
		{"`:297` 付近のステップです。", false},
	}
	for _, c := range cases {
		got := len(workflowLineNumberCitations(c.line)) > 0
		if got != c.want {
			t.Errorf("line %q: detected=%v, want %v", c.line, got, c.want)
		}
	}
}

// A cited step name is read from the same shape the document uses, and the
// check compares it with the workflow's own spelling.
func TestCitedStepNamesAreRead(t *testing.T) {
	text := "- workflow の「実PostgreSQLの試験を実行」ステップ（`:297` 付近）と同じです。\n"
	names := citedStepNames(text)
	if len(names) != 1 || names[0] != "実PostgreSQLの試験を実行" {
		t.Fatalf("names = %v, want the one step name", names)
	}
	if !strings.Contains("- name: 実PostgreSQLの試験を実行", "- name: "+names[0]) {
		t.Fatalf("the workflow spelling does not contain the name")
	}
}
