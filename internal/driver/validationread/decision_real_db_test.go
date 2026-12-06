package validationread_test

import (
	"math/big"
	"testing"

	"tei/internal/core"
	"tei/internal/decisiontable"
	"tei/internal/semantic"
	"tei/internal/semantic/validationeval"
	"tei/internal/syntax"
)

// These tests apply a decision table to rows that came from a real SQLite
// database through the existing Contract Query read. The expected answers are
// written from the seed rows, not from the run:
//
//	D1: allocation '1', '0.5', '0', null
//	D2: allocation '1', '1'
//
// The decision is the design document's first example, restricted to one input
// so the rows of the relation it speaks about are the rows the decision reads.

// allocationDecision reads one number and answers a band. The bands do not
// overlap: exactly 1 is one row, and the values in [0, 1) are the other, so the
// unique hit policy can be satisfied.
func allocationDecision() decisiontable.DecisionTable {
	return decisiontable.DecisionTable{
		Operator:  core.MustCanonicalID("organization.allocation_band"),
		HitPolicy: syntax.DecisionHitPolicyUnique,
		Inputs: []decisiontable.DecisionInput{
			{Name: "allocation", Input: semantic.OperatorInputDeclaration{Name: "allocation", Type: semantic.OperatorInputNumber}},
		},
		Rows: []decisiontable.DecisionTableRow{
			{
				Conditions: []decisiontable.DecisionCellValue{
					{Kind: syntax.DecisionCellNumberRange, RangeValue: decideTestRange("1", true, "1", true)},
				},
				Answer: "full",
			},
			{
				Conditions: []decisiontable.DecisionCellValue{
					{Kind: syntax.DecisionCellNumberRange, RangeValue: decideTestRange("0", true, "1", false)},
				},
				Answer: "partial",
			},
		},
	}
}

func decideTestRange(lower string, lowerClosed bool, upper string, upperClosed bool) syntax.DecisionRange {
	value := syntax.DecisionRange{LowerClosed: lowerClosed, UpperClosed: upperClosed}
	if lower != "" {
		if parsed, ok := new(big.Rat).SetString(lower); ok {
			value.Lower = parsed
		}
	}
	if upper != "" {
		if parsed, ok := new(big.Rat).SetString(upper); ok {
			value.Upper = parsed
		}
	}
	return value
}

// A decision applied to rows from a real database keeps the exact decimals and
// the SQL NULL apart, and answers each row with the answer the table states for
// it. The expected answers are written here from the seed.
func TestDecisionAppliesToRowsFromARealDatabase(t *testing.T) {
	t.Parallel()
	executor := membershipExecutor(t)
	detail := readMembers(t, executor, "members", "D1", validationeval.CoverageComplete)

	read, err := detail.ApplyDecision(allocationDecision(), map[string]core.CanonicalID{
		"allocation": allocation,
	})
	if err != nil {
		t.Fatalf("the decision was refused: %v", err)
	}
	if read.Decision != "organization.allocation_band" {
		t.Fatalf("decision=%q, want organization.allocation_band", read.Decision)
	}
	// The four rows of D1: allocation 1, 0.5, 0, null.
	if len(read.Rows) != 4 {
		t.Fatalf("rows=%d, want the four rows of D1", len(read.Rows))
	}
	want := []struct {
		name   string
		answer string
	}{
		{"allocation 1 is exactly the first row", "full"},
		{"allocation 0.5 is in [0,1) and only the second row covers it", "partial"},
		{"allocation 0 is in [0,1)", "partial"},
	}
	for i, tc := range want {
		got := read.Rows[i]
		if got.Inference.Outcome != decisiontable.DecisionMatched {
			t.Fatalf("row %d (%s): outcome=%q", i, tc.name, got.Inference.Outcome)
		}
		if got.Inference.Answer != tc.answer {
			t.Fatalf("row %d (%s): answer=%q, want %q", i, tc.name, got.Inference.Answer, tc.answer)
		}
	}
	// The fourth row's allocation is SQL NULL: the decision cannot be told from
	// it, and the row says so rather than answering from zero.
	null := read.Rows[3]
	if null.Inference.Outcome != decisiontable.DecisionUndecided {
		t.Fatalf("the null row: outcome=%q, want undecided", null.Inference.Outcome)
	}
	if len(null.Inference.Missing) != 1 || null.Inference.Missing[0] != "allocation" {
		t.Fatalf("the null row names %v, want allocation", null.Inference.Missing)
	}
}

// A column the query did not return is not-fetched, not zero and not null: the
// decision names the input as unread.
func TestDecisionNamesAColumnTheQueryDidNotReturn(t *testing.T) {
	t.Parallel()
	executor := membershipExecutor(t)
	detail := readMembers(t, executor, "members_narrow", "D1", validationeval.CoverageComplete)

	read, err := detail.ApplyDecision(allocationDecision(), map[string]core.CanonicalID{
		"allocation": allocation,
	})
	if err != nil {
		t.Fatalf("the decision was refused: %v", err)
	}
	for i, row := range read.Rows {
		if row.Inference.Outcome != decisiontable.DecisionUndecided {
			t.Fatalf("row %d: outcome=%q, want undecided", i, row.Inference.Outcome)
		}
		if len(row.Inference.Unread) != 1 || row.Inference.Unread[0] != "allocation" {
			t.Fatalf("row %d names %v, want allocation as unread", i, row.Inference.Unread)
		}
	}
}

// A decision over an item the rows do not carry is refused before any row is
// read: the decision would answer from values that are not there.
func TestDecisionIsRefusedForAnItemTheRowsDoNotCarry(t *testing.T) {
	t.Parallel()
	executor := membershipExecutor(t)
	detail := readMembers(t, executor, "members", "D1", validationeval.CoverageComplete)

	unknown, err := core.ParseCanonicalID("organization.membership.unknown_item")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := detail.ApplyDecision(allocationDecision(), map[string]core.CanonicalID{"allocation": unknown}); err == nil {
		t.Fatal("the decision was applied over an item the rows do not carry")
	}
}

// A decision that names an input the caller did not map is refused: an input
// left unstated would be filled from nothing.
func TestDecisionIsRefusedWhenAnInputIsNotMapped(t *testing.T) {
	t.Parallel()
	executor := membershipExecutor(t)
	detail := readMembers(t, executor, "members", "D1", validationeval.CoverageComplete)

	if _, err := detail.ApplyDecision(allocationDecision(), nil); err == nil {
		t.Fatal("the decision was applied with no item named for its input")
	}
}

// The coverage the read stated travels with the decision read: a page is still
// a page, and the decision does not turn it into the whole relation.
func TestDecisionReadKeepsTheCoverageOfTheRead(t *testing.T) {
	t.Parallel()
	executor := membershipExecutor(t)
	detail := readMembers(t, executor, "members_first_page", "D1", validationeval.CoveragePartial)

	read, err := detail.ApplyDecision(allocationDecision(), map[string]core.CanonicalID{
		"allocation": allocation,
	})
	if err != nil {
		t.Fatalf("the decision was refused: %v", err)
	}
	if read.Coverage != validationeval.CoveragePartial {
		t.Fatalf("coverage=%q, want partial", read.Coverage)
	}
	if len(read.Rows) != 2 {
		t.Fatalf("rows=%d, want the two rows the page returned", len(read.Rows))
	}
}
