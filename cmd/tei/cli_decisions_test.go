package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// These tests run the `decisions` command on a Workspace that states decision
// tables and compare the listing with what the tables say. The expected rows,
// inputs and findings are written here from the tables.

const decisionsManifest = "workspace: decisions_test\nformatVersion: 1\nsources:\n  - semantic\n" +
	"languages:\n  - tei.authoring/v1\n"

const decisionsNative = `namespace sales

data Order {
    attribute member_class type std.text
    attribute purchase_amount type std.decimal
}
`

const decisionsOperators = "```tei\nnamespace sales\n\n" +
	"operator rate:\n" +
	"  takes member_class: text\n" +
	"  takes purchase_amount: number\n" +
	"```\n"

const decisionsCoveredTable = `<!-- tei: decision of sales.rate unique -->
| member_class | purchase_amount | answer |
| --- | --- | --- |
| "standard" | 0 ..< 10000 | 0 |
| "standard" | 10000 .. | 5 |
| "premium" | 0 .. | 10 |
`

const decisionsOverlapTable = `<!-- tei: decision of sales.rate unique -->
| member_class | purchase_amount | answer |
| --- | --- | --- |
| "standard" | 0 ..< 5000 | 0 |
| "standard" | 4000 ..< 10000 | 5 |
`

func decisionsWorkspace(t *testing.T, tables string) string {
	t.Helper()
	root := t.TempDir()
	files := map[string]string{
		"tei.workspace.yaml":              decisionsManifest,
		"semantic/sales/order.tei":        decisionsNative,
		"semantic/sales/operators.tei.md": decisionsOperators,
		"semantic/sales/decisions.tei.md": tables,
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

func TestDecisionsConcurrentCallsUseTheirOwnOutput(t *testing.T) {
	covered := decisionsWorkspace(t, decisionsCoveredTable)
	overlap := decisionsWorkspace(t, decisionsOverlapTable)
	for _, tc := range []struct {
		name string
		root string
		want string
	}{
		{name: "covered", root: covered, want: `"premium"`},
		{name: "overlap", root: overlap, want: `4000`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var out bytes.Buffer
			code, err := runDecisionsCommandLine([]string{"-workspace", tc.root}, &out)
			if err != nil || code != 0 || !strings.Contains(out.String(), tc.want) {
				t.Fatalf("code = %d, err = %v, output = %q, want %q", code, err, out.String(), tc.want)
			}
		})
	}
}

// decisionsJSON is the JSON the command prints.
type decisionsJSON struct {
	Decisions []struct {
		Operator  string `json:"operator"`
		File      string `json:"file"`
		HitPolicy string `json:"hitPolicy"`
		Inputs    []struct {
			Name string `json:"name"`
			Type string `json:"type"`
		} `json:"inputs"`
		Rows []struct {
			Row        int      `json:"row"`
			Conditions []string `json:"conditions"`
			Answer     string   `json:"answer"`
		} `json:"rows"`
		Findings []struct {
			Kind      string   `json:"kind"`
			Decisions []string `json:"decisions"`
			Message   string   `json:"message"`
			Witness   string   `json:"witness"`
			Rows      []int    `json:"rows"`
		} `json:"findings"`
	} `json:"decisions"`
}

func runDecisions(t *testing.T, root string, args ...string) (int, decisionsJSON, string) {
	t.Helper()
	var out bytes.Buffer
	code, err := runDecisionsCommandLine(append([]string{"-workspace", root, "-format", "json"}, args...), &out)
	if err != nil {
		t.Fatalf("decisions: %v", err)
	}
	var report decisionsJSON
	if code == 0 {
		if err := json.Unmarshal(out.Bytes(), &report); err != nil {
			t.Fatalf("%v: %s", err, &out)
		}
	}
	return code, report, out.String()
}

// The listing names each decision, the inputs it reads, the rows as the table
// states them, and the answers. The expected values are written from the table.
func TestDecisionsListsTheTableAsWritten(t *testing.T) {
	root := decisionsWorkspace(t, decisionsCoveredTable)
	code, report, out := runDecisions(t, root)
	if code != 0 {
		t.Fatalf("code=%d out=%s", code, out)
	}
	if len(report.Decisions) != 1 {
		t.Fatalf("decisions = %d, want 1", len(report.Decisions))
	}
	decision := report.Decisions[0]
	if decision.Operator != "sales.rate" {
		t.Fatalf("operator = %q, want sales.rate", decision.Operator)
	}
	if decision.HitPolicy != "unique" {
		t.Fatalf("hit policy = %q, want unique", decision.HitPolicy)
	}
	if len(decision.Inputs) != 2 {
		t.Fatalf("inputs = %d, want 2", len(decision.Inputs))
	}
	if decision.Inputs[0].Name != "member_class" || decision.Inputs[0].Type != "text" {
		t.Fatalf("first input = %+v, want member_class as text", decision.Inputs[0])
	}
	if decision.Inputs[1].Name != "purchase_amount" || decision.Inputs[1].Type != "number" {
		t.Fatalf("second input = %+v, want purchase_amount as number", decision.Inputs[1])
	}
	if len(decision.Rows) != 3 {
		t.Fatalf("rows = %d, want 3", len(decision.Rows))
	}
	wantAnswers := []string{"0", "5", "10"}
	for i, row := range decision.Rows {
		if row.Row != i+1 {
			t.Fatalf("row %d is numbered %d", i, row.Row)
		}
		if row.Answer != wantAnswers[i] {
			t.Fatalf("row %d answer = %q, want %q", i+1, row.Answer, wantAnswers[i])
		}
		if len(row.Conditions) != 2 {
			t.Fatalf("row %d has %d conditions, want 2", i+1, len(row.Conditions))
		}
		if !strings.Contains(row.Conditions[0], "member_class") {
			t.Fatalf("row %d first condition = %q, want it to name member_class", i+1, row.Conditions[0])
		}
	}
}

// A decision the analysis can fault is listed with the finding and the record
// it is about, so a reader sees the overlap without running anything.
func TestDecisionsListsAFindingWithItsRecord(t *testing.T) {
	root := decisionsWorkspace(t, decisionsOverlapTable)
	code, report, out := runDecisions(t, root)
	if code != 0 {
		t.Fatalf("code=%d out=%s", code, out)
	}
	if len(report.Decisions) != 1 {
		t.Fatalf("decisions = %d, want 1", len(report.Decisions))
	}
	findings := report.Decisions[0].Findings
	if len(findings) == 0 {
		t.Fatalf("no finding was listed for a table with an overlap")
	}
	var overlap bool
	for _, finding := range findings {
		if finding.Kind != "overlap" {
			continue
		}
		overlap = true
		if !strings.Contains(finding.Message, "row 1 and row 2") {
			t.Fatalf("message = %q, want it to name both rows", finding.Message)
		}
		if finding.Witness == "" {
			t.Fatalf("the overlap has no witness record")
		}
		if len(finding.Rows) != 2 {
			t.Fatalf("rows = %v, want the two rows", finding.Rows)
		}
	}
	if !overlap {
		t.Fatalf("findings = %+v, want an overlap", findings)
	}
}

// The text form names the inputs, the rows and the findings, so a business
// reader can read the decision without a JSON parser.
func TestDecisionsTextFormReadsAsTheTable(t *testing.T) {
	root := decisionsWorkspace(t, decisionsCoveredTable)
	var out bytes.Buffer
	code, err := runDecisionsCommandLine([]string{"-workspace", root}, &out)
	if err != nil {
		t.Fatalf("decisions: %v", err)
	}
	if code != 0 {
		t.Fatalf("code = %d", code)
	}
	text := out.String()
	for _, want := range []string{
		"sales.rate",
		"reads member_class: text",
		"reads purchase_amount: number",
		"row 1",
		"answer 0",
		"answer 5",
		"answer 10",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("the text form does not contain %q:\n%s", want, text)
		}
	}
}

// The Markdown form is a page a business reader shares: it names the decision,
// its rows and the findings, and it says what a missing finding means.
func TestDecisionsMarkdownFormIsAPageForABusinessReader(t *testing.T) {
	root := decisionsWorkspace(t, decisionsCoveredTable)
	var out bytes.Buffer
	code, err := runDecisionsCommandLine([]string{"-workspace", root, "-format", "markdown"}, &out)
	if err != nil {
		t.Fatalf("decisions: %v", err)
	}
	if code != 0 {
		t.Fatalf("code = %d", code)
	}
	page := out.String()
	for _, want := range []string{
		"# sales.rate",
		"`unique`",
		"## 読む値",
		"## 判定表",
		"## 検査結果",
		"| 1 |",
		"| 3 |",
		"10",
	} {
		if !strings.Contains(page, want) {
			t.Fatalf("the Markdown page does not contain %q:\n%s", want, page)
		}
	}
}

// A format the command does not write is refused, and the message names the
// ones it does.
func TestDecisionsRefusesAnUnknownFormat(t *testing.T) {
	root := decisionsWorkspace(t, decisionsCoveredTable)
	var out bytes.Buffer
	code, err := runDecisionsCommandLine([]string{"-workspace", root, "-format", "csv"}, &out)
	if err == nil || code == 0 {
		t.Fatalf("code = %d err = %v, want a refusal", code, err)
	}
	if !strings.Contains(err.Error(), "csv") {
		t.Fatalf("message = %q, want it to name the format asked for", err.Error())
	}
}

// A decision the caller names that the Workspace does not state is refused, and
// the message names the decision asked for.
func TestDecisionsRefusesAnUnknownDecision(t *testing.T) {
	root := decisionsWorkspace(t, decisionsCoveredTable)
	var out bytes.Buffer
	code, err := runDecisionsCommandLine([]string{"-workspace", root, "-operator", "sales.unknown"}, &out)
	if err == nil || code == 0 {
		t.Fatalf("code = %d err = %v, want a refusal", code, err)
	}
	if !strings.Contains(err.Error(), "sales.unknown") {
		t.Fatalf("message = %q, want it to name the unknown decision", err.Error())
	}
}

// Naming one decision lists only that decision.
func TestDecisionsListsOnlyTheNamedDecision(t *testing.T) {
	// Two operators, two tables.
	const operators = "```tei\nnamespace sales\n\n" +
		"operator rate:\n  takes purchase_amount: number\n\n" +
		"operator band:\n  takes member_class: text\n```\n"
	const tables = `<!-- tei: decision of sales.rate unique -->
| purchase_amount | answer |
| --- | --- |
| 0 ..< 10000 | 0 |

<!-- tei: decision of sales.band unique -->
| member_class | answer |
| --- | --- |
| "standard" | 0 |
`
	root := decisionsWorkspace(t, tables)
	// Replace the operator source with the two operators the tables name.
	if err := os.WriteFile(filepath.Join(root, "semantic", "sales", "operators.tei.md"), []byte(operators), 0o644); err != nil {
		t.Fatal(err)
	}
	code, report, out := runDecisions(t, root)
	if code != 0 {
		t.Fatalf("code=%d out=%s", code, out)
	}
	if len(report.Decisions) != 2 {
		t.Fatalf("decisions = %d, want 2", len(report.Decisions))
	}
	code, report, _ = runDecisions(t, root, "-operator", "sales.band")
	if code != 0 {
		t.Fatalf("code=%d", code)
	}
	if len(report.Decisions) != 1 || report.Decisions[0].Operator != "sales.band" {
		t.Fatalf("decisions = %+v, want only sales.band", report.Decisions)
	}
}

// The Mermaid form draws the decisions and their inputs, so a reader can open
// the shape of the model in any Markdown viewer.
func TestDecisionsMermaidFormDrawsTheModel(t *testing.T) {
	root := decisionsWorkspace(t, decisionsCoveredTable)
	var out bytes.Buffer
	code, err := runDecisionsCommandLine([]string{"-workspace", root, "-format", "mermaid"}, &out)
	if err != nil {
		t.Fatalf("decisions: %v", err)
	}
	if code != 0 {
		t.Fatalf("code = %d", code)
	}
	page := out.String()
	for _, want := range []string{
		"## 決定グラフ",
		"```mermaid",
		"flowchart LR",
		"sales.rate",
		"member_class",
		"purchase_amount",
		"-->",
		"この図は表が述べた構造の写しです",
	} {
		if !strings.Contains(page, want) {
			t.Fatalf("the Mermaid form does not contain %q:\n%s", want, page)
		}
	}
	// The diagram does not draw rows or answers: it is the structure.
	for _, notWant := range []string{"answer=| 0 |", "行 1"} {
		if strings.Contains(page, notWant) {
			t.Fatalf("the diagram names a row or an answer %q:\n%s", notWant, page)
		}
	}
}

// A format the command does not write is refused, and the message names the
// ones it does.
func TestDecisionsRefusesAnUnknownFormatForMermaid(t *testing.T) {
	root := decisionsWorkspace(t, decisionsCoveredTable)
	var out bytes.Buffer
	code, err := runDecisionsCommandLine([]string{"-workspace", root, "-format", "graphviz"}, &out)
	if err == nil || code == 0 {
		t.Fatalf("code = %d err = %v, want a refusal", code, err)
	}
	if !strings.Contains(err.Error(), "mermaid") {
		t.Fatalf("message = %q, want it to name the formats it writes", err.Error())
	}
}
