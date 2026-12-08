package workspace

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A decision may state the records it answers for:
//
//	<!-- tei: decision of sales.rate unique within purchase_amount 0 .. -->
//
// This file fixes what that statement proves. The expected findings are written
// here from the table and the domain, not read back from the analysis.

const domainManifest = "workspace: decision_domain_test\nformatVersion: 1\nsources:\n  - semantic\n" +
	"languages:\n  - tei.authoring/v1\n"

const domainNative = `namespace sales

data Order {
    attribute member_class type std.text
    attribute purchase_amount type std.decimal

    relation lines to sales.order_line many
}

data OrderLine {
    attribute quantity type std.decimal
}
`

const domainOperators = "```tei\nnamespace sales\n\n" +
	"operator rate:\n" +
	"  takes purchase_amount: number\n\n" +
	"operator rate_by_class:\n" +
	"  takes member_class: text\n" +
	"  takes purchase_amount: number\n" +
	"```\n"

func domainWorkspace(t *testing.T, markdown string) string {
	t.Helper()
	root := t.TempDir()
	files := map[string]string{
		"tei.workspace.yaml":              domainManifest,
		"semantic/sales/order.tei":        domainNative,
		"semantic/sales/operators.tei.md": domainOperators,
		"semantic/sales/decisions.tei.md": markdown,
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

// The mark's bound is read and kept, so a reader can see the domain the
// decision claims in the table's own words.
func TestDecisionReadsTheDomainTheMarkStates(t *testing.T) {
	markdown := "# discount\n\n" + `<!-- tei: decision of sales.rate unique within purchase_amount 0 .. -->
| purchase_amount | answer |
| --- | --- |
| 0 .. | 0 |
`
	loaded, err := Load(domainWorkspace(t, markdown))
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if len(loaded.DecisionTables) != 1 {
		t.Fatalf("decision tables = %d, want 1", len(loaded.DecisionTables))
	}
	table := loaded.DecisionTables[0]
	if len(table.Domains) != 1 {
		t.Fatalf("domains = %d, want 1", len(table.Domains))
	}
	domain := table.Domains[0]
	if got, want := domain.Input, "purchase_amount"; got != want {
		t.Fatalf("domain input = %q, want %q", got, want)
	}
	if got, want := domain.Written, "0 .."; got != want {
		t.Fatalf("domain written = %q, want %q", got, want)
	}
	if domain.Range.Lower == nil || domain.Range.Lower.RatString() != "0" {
		t.Fatalf("domain lower = %v, want 0", domain.Range.Lower)
	}
	if domain.Range.Upper != nil {
		t.Fatalf("domain upper = %v, want none", domain.Range.Upper)
	}
}

// The domain lets the analysis prove the part below the rows' lowest bound,
// which it leaves alone when no domain is stated. The expected witness is 1:
// the domain starts at 0 and the rows start at 2.
func TestDecisionDomainProvesTheRecordsBelowTheRows(t *testing.T) {
	markdown := "# discount\n\n" + `<!-- tei: decision of sales.rate unique within purchase_amount 0 .. -->
| purchase_amount | answer |
| --- | --- |
| 2 .. | 0 |
`
	loaded, err := Load(domainWorkspace(t, markdown))
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	findings := AnalyzeDecisionTable(loaded.DecisionTables[0])
	var gaps []DecisionFinding
	for _, finding := range findings {
		if finding.Kind == DecisionFindingGap {
			gaps = append(gaps, finding)
		}
	}
	if len(gaps) != 1 {
		t.Fatalf("gaps = %d (%+v), want the one record between the domain and the rows", len(gaps), findings)
	}
	if len(gaps[0].Witness) != 1 {
		t.Fatalf("witness = %v, want one value", gaps[0].Witness)
	}
	if got, want := gaps[0].Witness[0].Value, "1"; got != want {
		t.Fatalf("witness = %q, want the record %q", got, want)
	}
	if !strings.Contains(gaps[0].Message, "0") || !strings.Contains(gaps[0].Message, "2") {
		t.Fatalf("message = %q, want it to state the domain's start and the rows' start", gaps[0].Message)
	}
}

// Without a domain the analysis says nothing below the rows: the expected
// result is no gap, because the business stated no scope there.
func TestDecisionWithoutADomainProvesNothingBelowTheRows(t *testing.T) {
	markdown := "# discount\n\n" + `<!-- tei: decision of sales.rate unique -->
| purchase_amount | answer |
| --- | --- |
| 2 .. | 0 |
`
	loaded, err := Load(domainWorkspace(t, markdown))
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	for _, finding := range AnalyzeDecisionTable(loaded.DecisionTables[0]) {
		if finding.Kind == DecisionFindingGap {
			t.Fatalf("gap %+v was reported; no domain states that a record below 2 is in scope", finding)
		}
	}
}

// A domain that starts at or after the rows' lowest bound adds nothing: the
// rows already speak there, and the finding would name a defect twice.
func TestDecisionDomainAtOrAfterTheRowsProvesNothingNew(t *testing.T) {
	markdown := "# discount\n\n" + `<!-- tei: decision of sales.rate unique within purchase_amount 2 .. -->
| purchase_amount | answer |
| --- | --- |
| 2 .. | 0 |
`
	loaded, err := Load(domainWorkspace(t, markdown))
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	for _, finding := range AnalyzeDecisionTable(loaded.DecisionTables[0]) {
		if finding.Kind == DecisionFindingGap {
			t.Fatalf("gap %+v was reported; the domain starts where the rows start", finding)
		}
	}
}

// A domain on an input the table does not read, and a domain on a text input,
// are refused at the mark: the first says nothing about the records the table
// answers, and the second writes an order on a kind that has none.
func TestDecisionRefusesADomainItCannotUse(t *testing.T) {
	cases := []struct {
		name string
		mark string
		want string
	}{
		{
			"an input the table does not read",
			`<!-- tei: decision of sales.rate unique within quantity 0 .. -->`,
			"has no column for it",
		},
		{
			"a text input",
			`<!-- tei: decision of sales.rate_by_class unique within member_class 0 .. -->`,
			"only a number has an order to bound",
		},
		{
			"the same input twice",
			`<!-- tei: decision of sales.rate unique within purchase_amount 0 .. within purchase_amount 2 .. -->`,
			"more than once",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var table string
			if strings.Contains(tc.mark, "rate_by_class") {
				table = tc.mark + "\n| member_class | purchase_amount | answer |\n| --- | --- | --- |\n| \"standard\" | 0 .. | 0 |\n"
			} else {
				table = tc.mark + "\n| purchase_amount | answer |\n| --- | --- |\n| 0 .. | 0 |\n"
			}
			markdown := "# discount\n\n" + table
			_, err := Load(domainWorkspace(t, markdown))
			if err == nil {
				t.Fatalf("the domain was accepted")
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("message = %q, want it to contain %q", err.Error(), tc.want)
			}
		})
	}
}
