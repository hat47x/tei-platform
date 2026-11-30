package syntax_test

import (
	"testing"

	"tei/internal/syntax"
)

// Section 8.3 fixes one writing for "holds no value" (the empty cell) and one
// for "nobody read it" (`not-fetched`), for every type. The one-record form now
// reads an empty cell as a record that holds no value, the same writing the
// row-set form reads. What must NOT happen is reading the blank as zero or as a
// value nobody wrote: the cell is carried as its own state and the example is
// never handed to a type's parser as a value.
//
//

// A multi-input table now reads a blank cell the same way: the cell states that
// the record holds no value for that input, and the input is named in
// NoValueInputs rather than left unstated. A blank is never carried as an empty
// text in Inputs, so a text input keeps "no value" apart from `""`.
func TestCaseTableReadsABlankCellAsNoValueInTheMultiInputForm(t *testing.T) {
	for _, tc := range []struct {
		name string
		src  string
		want string
	}{
		{
			name: "multi-input form",
			src: "<!-- tei: cases of sales.mixed -->\n" +
				"| value | limit | expect |\n| --- | --- | --- |\n| 5 |  | satisfied |\n",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			document, err := syntax.ScanTEIMarkdownDocument(tc.src)
			if err != nil {
				t.Fatalf("scan: %v", err)
			}
			parsed, err := syntax.ParseOperatorCasesTable(document.Tables[0])
			if err != nil {
				t.Fatalf("a blank cell was refused: %v", err)
			}
			if len(parsed.Cases) != 1 {
				t.Fatalf("cases=%d, want one", len(parsed.Cases))
			}
			caseValue := parsed.Cases[0].Value
			if !caseValue.NoValueInputs["limit"] {
				t.Fatalf("the blank cell's input is not named as holding no value: %+v", caseValue)
			}
			// The blank must not be carried as an empty text in Inputs: that is
			// the value a `""` cell writes, and section 8.3 keeps them apart.
			if _, carried := caseValue.Inputs["limit"]; carried {
				t.Fatalf("the blank cell was carried as an input value: %+v", caseValue)
			}
			if caseValue.Inputs["value"] != "5" {
				t.Fatalf("the stated input is %+v", caseValue.Inputs)
			}
		})
	}
}

// The one-record form reads the empty cell as the state section 8.3 fixes: the
// example is carried with the state, and its value is not a text the type's
// parser reads. The state is kept apart from a text of length zero.
func TestCaseTableReadsABlankCellAsNoValueInTheOneRecordForm(t *testing.T) {
	for _, tc := range []struct {
		name string
		src  string
	}{
		{
			name: "single-value form",
			src: "<!-- tei: cases of sales.non_negative -->\n" +
				"| value | expect |\n| --- | --- |\n|  | undecided |\n",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			document, err := syntax.ScanTEIMarkdownDocument(tc.src)
			if err != nil {
				t.Fatalf("scan: %v", err)
			}
			parsed, err := syntax.ParseOperatorCasesTable(document.Tables[0])
			if err != nil {
				t.Fatalf("an empty cell was refused: %v", err)
			}
			if len(parsed.Cases) != 1 {
				t.Fatalf("cases=%d, want the one empty example", len(parsed.Cases))
			}
			if !parsed.Cases[0].Value.ValueNoValue {
				t.Fatalf("the empty cell was not carried as no value: %+v", parsed.Cases[0].Value)
			}
			if parsed.Cases[0].Value.Value != "" {
				t.Fatalf("the empty cell was read as the value %q", parsed.Cases[0].Value.Value)
			}
		})
	}
}

// The row-set form states the same writing as a row that holds no value: the
// empty cell is accepted and carried as the empty text, which the Workspace
// reads as "no value" rather than as zero.
func TestCaseTableAcceptsABlankCellInTheRowSetForm(t *testing.T) {
	const src = "<!-- tei: cases of sales.every_at_most expecting satisfied -->\n" +
		"| value | limit |\n| --- | --- |\n| 2 |  |\n"
	document, err := syntax.ScanTEIMarkdownDocument(src)
	if err != nil {
		t.Fatalf("scan: %v", err)
	}
	parsed, err := syntax.ParseOperatorRowCasesTable(document.Tables[0])
	if err != nil {
		t.Fatalf("a blank row cell was refused: %v", err)
	}
	if got := parsed.Case.Rows[0]["limit"]; got != "" {
		t.Fatalf("limit cell=%q, want the empty text a row that holds no value writes", got)
	}
}
