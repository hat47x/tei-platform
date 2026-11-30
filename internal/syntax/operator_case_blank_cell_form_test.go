package syntax_test

import (
	"strings"
	"testing"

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
func TestCaseTableRefusesABlankCellInTheOneRecordForm(t *testing.T) {
	for _, tc := range []struct {
		name string
		src  string
		want string
	}{
		{
			name: "single-value form",
			src: "<!-- tei: cases of sales.non_negative -->\n" +
				"| value | expect |\n| --- | --- |\n|  | satisfied |\n",
			want: "value cell is empty",
		},
		{
			name: "multi-input form",
			src: "<!-- tei: cases of sales.mixed -->\n" +
				"| value | limit | expect |\n| --- | --- | --- |\n| 5 |  | satisfied |\n",
			want: `the cell for input "limit" is empty`,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			document, err := syntax.ScanTEIMarkdownDocument(tc.src)
			if err != nil {
				t.Fatalf("scan: %v", err)
			}
			_, err = syntax.ParseOperatorCasesTable(document.Tables[0])
			if err == nil {
				t.Fatal("a blank cell was accepted")
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("the refusal does not say %q: %v", tc.want, err)
			}
			// The refusal names the cell, so the author is sent to the place
			// that has to change.
			if !strings.Contains(err.Error(), "limit") && !strings.Contains(err.Error(), "value") {
				t.Fatalf("the refusal does not name the cell's input: %v", err)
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
