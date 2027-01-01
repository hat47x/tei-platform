package workspace

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
)

// A truth input takes two values, so the records a table over truths must
// answer are known: every combination of true and false (#8025). The expected
// findings are written here from the tables, not read back from the analysis.

func truthFindings(t *testing.T, inputs, markdown string) []DecisionFinding {
	t.Helper()
	root := duplicateWorkspace(t, markdown)
	writeDuplicateFixture(t, root, "semantic/sales/operators.tei.md",
		"```tei\nnamespace sales\n\noperator rate:\n"+inputs+"```\n")
	loaded, err := Load(root)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	return AnalyzeDecisionTable(loaded.DecisionTables[0])
}

func TestDecisionOverTruthsIsProvedAgainstEveryCombination(t *testing.T) {
	const (
		twoTruths     = "  takes granted: truth\n  takes in_period: truth\n"
		textAndTruth  = "  takes region: text\n  takes granted: truth\n"
		truthAndRange = "  takes granted: truth\n  takes amount: number\n"
		anyAndTruth   = "  takes code: any\n  takes granted: truth\n"
	)
	for _, test := range []struct {
		name, inputs, policy, table string
		want                        []string
	}{
		{"every combination is written", twoTruths, "unique", `
| granted | in_period | answer |
| --- | --- | --- |
| true | true | 1 |
| true | false | 2 |
| false | true | 3 |
| false | false | 4 |
`, nil},
		{"the order of the rows and columns does not matter", twoTruths, "unique", `
| in_period | granted | answer |
| --- | --- | --- |
| false | false | 4 |
| true | false | 3 |
| true | true | 1 |
| false | true | 2 |
`, nil},
		{"one combination is missing", twoTruths, "unique", `
| granted | in_period | answer |
| --- | --- | --- |
| true | true | 1 |
| true | false | 2 |
| false | false | 4 |
`, []string{"gap granted=false in_period=true rows [1 2 3]"}},
		{"every missing combination is named", twoTruths, "unique", `
| granted | in_period | answer |
| --- | --- | --- |
| true | false | 2 |
`, []string{"gap granted=true in_period=true rows [1]", "gap granted=false in_period=true rows [1]", "gap granted=false in_period=false rows [1]"}},
		{"first has the same records to answer", twoTruths, "first", `
| granted | in_period | answer |
| --- | --- | --- |
| true | true | 1 |
| true | false | 2 |
| false | true | 3 |
`, []string{"gap granted=false in_period=false rows [1 2 3]"}},
		{"a row written twice does not stand for a missing one", twoTruths, "unique", `
| granted | in_period | answer |
| --- | --- | --- |
| true | true | 1 |
| true | true | 1 |
| false | true | 3 |
| false | false | 4 |
`, []string{"duplicate", "gap granted=true in_period=false rows [1 2 3 4]"}},
		{"a text input stays unproved when the truths are complete", textAndTruth, "unique", `
| region | granted | answer |
| --- | --- | --- |
| "east" | true | 1 |
| "east" | false | 2 |
`, []string{"unproved"}},
		{"a truth missing for one written text is a gap beside the unproved text", textAndTruth, "unique", `
| region | granted | answer |
| --- | --- | --- |
| "east" | true | 1 |
| "west" | true | 2 |
| "west" | false | 3 |
`, []string{`gap region="east" granted=false rows [1]`, "unproved"}},
		{"a number input keeps the answer it had", truthAndRange, "unique", `
| granted | amount | answer |
| --- | --- | --- |
| true | 0 .. | 1 |
`, []string{"unproved"}},
		{"an input of any kind keeps the answer it had", anyAndTruth, "unique", `
| code | granted | answer |
| --- | --- | --- |
| "a" | true | 1 |
`, []string{"unproved"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			var got []string
			for _, finding := range truthFindings(t, test.inputs,
				"# rate\n\n<!-- tei: decision of sales.rate "+test.policy+" -->"+test.table) {
				words := []string{string(finding.Kind)}
				if finding.Kind == DecisionFindingGap {
					for _, value := range finding.Witness {
						words = append(words, value.Input+"="+value.Value)
					}
					words = append(words, fmt.Sprint("rows ", finding.Rows))
				}
				got = append(got, strings.Join(words, " "))
			}
			if !reflect.DeepEqual(got, test.want) {
				t.Fatalf("findings = %q, want %q", got, test.want)
			}
		})
	}
}

// Above the limit the combinations are not listed, and the finding says why:
// silence would read as "every combination is written".
func TestDecisionOverTooManyTruthsStaysUnproved(t *testing.T) {
	for _, test := range []struct {
		columns, gaps int
		text          bool
		unproved      []string
	}{
		{columns: 6, gaps: 63},
		{columns: 7, unproved: []string{"7 truth inputs"}},
		{columns: 7, text: true, unproved: []string{"7 truth inputs", "also reads text inputs"}},
	} {
		var inputs, header, rule, row string
		if test.text {
			inputs, header, rule, row = "  takes region: text\n", " region |", " --- |", ` "east" |`
		}
		for i := 0; i < test.columns; i++ {
			inputs += fmt.Sprintf("  takes t%d: truth\n", i)
			header += fmt.Sprintf(" t%d |", i)
			rule += " --- |"
			row += " true |"
		}
		gaps := 0
		var unproved []string
		for _, finding := range truthFindings(t, inputs, "# rate\n\n<!-- tei: decision of sales.rate unique -->\n"+
			"|"+header+" answer |\n|"+rule+" --- |\n|"+row+" 1 |\n") {
			switch finding.Kind {
			case DecisionFindingGap:
				gaps++
			case DecisionFindingUnproved:
				unproved = append(unproved, finding.Message)
			}
		}
		if gaps != test.gaps || len(unproved) != len(test.unproved) {
			t.Fatalf("%d truths, text %v: gaps = %d, unproved = %q, want %d and %q", test.columns, test.text, gaps, unproved, test.gaps, test.unproved)
		}
		for i, want := range test.unproved {
			if !strings.Contains(unproved[i], want) {
				t.Errorf("message = %q, want it to say %q", unproved[i], want)
			}
		}
	}
}

// The two shipped tables over truths write all eight combinations; the table
// over a text does not state every text. Only the text table stays unproved.
func TestTheRegulationExampleLeavesOnlyTheTextTableUnproved(t *testing.T) {
	loaded, err := Load("../../examples/regulation-governance")
	if err != nil {
		t.Fatal(err)
	}
	got := map[string][]DecisionFindingKind{}
	for _, table := range loaded.DecisionTables {
		kinds := []DecisionFindingKind{}
		for _, finding := range AnalyzeDecisionTable(table) {
			kinds = append(kinds, finding.Kind)
		}
		got[string(table.Operator)] = kinds
	}
	want := map[string][]DecisionFindingKind{
		"governance.regulation_applies": {},
		"governance.exception_coverage": {},
		"governance.change_reverify":    {DecisionFindingUnproved},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("findings = %v, want %v", got, want)
	}
}
