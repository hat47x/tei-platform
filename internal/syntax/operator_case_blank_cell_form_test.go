package syntax_test

import (
	"testing"

	"tei/internal/semantic"
	"tei/internal/syntax"
)

// Section 8.3 fixes one writing for "holds no value" (the empty cell) and one
// for "nobody read it" (`not-fetched`), for every type. The row-set form reads
// an empty cell as a row that holds no value. The one-record form is explicit
// about stopping instead: it refuses a blank cell at the cell, because an
// example that leaves an input unstated cannot be checked against an
// implementation, and it must not read the blank as zero or as "no value".
//
// These expectations are drawn from section 8.3 and from that explicit stop,
// not from the code.
func TestCaseTableCarriesABlankCellInTheOneRecordForm(t *testing.T) {
	// Section 8.3: an empty cell states that the input holds no value, in the
	// one-record form as well as the row-set form. The cell is still refused
	// when the example states an answer an implementation would have to
	// decide from that absent value; that refusal is about the answer, not
	// about the blank itself, so it is stated where the signature is known.
	for _, tc := range []struct {
		name    string
		src     string
		wantKey string
	}{
		{
			name: "single-value form",
			src: "<!-- tei: cases of sales.non_negative -->\n" +
				"| value | expect |\n| --- | --- |\n|  | undecided |\n",
			wantKey: "value",
		},
		{
			name: "multi-input form",
			src: "<!-- tei: cases of sales.mixed -->\n" +
				"| value | limit | expect |\n| --- | --- | --- |\n| 5 |  | undecided |\n",
			wantKey: "limit",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			document, err := syntax.ScanTEIMarkdownDocument(tc.src)
			if err != nil {
				t.Fatalf("scan: %v", err)
			}
			cases, err := syntax.ParseOperatorCasesTable(document.Tables[0])
			if err != nil {
				t.Fatalf("a blank cell was refused: %v", err)
			}
			if len(cases.Cases) != 1 {
				t.Fatalf("got %d examples, want 1", len(cases.Cases))
			}
			names := cases.Cases[0].Value.HoldsNoValueInputs()
			if len(names) != 1 || names[0] != tc.wantKey {
				t.Fatalf("the blank cell is carried as %v, want the input %q", names, tc.wantKey)
			}
			// The blank is "holds no value", not "not read": the word has its
			// own spelling and the two must stay apart (section 8.3).
			if cases.Cases[0].Value.Inputs != nil {
				if got := cases.Cases[0].Value.Inputs[tc.wantKey]; got != semantic.RowCellNoValue {
					t.Fatalf("the blank cell is carried as %q, not as the no-value text", got)
				}
			}
		})
	}
}

// A text input tells a blank cell from "" (a zero-length text): the first
// holds no value, the second is a value. Section 8.3 keeps the two apart, so
// the writing has to differ.
func TestABlankCellAndAnEmptyTextAreDifferentStates(t *testing.T) {
	for _, tc := range []struct {
		name, cell string
		noValue    bool
	}{
		{"a blank cell", "", true},
		{"an empty text", `""`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src := "<!-- tei: cases of sales.text_operator -->\n" +
				"| value | expect |\n| --- | --- |\n| " + tc.cell + " | undecided |\n"
			document, err := syntax.ScanTEIMarkdownDocument(src)
			if err != nil {
				t.Fatalf("scan: %v", err)
			}
			cases, err := syntax.ParseOperatorCasesTable(document.Tables[0])
			if err != nil {
				t.Fatalf("example refused: %v", err)
			}
			names := cases.Cases[0].Value.HoldsNoValueInputs()
			if got := len(names) == 1; got != tc.noValue {
				t.Fatalf("HoldsNoValueInputs()=%v, want a no-value input: %t", names, tc.noValue)
			}
			if !tc.noValue {
				if got := cases.Cases[0].Value.Value; got != `""` {
					t.Fatalf("the empty text was not kept as written: %q", got)
				}
			}
		})
	}
}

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
