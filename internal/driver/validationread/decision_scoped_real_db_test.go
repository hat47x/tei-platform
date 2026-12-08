package validationread_test

import (
	"testing"

	"tei/internal/core"
	"tei/internal/decisiontable"
	"tei/internal/semantic"
	"tei/internal/semantic/validationeval"
	"tei/internal/syntax"
)

// Both upstream operators declare "allocation", but one reads the allocation
// and one reads the seat number. D1 holds (1,1), (0.5,2), (0,3), (NULL,4).
// Independently: allocation band is 1,2,2,unanswered; seat band is 7,8,8,8.
// The combined decision must answer 17,28,28,unanswered, in either dependency
// order. No physical column is needed for the two fed inputs.
func TestOrderedDecisionScopesSameNamedInputsOnRealDatabase(t *testing.T) {
	t.Parallel()
	detail := readMembers(t, membershipExecutor(t), "members", "D1", validationeval.CoverageComplete)
	a := rateTable()
	b := rateTable()
	b.Operator = "organization.seat_band"
	b.Rows = []decisiontable.DecisionTableRow{
		{Conditions: []decisiontable.DecisionCellValue{{Kind: syntax.DecisionCellNumberRange, RangeValue: decideTestRange("1", true, "1", true)}}, Answer: "7"},
		{Conditions: []decisiontable.DecisionCellValue{{Kind: syntax.DecisionCellNumberRange, RangeValue: decideTestRange("2", true, "4", true)}}, Answer: "8"},
	}
	final := finalRateTable()
	final.Inputs = []decisiontable.DecisionInput{
		{Name: "share_band", Input: semantic.OperatorInputDeclaration{Name: "share_band", Type: semantic.OperatorInputNumber}},
		{Name: "seat_band", Input: semantic.OperatorInputDeclaration{Name: "seat_band", Type: semantic.OperatorInputNumber}},
	}
	final.After = []decisiontable.DecisionFeed{{Operator: a.Operator, Takes: "share_band"}, {Operator: b.Operator, Takes: "seat_band"}}
	final.Rows = nil
	for _, c := range [][3]string{{"1", "7", "17"}, {"2", "8", "28"}} {
		final.Rows = append(final.Rows, decisiontable.DecisionTableRow{
			Conditions: []decisiontable.DecisionCellValue{
				{Kind: syntax.DecisionCellNumberRange, RangeValue: decideTestRange(c[0], true, c[0], true)},
				{Kind: syntax.DecisionCellNumberRange, RangeValue: decideTestRange(c[1], true, c[1], true)},
			},
			Answer: c[2],
		})
	}
	items := map[string]map[string]core.CanonicalID{
		string(a.Operator): {"allocation": allocation},
		string(b.Operator): {"allocation": seatID},
	}
	for _, reverse := range []bool{false, true} {
		tables := decisiontable.DecisionTables{a, b}
		if reverse {
			tables[0], tables[1] = tables[1], tables[0]
			final.After[0], final.After[1] = final.After[1], final.After[0]
		}
		read, err := detail.ApplyOrderedDecision(final, tables, nil, items, nil)
		if err != nil {
			t.Fatal(err)
		}
		if len(read.Rows) != 4 || read.Coverage != validationeval.CoverageComplete {
			t.Fatalf("reverse=%v: unexpected read %+v", reverse, read)
		}
		for i, answer := range []string{"17", "28", "28", ""} {
			got := read.Rows[i].Ordered.Inference
			wantOutcome := decisiontable.DecisionMatched
			if i == 3 {
				wantOutcome = decisiontable.DecisionUndecided
			}
			if got.Outcome != wantOutcome || got.Answer != answer {
				t.Fatalf("reverse=%v row=%d: got %+v, want %s %q", reverse, i, got, wantOutcome, answer)
			}
		}
	}
}

func TestOrderedDecisionThreeStagesOnRealDatabase(t *testing.T) {
	t.Parallel()
	detail := readMembers(t, membershipExecutor(t), "members", "D1", validationeval.CoverageComplete)
	first, middle := rateTable(), finalRateTable()
	last := finalRateTable()
	last.Operator = "organization.final_discount"
	last.After = []decisiontable.DecisionFeed{{Operator: middle.Operator, Takes: "band"}}
	last.Rows[0].Conditions[0].ExactValue = "10"
	last.Rows[0].Answer = "100"
	last.Rows[1].Conditions[0].ExactValue = "20"
	last.Rows[1].Answer = "200"
	read, err := detail.ApplyOrderedDecision(last, decisiontable.DecisionTables{middle, first}, nil,
		map[string]map[string]core.CanonicalID{string(first.Operator): {"allocation": allocation}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(read.Rows) != 4 {
		t.Fatalf("rows=%d", len(read.Rows))
	}
	for i, answer := range []string{"100", "200", "200", ""} {
		got := read.Rows[i].Ordered.Inference
		wantOutcome := decisiontable.DecisionMatched
		if i == 3 {
			wantOutcome = decisiontable.DecisionUndecided
		}
		if got.Outcome != wantOutcome || got.Answer != answer {
			t.Fatalf("row %d: %+v, want %s %q", i, got, wantOutcome, answer)
		}
	}
}

func TestOrderedDecisionRejectsUnknownPredecessorAttribute(t *testing.T) {
	t.Parallel()
	// D9 is not seeded. Invalid mappings must be refused even for zero rows.
	detail := readMembers(t, membershipExecutor(t), "members", "D9", validationeval.CoverageComplete)
	_, err := detail.ApplyOrderedDecision(finalRateTable(), decisiontable.DecisionTables{rateTable()}, nil,
		map[string]map[string]core.CanonicalID{"organization.allocation_rate": {"allocation": "organization.membership.unknown_item"}}, nil)
	if err == nil {
		t.Fatal("unknown predecessor attribute accepted")
	}
}
