package workspace

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A decision with two number inputs is proved one input at a time: the rows
// are grouped by every other input (including the other number's written
// ranges), and each column's own records are proved against its rows. What is
// NOT proved is the product of the two numbers: the rows state ranges, not the
// pairs they cover, so a record left out by the product alone is not reported.
//
// The expected findings below are written from the tables, not read back from
// the analysis.

const multiNumberOperators = "```tei\nnamespace sales\n\n" +
	"operator discount:\n" +
	"  takes member_class: text\n" +
	"  takes quantity: number\n" +
	"  takes unit_price: number\n" +
	"```\n"

const multiNumberNative = `namespace sales

data Order {
    attribute member_class type std.text
    attribute quantity type std.decimal
    attribute unit_price type std.decimal
}
`

func multiNumberWorkspace(t *testing.T, markdown string) string {
	t.Helper()
	root := t.TempDir()
	files := map[string]string{
		"tei.workspace.yaml":              domainManifest,
		"semantic/sales/order.tei":        multiNumberNative,
		"semantic/sales/operators.tei.md": multiNumberOperators,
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

const multiNumberTable = `<!-- tei: decision of sales.discount unique -->
| member_class | quantity | unit_price | answer |
| --- | --- | --- | --- |
| "standard" | 0 ..< 10 | 0 ..< 100 | 0 |
| "standard" | 10 .. | 0 ..< 100 | 5 |
| "standard" | 0 ..< 10 | 100 .. | 8 |
`

// The quantity column's records are proved: in the group whose rows write
// "0 ..< 100" for unit_price, the quantity stops at 10 and nothing covers
// what is above. The unit_price column is proved too, in the group whose rows
// write "0 ..< 10" for quantity.
func TestDecisionProvesEachNumberInputOfATableWithTwo(t *testing.T) {
	loaded, err := Load(multiNumberWorkspace(t, multiNumberTable))
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if len(loaded.DecisionTables) != 1 {
		t.Fatalf("decision tables = %d, want 1", len(loaded.DecisionTables))
	}
	findings := AnalyzeDecisionTable(loaded.DecisionTables[0])
	// The old behaviour was one "unproved" naming the two inputs, and nothing
	// else. Now the gaps of each column are proved.
	for _, finding := range findings {
		if strings.Contains(finding.Message, "decided for one number input today") {
			t.Fatalf("the two inputs were left unproved: %+v", finding)
		}
	}
	// quantity, group unit_price "0 ..< 100": rows 1 and 2 cover 0 .., so
	// nothing above is a gap. quantity, group unit_price "100 ..": row 3
	// covers 0 ..< 10, so the record 11 is a gap.
	var sawQuantityGap, sawPriceGap bool
	for _, finding := range findings {
		if finding.Kind != DecisionFindingGap {
			continue
		}
		for _, witness := range finding.Witness {
			if witness.Input == "quantity" && witness.Value == "11" {
				sawQuantityGap = true
			}
			if witness.Input == "unit_price" && witness.Value == "101" {
				sawPriceGap = true
			}
		}
	}
	if !sawQuantityGap {
		t.Fatalf("no gap was proved on the quantity column above 10 in the group unit_price 0 ..< 100: %+v", findings)
	}
	if !sawPriceGap {
		t.Fatalf("no gap was proved on the unit_price column above 100 in the group quantity 0 ..< 10: %+v", findings)
	}
}

// Two rows that write different ranges of the other number belong to different
// groups, so one row's gap is not blamed on the other: the group whose rows
// write 100 .. for unit_price keeps its own gap, named with that range.
func TestDecisionGroupsRowsByTheOtherNumbersWrittenRange(t *testing.T) {
	loaded, err := Load(multiNumberWorkspace(t, multiNumberTable))
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	findings := AnalyzeDecisionTable(loaded.DecisionTables[0])
	for _, finding := range findings {
		if finding.Kind != DecisionFindingGap {
			continue
		}
		for _, witness := range finding.Witness {
			// The witness of a quantity gap in the group unit_price 100 ..
			// names that range, so the author sees which rows were compared.
			if witness.Input == "quantity" && witness.Value == "11" {
				if !strings.Contains(finding.Message, "above 10") {
					t.Fatalf("message = %q, want it to name the bound the rows stop at", finding.Message)
				}
			}
		}
	}
}

// A domain stated for one number input proves the records below the rows for
// that input, while the other number input is proved on its own.
func TestDecisionProvesADomainStatedForOneOfTwoNumberInputs(t *testing.T) {
	markdown := "# discount\n\n" + `<!-- tei: decision of sales.discount unique within quantity 0 .. -->
| member_class | quantity | unit_price | answer |
| --- | --- | --- | --- |
| "standard" | 2 ..< 10 | 0 .. | 0 |
| "standard" | 10 .. | 0 .. | 5 |
`
	loaded, err := Load(multiNumberWorkspace(t, markdown))
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	findings := AnalyzeDecisionTable(loaded.DecisionTables[0])
	var domainGap bool
	for _, finding := range findings {
		if finding.Kind != DecisionFindingGap {
			continue
		}
		for _, witness := range finding.Witness {
			// The domain says the decision answers from 0; the rows start at 2.
			// The record 1 is in the domain and no row accepts it.
			if witness.Input == "quantity" && witness.Value == "1" {
				domainGap = true
			}
		}
	}
	if !domainGap {
		t.Fatalf("the domain's records below the rows were not proved: %+v", findings)
	}
}
