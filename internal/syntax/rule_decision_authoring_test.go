package syntax_test

import (
	"math/big"
	"strings"
	"testing"

	"tei/internal/syntax"
)

// The decision table of the design document is the first statement this
// reader must read. The expected values below are taken from the table as a
// business reader writes it, not from the parser: every range, bound and
// answer is written in the source of this test.
//
// The text values are quoted the way section 8.3 fixes for a text, so a member
// class is never read as a number and a number is never read as a text.
const decisionTableDocument = `# 会員割引の判定

会員区分と購入額から、適用する割引率を決める。

<!-- tei: decision of sales.discount_rate unique -->
| member_class | purchase_amount | answer |
| --- | --- | --- |
| "standard" | 0 ..< 10000 | 0 |
| "standard" | 10000 .. | 5 |
| "premium" | 0 .. | 10 |
`

func parseDecisionDocument(t *testing.T, document string) syntax.DecisionAuthoring {
	t.Helper()
	scan, err := syntax.ScanTEIMarkdownDocument(document)
	if err != nil {
		t.Fatalf("scan: %v", err)
	}
	if len(scan.Tables) != 1 {
		t.Fatalf("tables = %d, want 1", len(scan.Tables))
	}
	parsed, err := syntax.ParseDecisionTable(scan.Tables[0])
	if err != nil {
		t.Fatalf("parse decision: %v", err)
	}
	return parsed
}

func TestDecisionTableReadsTheThreeRowDiscountDecision(t *testing.T) {
	decision := parseDecisionDocument(t, decisionTableDocument)
	if got, want := string(decision.Operator), "sales.discount_rate"; got != want {
		t.Fatalf("operator = %q, want %q", got, want)
	}
	if got, want := decision.HitPolicy, syntax.DecisionHitPolicyUnique; got != want {
		t.Fatalf("hit policy = %q, want %q", got, want)
	}
	if got, want := len(decision.Inputs), 2; got != want {
		t.Fatalf("inputs = %d, want %d", got, want)
	}
	if got, want := decision.Inputs[0].Text, "member_class"; got != want {
		t.Fatalf("first input = %q, want %q", got, want)
	}
	if got, want := decision.Inputs[1].Text, "purchase_amount"; got != want {
		t.Fatalf("second input = %q, want %q", got, want)
	}
	if got, want := len(decision.Rows), 3; got != want {
		t.Fatalf("rows = %d, want %d", got, want)
	}

	// The expected table is written here, row by row, from the document above.
	type expectedRow struct {
		memberClass string
		lower       string
		lowerClosed bool
		upper       string
		upperClosed bool
		answer      string
	}
	expected := []expectedRow{
		{"standard", "0", true, "10000", false, "0"},
		{"standard", "10000", true, "", false, "5"},
		{"premium", "0", true, "", false, "10"},
	}
	for i, want := range expected {
		row := decision.Rows[i]
		if got := row.Conditions[0]; got.Kind != syntax.DecisionCellExactValue || got.Value != want.memberClass {
			t.Fatalf("row %d member class = %+v, want text %q", i, got, want.memberClass)
		}
		got := row.Conditions[1]
		if got.Kind != syntax.DecisionCellNumberRange {
			t.Fatalf("row %d purchase amount is %q, want a number range", i, got.Kind)
		}
		if got := ratString(got.Range.Lower); got != want.lower {
			t.Fatalf("row %d lower = %q, want %q", i, got, want.lower)
		}
		if got := ratString(got.Range.Upper); got != want.upper {
			t.Fatalf("row %d upper = %q, want %q", i, got, want.upper)
		}
		if got.Range.LowerClosed != want.lowerClosed || got.Range.UpperClosed != want.upperClosed {
			t.Fatalf("row %d closed = %v/%v, want %v/%v", i, got.Range.LowerClosed, got.Range.UpperClosed, want.lowerClosed, want.upperClosed)
		}
		if row.Answer != want.answer {
			t.Fatalf("row %d answer = %q, want %q", i, row.Answer, want.answer)
		}
	}
}

// A condition cell is kept with the bytes the author wrote, so a finding can be
// reported at the cell rather than at the table, and a later view can show the
// statement in another form without rewriting the source.
func TestDecisionTableKeepsEachCellAtItsOwnBytes(t *testing.T) {
	decision := parseDecisionDocument(t, decisionTableDocument)
	cell := decision.Rows[0].Conditions[1]
	if got, want := cell.Written, "0 ..< 10000"; got != want {
		t.Fatalf("written cell = %q, want %q", got, want)
	}
	start, end := cell.Span.Start.Offset, cell.Span.End.Offset
	if start < 0 || end <= start || end > len(decisionTableDocument) {
		t.Fatalf("cell span = %d..%d is not inside the document", start, end)
	}
	if got := decisionTableDocument[start:end]; got != "0 ..< 10000" {
		t.Fatalf("bytes of the cell = %q, want %q", got, "0 ..< 10000")
	}
	// The answer cell is also its own range, not the row's.
	answer := decision.Rows[1].AnswerSpan
	if got := decisionTableDocument[answer.Start.Offset:answer.End.Offset]; got != "5" {
		t.Fatalf("bytes of the answer = %q, want %q", got, "5")
	}
}

func TestDecisionTableReadsAnExactNumberAndAnOpenLowerSide(t *testing.T) {
	document := `<!-- tei: decision of sales.quantity_class unique -->
| quantity | answer |
| --- | --- |
| 10 | "ten" |
| ..< 0 | "negative" |
`
	decision := parseDecisionDocument(t, document)
	exact := decision.Rows[0].Conditions[0]
	if exact.Kind != syntax.DecisionCellNumberRange {
		t.Fatalf("exact number cell = %q, want a number range", exact.Kind)
	}
	if got := ratString(exact.Range.Lower); got != "10" {
		t.Fatalf("exact number lower = %q, want 10", got)
	}
	if got := ratString(exact.Range.Upper); got != "10" {
		t.Fatalf("exact number upper = %q, want 10", got)
	}
	open := decision.Rows[1].Conditions[0]
	if open.Range.Lower != nil {
		t.Fatalf("open lower side has a bound %s, want none", ratString(open.Range.Lower))
	}
	if got := ratString(open.Range.Upper); got != "0" {
		t.Fatalf("open lower side upper = %q, want 0", got)
	}
	if open.Range.LowerClosed {
		t.Fatalf("open lower side lower is closed, want open: ..< 0 has no lower bound")
	}
}

// The writings that state no condition this reader understands are refused at
// the cell, so an author is never left with a row that silently matches
// nothing or everything.
func TestDecisionTableRefusesCellsItCannotRead(t *testing.T) {
	const prefix = `<!-- tei: decision of sales.discount_rate unique -->
| member_class | purchase_amount | answer |
| --- | --- | --- |
`
	cases := []struct {
		name string
		row  string
		want string
	}{
		{"empty condition", `| "standard" |  | 0 |`, "is empty"},
		{"empty answer", `| "standard" | 0 ..< 10000 |  |`, "is empty"},
		{"no bounds", `| "standard" | ..<  | 0 |`, "neither a lower nor an upper bound"},
		{"too many parts", `| "standard" | 0 ..< 1 ..< 2 | 0 |`, "at most one lower and one upper bound"},
		{"bare word", `| "standard" | standard | 0 |`, "is not a range"},
		{"exponent", `| "standard" | 1e3 .. | 0 |`, "is not a decimal number"},
		{"three dots", `| "standard" | 0 ... 10 | 0 |`, "is not a range"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			document := prefix + tc.row + "\n"
			scan, err := syntax.ScanTEIMarkdownDocument(document)
			if err != nil {
				t.Fatalf("scan: %v", err)
			}
			_, err = syntax.ParseDecisionTable(scan.Tables[0])
			if err == nil {
				t.Fatalf("row %q was read, want a refusal", tc.row)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("message = %q, want it to contain %q", err.Error(), tc.want)
			}
		})
	}
}

// The mark is the statement of what the table is. A near miss is refused
// rather than read as documentation that looks like a decision.
func TestDecisionTableRefusesMarksItCannotRead(t *testing.T) {
	cases := []struct {
		name string
		mark string
		want string
	}{
		{"no hit policy", `<!-- tei: decision of sales.discount_rate -->`, "names its hit policy"},
		// `first` is read (decision_first_policy_test.go pins its meaning), so the
		// unknown-policy case states a policy the syntax does not read.
		{"unknown policy", `<!-- tei: decision of sales.discount_rate collect -->`, "not one this tei reads"},
		{"unqualified operator", `<!-- tei: decision of discount_rate unique -->`, "not a qualified canonical id"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			document := tc.mark + `
| purchase_amount | answer |
| --- | --- |
| 0 .. | 0 |
`
			scan, err := syntax.ScanTEIMarkdownDocument(document)
			if err != nil {
				t.Fatalf("scan: %v", err)
			}
			_, err = syntax.ParseDecisionTable(scan.Tables[0])
			if err == nil {
				t.Fatalf("mark %q was read, want a refusal", tc.mark)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("message = %q, want it to contain %q", err.Error(), tc.want)
			}
		})
	}
}

// The answer has to be the last column and named answer; a condition column
// cannot be named answer, because that name is the fixed one.
func TestDecisionTableFixesTheAnswerColumn(t *testing.T) {
	cases := []struct {
		name  string
		head  string
		delim string
		body  string
		want  string
	}{
		{"unnamed last column", "| purchase_amount | result |", "| --- | --- |", "| 0 .. | 0 |", `name it "answer"`},
		{"answer among conditions", "| answer | purchase_amount | answer |", "| --- | --- | --- |", "| 0 .. | 0 .. | 0 |", "an input cannot take that name"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			document := `<!-- tei: decision of sales.discount_rate unique -->
` + tc.head + `
` + tc.delim + `
` + tc.body + `
`
			scan, err := syntax.ScanTEIMarkdownDocument(document)
			if err != nil {
				t.Fatalf("scan: %v", err)
			}
			_, err = syntax.ParseDecisionTable(scan.Tables[0])
			if err == nil {
				t.Fatalf("table was read, want a refusal")
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("message = %q, want it to contain %q", err.Error(), tc.want)
			}
		})
	}
}

// The three answer kinds are a closed vocabulary: a table states one and every
// answer cell is read as that kind. Each constant is produced by a real table,
// so the test pins the constant the reader assigns rather than only the spelling
// that was written.
func TestDecisionTableAssignsEachDeclaredAnswerKind(t *testing.T) {
	cases := []struct {
		word string
		want syntax.DecisionAnswerKind
		body string
	}{
		{"number", syntax.DecisionAnswerNumber, "| 0 .. | 0 |"},
		{"text", syntax.DecisionAnswerText, `| 0 .. | "none" |`},
		{"truth", syntax.DecisionAnswerTruth, "| 0 .. | true |"},
	}
	for _, tc := range cases {
		t.Run(tc.word, func(t *testing.T) {
			document := `<!-- tei: decision of sales.discount_rate unique answers ` + tc.word + ` -->
| purchase_amount | answer |
| --- | --- |
` + tc.body + `
`
			scan, err := syntax.ScanTEIMarkdownDocument(document)
			if err != nil {
				t.Fatalf("scan: %v", err)
			}
			parsed, err := syntax.ParseDecisionTable(scan.Tables[0])
			if err != nil {
				t.Fatalf("table was refused: %v", err)
			}
			if parsed.AnswerKind != tc.want {
				t.Fatalf("AnswerKind = %q, want %q", parsed.AnswerKind, tc.want)
			}
		})
	}
}

// The two dots decide a range; the bound of a plain number is the number
// itself. Two writings of the same range are the same range, so a later
// analysis cannot see a gap that the source does not have.
func TestDecisionTableReadsTheSameRangeWrittenTwoWays(t *testing.T) {
	document := `<!-- tei: decision of sales.discount_rate unique -->
| purchase_amount | answer |
| --- | --- |
| 10000 | "exactly" |
| 10000 .. 10000 | "also exactly" |
`
	decision := parseDecisionDocument(t, document)
	for i, row := range decision.Rows {
		value := row.Conditions[0]
		if got := ratString(value.Range.Lower); got != "10000" {
			t.Fatalf("row %d lower = %q, want 10000", i, got)
		}
		if got := ratString(value.Range.Upper); got != "10000" {
			t.Fatalf("row %d upper = %q, want 10000", i, got)
		}
		if !value.Range.LowerClosed || !value.Range.UpperClosed {
			t.Fatalf("row %d is open, want the one number 10000", i)
		}
	}
}

func ratString(value *big.Rat) string {
	if value == nil {
		return ""
	}
	return value.RatString()
}

// A decision's mark may declare the answer kind, and the three spellings are
// the closed set the reader accepts. The constants are named here so the
// declaration cannot drift from the vocabulary a business reader writes: each
// case below is a table written the way section 8.3 writes that kind, and the
// parser must put the declared constant into AnswerKind.
func TestDecisionTableReadsTheDeclaredAnswerKind(t *testing.T) {
	for _, tc := range []struct {
		name string
		kind syntax.DecisionAnswerKind
		cell string
	}{
		{"number", syntax.DecisionAnswerNumber, "0"},
		{"text", syntax.DecisionAnswerText, `"standard"`},
		{"truth", syntax.DecisionAnswerTruth, "true"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			document := "# 割引の判断\n" +
				"<!-- tei: decision of sales.discount_rate unique answers " + tc.name + " -->\n" +
				"| member_class | purchase_amount | answer |\n" +
				"| --- | --- | --- |\n" +
				"| \"standard\" | 0 .. | " + tc.cell + " |\n"
			parsed := parseDecisionDocument(t, document)
			if parsed.AnswerKind != tc.kind {
				t.Fatalf("AnswerKind = %q, want %q", parsed.AnswerKind, tc.kind)
			}
			if parsed.AnswerKindSpan.Start == parsed.AnswerKindSpan.End {
				t.Fatal("the declared kind kept no source span")
			}
		})
	}
}

// The kind is a closed set: a fourth spelling is refused rather than kept.
func TestDecisionTableRefusesAnUnknownAnswerKind(t *testing.T) {
	document := "# 割引の判断\n" +
		"<!-- tei: decision of sales.discount_rate unique answers moment -->\n" +
		"| member_class | purchase_amount | answer |\n" +
		"| --- | --- | --- |\n" +
		"| \"standard\" | 0 .. | 0 |\n"
	scan, err := syntax.ScanTEIMarkdownDocument(document)
	if err != nil {
		t.Fatalf("scan: %v", err)
	}
	if _, err := syntax.ParseDecisionTable(scan.Tables[0]); err == nil {
		t.Fatal("an answer kind outside number/text/truth was accepted")
	}
}
