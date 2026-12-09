package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// These tests run the `decide` command on a Workspace that states one decision
// table, and compare its answer with what the table says for a record the test
// writes. The expected answers are written here from the table, not from the
// command's output.

const decideManifest = "workspace: decide_test\nformatVersion: 1\nsources:\n  - semantic\n" +
	"languages:\n  - tei.authoring/v1\n"

const decideNative = `namespace sales

data Order {
    attribute member_class type std.text
    attribute purchase_amount type std.decimal
}
`

const decideOperators = "```tei\nnamespace sales\n\n" +
	"operator rate:\n" +
	"  takes member_class: text\n" +
	"  takes purchase_amount: number\n" +
	"```\n"

const decideTable = `<!-- tei: decision of sales.rate unique -->
| member_class | purchase_amount | answer |
| --- | --- | --- |
| "standard" | 0 ..< 10000 | 0 |
| "standard" | 10000 .. | 5 |
| "premium" | 0 .. | 10 |
`

func decideWorkspace(t *testing.T, table string) string {
	t.Helper()
	root := t.TempDir()
	files := map[string]string{
		"tei.workspace.yaml":              decideManifest,
		"semantic/sales/order.tei":        decideNative,
		"semantic/sales/operators.tei.md": decideOperators,
		"semantic/sales/decision.tei.md":  table,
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

// The command prints the reasons, so a caller can check the answer without
// running the table again. The expected reasons are written here from the
// table: for a standard member buying 5000, only row 1 applies.
func TestDecidePrintsWhyEachRowDoesNotApply(t *testing.T) {
	root := decideWorkspace(t, decideTable)
	code, report := runDecide(t, root, "sales.rate", "member_class=standard,purchase_amount=5000")
	if code != 0 {
		t.Fatalf("code = %d, want 0", code)
	}
	if len(report.Reasons) != 3 {
		t.Fatalf("reasons = %d, want one per row", len(report.Reasons))
	}
	wantApplies := []bool{true, false, false}
	for i, reason := range report.Reasons {
		if reason.Row != i+1 {
			t.Fatalf("reason %d is for row %d, want %d", i, reason.Row, i+1)
		}
		if reason.Applies != wantApplies[i] {
			t.Fatalf("row %d applies = %v, want %v", reason.Row, reason.Applies, wantApplies[i])
		}
		if len(reason.Conditions) != 2 {
			t.Fatalf("row %d has %d conditions, want 2", reason.Row, len(reason.Conditions))
		}
	}
	// Row 2 does not apply because the amount is below its range, and the reason
	// states the condition and the value so the caller can see why.
	amount := report.Reasons[1].Conditions[1]
	if amount.Input != "purchase_amount" {
		t.Fatalf("second condition of row 2 is %q, want purchase_amount", amount.Input)
	}
	if amount.Matched {
		t.Fatalf("row 2's amount condition matched 5000, want not matched")
	}
	if amount.Held != "5000" {
		t.Fatalf("held value = %q, want 5000", amount.Held)
	}
}

// decideReport is the JSON the command prints.
type decideReport struct {
	Operator string   `json:"operator"`
	File     string   `json:"file"`
	Outcome  string   `json:"outcome"`
	Row      int      `json:"row"`
	Answer   string   `json:"answer"`
	Rows     []int    `json:"rows"`
	Missing  []string `json:"missing"`
	Unread   []string `json:"unread"`
	Reasons  []struct {
		Row        int  `json:"row"`
		Applies    bool `json:"applies"`
		Conditions []struct {
			Input   string `json:"input"`
			Stated  string `json:"stated"`
			Held    string `json:"held"`
			Matched bool   `json:"matched"`
		} `json:"conditions"`
	} `json:"reasons"`
}

func runDecide(t *testing.T, root, operator, values string) (int, decideReport) {
	t.Helper()
	var out bytes.Buffer
	code, err := runDecideCommandLine([]string{
		"-workspace", root, "-operator", operator, "-values", values, "-format", "json",
	}, &out)
	if err != nil {
		t.Fatalf("decide: %v", err)
	}
	var report decideReport
	if code == 0 {
		report = decodeDecideResult(t, out.Bytes())
	}
	return code, report
}

// A record the table answers is answered with the row and the answer the row
// states. The boundary 10000 belongs to the second row, not the first.
func TestDecidePrintsTheRowAndAnswerForARecord(t *testing.T) {
	root := decideWorkspace(t, decideTable)
	cases := []struct {
		name   string
		values string
		row    int
		answer string
	}{
		{"below the boundary", "member_class=standard,purchase_amount=9999", 1, "0"},
		{"at the boundary", "member_class=standard,purchase_amount=10000", 2, "5"},
		{"premium at zero", "member_class=premium,purchase_amount=0", 3, "10"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			code, report := runDecide(t, root, "sales.rate", tc.values)
			if code != 0 {
				t.Fatalf("code = %d, want 0", code)
			}
			if got, want := report.Outcome, "matched"; got != want {
				t.Fatalf("outcome = %q, want %q", got, want)
			}
			if report.Row != tc.row {
				t.Fatalf("row = %d, want %d", report.Row, tc.row)
			}
			if got := report.Answer; got != tc.answer {
				t.Fatalf("answer = %q, want %q", got, tc.answer)
			}
			if got, want := report.Operator, "sales.rate"; got != want {
				t.Fatalf("operator = %q, want %q", got, want)
			}
		})
	}
}

// A text is written with its quotes in the table and without them on the
// command line, because the shell removes them. Both forms name the same value.
func TestDecideReadsATextWithOrWithoutQuotes(t *testing.T) {
	root := decideWorkspace(t, decideTable)
	for _, value := range []string{`"standard"`, "standard"} {
		code, report := runDecide(t, root, "sales.rate", "member_class="+value+",purchase_amount=5000")
		if code != 0 {
			t.Fatalf("%s: code = %d, want 0", value, code)
		}
		if got, want := report.Outcome, "matched"; got != want {
			t.Fatalf("%s: outcome = %q, want %q", value, got, want)
		}
	}
}

// A record that holds every value the table reads and matches no row is a real
// no-match, and the command says so without inventing a row.
func TestDecideSaysNoRowApplies(t *testing.T) {
	root := decideWorkspace(t, decideTable)
	code, report := runDecide(t, root, "sales.rate", "member_class=gold,purchase_amount=5000")
	if code != 0 {
		t.Fatalf("code = %d, want 0", code)
	}
	if got, want := report.Outcome, "no-match"; got != want {
		t.Fatalf("outcome = %q, want %q", got, want)
	}
	if report.Row != 0 || report.Answer != "" {
		t.Fatalf("report = %+v, want no row and no answer", report)
	}
}

// A record that holds no value for an input the table reads leaves the
// question open; the command names the input instead of answering.
func TestDecideSaysUndecidedForAnEmptyValue(t *testing.T) {
	root := decideWorkspace(t, decideTable)
	code, report := runDecide(t, root, "sales.rate", "member_class=standard,purchase_amount=null")
	if code != 0 {
		t.Fatalf("code = %d, want 0", code)
	}
	if got, want := report.Outcome, "undecided"; got != want {
		t.Fatalf("outcome = %q, want %q", got, want)
	}
	if len(report.Missing) != 1 || report.Missing[0] != "purchase_amount" {
		t.Fatalf("missing = %v, want [purchase_amount]", report.Missing)
	}
}

// An input the caller did not write is undecided as well: the command does not
// fill it in from a default.
func TestDecideSaysUndecidedForAnInputTheCallerLeftOut(t *testing.T) {
	root := decideWorkspace(t, decideTable)
	code, report := runDecide(t, root, "sales.rate", "member_class=standard")
	if code != 0 {
		t.Fatalf("code = %d, want 0", code)
	}
	if got, want := report.Outcome, "undecided"; got != want {
		t.Fatalf("outcome = %q, want %q", got, want)
	}
	if len(report.Unread) != 1 || report.Unread[0] != "purchase_amount" {
		t.Fatalf("unread = %v, want [purchase_amount]", report.Unread)
	}
}

// A name the decision does not read is refused, and the envelope's message
// lists the names it does read, so a typo lands somewhere the caller can fix.
func TestDecideRefusesANameTheDecisionDoesNotRead(t *testing.T) {
	root := decideWorkspace(t, decideTable)
	var out bytes.Buffer
	code, err := runDecideCommandLine([]string{
		"-workspace", root, "-operator", "sales.rate",
		"-values", "member_class=standard,amount=5000", "-format", "json",
	}, &out)
	if err != nil {
		t.Fatalf("a JSON argument failure must not leave an error for main to print: %v", err)
	}
	if code != 2 {
		t.Fatalf("code = %d, want 2", code)
	}
	failure := assertV1Failure(t, out.Bytes(), decideSchemaVersionLiteral, resultCodeInvalidArgument)
	if !strings.Contains(failure.Error.Message, "amount") || !strings.Contains(failure.Error.Message, "member_class") {
		t.Fatalf("message = %q, want it to name the unknown input and the ones it reads", failure.Error.Message)
	}
}

func TestDecideRefusesDuplicateInput(t *testing.T) {
	root := decideWorkspace(t, decideTable)
	for _, values := range []string{
		"member_class=standard,purchase_amount=9999,purchase_amount=10000",
		"member_class=standard,purchase_amount=10000,purchase_amount=9999",
		"member_class=standard,purchase_amount=9999,purchase_amount=9999",
	} {
		var out bytes.Buffer
		code, err := runDecideCommandLine([]string{
			"-workspace", root, "-operator", "sales.rate", "-values", values, "-format", "json",
		}, &out)
		if err != nil || code != 2 {
			t.Fatalf("values %q: code = %d, err = %v, want exit 2 and the envelope", values, code, err)
		}
		failure := assertV1Failure(t, out.Bytes(), decideSchemaVersionLiteral, resultCodeInvalidArgument)
		if !strings.Contains(failure.Error.Message, "purchase_amount") {
			t.Fatalf("values %q: message = %q, want the duplicate input named", values, failure.Error.Message)
		}
	}
}

func TestDecideRefusesQuotedCommaBeforeBindingAnotherInput(t *testing.T) {
	root := decideWorkspace(t, decideTable)
	var out bytes.Buffer
	code, err := runDecideCommandLine([]string{
		"-workspace", root, "-operator", "sales.rate",
		"-values", `member_class="standard,purchase_amount=10000"`, "-format", "json",
	}, &out)
	if err != nil || code != 2 {
		t.Fatalf("code = %d, err = %v, want exit 2 and the envelope", code, err)
	}
	failure := assertV1Failure(t, out.Bytes(), decideSchemaVersionLiteral, resultCodeInvalidArgument,
		"quoted values containing commas")
	if failure.Error.Code != resultCodeInvalidArgument {
		t.Fatalf("error = %+v", failure.Error)
	}
}

// A decision no table states is refused, and the message lists the decisions the
// Workspace does state.
func TestDecideRefusesADecisionWithNoTable(t *testing.T) {
	root := decideWorkspace(t, decideTable)
	var out bytes.Buffer
	code, err := runDecideCommandLine([]string{
		"-workspace", root, "-operator", "sales.unknown",
		"-values", "member_class=standard", "-format", "json",
	}, &out)
	if err != nil || code != 1 {
		t.Fatalf("code = %d, err = %v, want exit 1 and the envelope", code, err)
	}
	failure := assertV1Failure(t, out.Bytes(), decideSchemaVersionLiteral, resultCodeDecisionNotFound)
	if !strings.Contains(failure.Error.Message, "sales.rate") {
		t.Fatalf("message = %q, want it to name the decision the Workspace states", failure.Error.Message)
	}
}

// The command is read-only: running it does not change the source the table is
// written in.
func TestDecideDoesNotChangeTheSource(t *testing.T) {
	root := decideWorkspace(t, decideTable)
	path := filepath.Join(root, "semantic", "sales", "decision.tei.md")
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if code, _ := runDecide(t, root, "sales.rate", "member_class=standard,purchase_amount=5000"); code != 0 {
		t.Fatalf("code = %d, want 0", code)
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) {
		t.Fatalf("the decision source changed")
	}
}
