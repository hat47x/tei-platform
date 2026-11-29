package syntax_test

import (
	"strings"
	"testing"

	"tei/internal/syntax"
)

// Section 8.3 fixes how each type's cell is written in an example table: a
// number as decimal digits, a date as YYYY-MM-DD, a text in double quotes, a
// truth as the word true or false. The one-record operator case table read every
// cell as a decimal, so a date, a quoted text and a truth were refused before the
// declaration was known.
//
// The expectations come from that section's table, not from the code.

func caseTable(cells string) string {
	return "# 演算子\n\n<!-- tei: cases of sales.op_x -->\n| value | other | expect |\n| --- | --- | --- |\n" + cells
}

func TestAOneRecordCaseCarriesEveryTypeWrittenCell(t *testing.T) {
	cells := []struct {
		name string
		cell string
	}{
		{name: "a number", cell: "1"},
		{name: "a fraction", cell: "-0.01"},
		{name: "a calendar day", cell: "2026-04-01"},
		{name: "a quoted text", cell: `"A-100"`},
		{name: "an empty text", cell: `""`},
		{name: "the truth true", cell: "true"},
		{name: "the truth false", cell: "false"},
		{name: "the word for not read", cell: "not-fetched"},
	}
	for _, tc := range cells {
		document, err := syntax.ScanTEIMarkdownDocument(caseTable("| " + tc.cell + " | " + tc.cell + " | satisfied |\n"))
		if err != nil {
			t.Fatalf("%s: the document did not scan: %v", tc.name, err)
		}
		if _, err := syntax.ParseOperatorCasesTable(document.Tables[0]); err != nil {
			t.Fatalf("a case cell holding %s was refused: %v", tc.name, err)
		}
	}
}

// A cell that no type writes is still refused, so widening the check did not
// turn the table into "any text is a value".
func TestAOneRecordCaseStillRefusesACellNoTypeWrites(t *testing.T) {
	refused := []struct {
		name string
		cell string
	}{
		{name: "a bare word", cell: "A-100"},
		{name: "a word that is neither truth", cell: "yes"},
		{name: "an impossible day", cell: "2026-13-01"},
	}
	for _, tc := range refused {
		document, err := syntax.ScanTEIMarkdownDocument(caseTable("| " + tc.cell + " | " + tc.cell + " | satisfied |\n"))
		if err != nil {
			t.Fatalf("%s: the document did not scan: %v", tc.name, err)
		}
		_, err = syntax.ParseOperatorCasesTable(document.Tables[0])
		if err == nil {
			t.Fatalf("a case cell holding %s was accepted", tc.name)
		}
		if !strings.Contains(err.Error(), tc.cell) {
			t.Fatalf("the refusal for %s does not name the cell: %v", tc.name, err)
		}
	}
}
