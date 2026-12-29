package validationread_test

import (
	"testing"

	"tei/internal/core"
	"tei/internal/decisiontable"
	"tei/internal/semantic"
	"tei/internal/semantic/validationeval"
	"tei/internal/syntax"
)

// The order a table states with `after`, and the feed its mark writes, reach
// the rows that came from a database. The earlier decision is decided first
// over each row, and its answer is offered to the input its feed names, so the
// later decision answers from the earlier one's answer rather than from a
// value the caller typed.
//
// The expected answers are written here from the seed rows (D1 holds
// allocation 1, 0.5, 0, null) and from the two tables, not from the run.

// rateTable answers a band from the allocation: exactly 1 is band 1, and the
// values in [0, 1) are band 2. The bands do not overlap, so unique is
// satisfiable.
func rateTable() decisiontable.DecisionTable {
	return decisiontable.DecisionTable{
		Operator:  core.MustCanonicalID("organization.allocation_rate"),
		HitPolicy: decisiontable.DecisionHitPolicy(syntax.DecisionHitPolicyUnique),
		Inputs: []decisiontable.DecisionInput{
			{Name: "allocation", Input: semantic.OperatorInputDeclaration{Name: "allocation", Type: semantic.OperatorInputNumber}},
		},
		Rows: []decisiontable.DecisionTableRow{
			{
				Conditions: []decisiontable.DecisionCellValue{
					{Kind: syntax.DecisionCellNumberRange, RangeValue: decideTestRange("1", true, "1", true)},
				},
				Answer: "1",
			},
			{
				Conditions: []decisiontable.DecisionCellValue{
					{Kind: syntax.DecisionCellNumberRange, RangeValue: decideTestRange("0", true, "1", false)},
				},
				Answer: "2",
			},
		},
	}
}

// finalRateTable reads a band the earlier decision answers, and states both the
// order and the feed: `after organization.allocation_rate takes band`. The
// answers are text, so the band the earlier decision wrote travels as written.
func finalRateTable() decisiontable.DecisionTable {
	return decisiontable.DecisionTable{
		Operator:  core.MustCanonicalID("organization.final_rate"),
		HitPolicy: decisiontable.DecisionHitPolicy(syntax.DecisionHitPolicyUnique),
		Inputs: []decisiontable.DecisionInput{
			{Name: "band", Input: semantic.OperatorInputDeclaration{Name: "band", Type: semantic.OperatorInputText}},
		},
		After: []decisiontable.DecisionFeed{
			{Operator: core.MustCanonicalID("organization.allocation_rate"), Takes: "band"},
		},
		Rows: []decisiontable.DecisionTableRow{
			{
				Conditions: []decisiontable.DecisionCellValue{
					{Kind: syntax.DecisionCellExactValue, ExactValue: "1"},
				},
				Answer: "10",
			},
			{
				Conditions: []decisiontable.DecisionCellValue{
					{Kind: syntax.DecisionCellExactValue, ExactValue: "2"},
				},
				Answer: "20",
			},
		},
	}
}

// The later decision answers from the earlier one's answer, row by row, over
// rows that came from the database. The rows whose allocation the earlier
// decision cannot decide (SQL NULL) read the fed input as not fetched and stay
// undecided rather than being answered from nothing.
func TestOrderedDecisionFeedsTheEarlierAnswerIntoRowsFromARealDatabase(t *testing.T) {
	t.Parallel()
	executor := membershipExecutor(t)
	detail := readMembers(t, executor, "members", "D1", validationeval.CoverageComplete)

	read, err := detail.ApplyOrderedDecision(
		finalRateTable(),
		decisiontable.DecisionTables{rateTable()},
		map[string]core.CanonicalID{"band": allocation},
		nil,
		map[string]map[string]core.CanonicalID{
			"organization.allocation_rate": {"allocation": allocation},
		},
		nil,
	)
	if err != nil {
		t.Fatalf("the ordered decision was refused: %v", err)
	}
	if read.Decision != "organization.final_rate" {
		t.Fatalf("decision=%q, want organization.final_rate", read.Decision)
	}
	if read.Coverage != validationeval.CoverageComplete {
		t.Fatalf("coverage=%q, want the coverage the read stated", read.Coverage)
	}
	// The four rows of D1: allocation 1, 0.5, 0, null. The first three get a
	// band from the earlier decision; the fourth does not.
	if len(read.Rows) != 4 {
		t.Fatalf("rows=%d, want the four rows of D1", len(read.Rows))
	}
	want := []struct {
		name    string
		outcome decisiontable.DecisionOutcome
		answer  string
		row     int
	}{
		{"allocation 1 is band 1, so the later answer is 10", decisiontable.DecisionMatched, "10", 1},
		{"allocation 0.5 is band 2, so the later answer is 20", decisiontable.DecisionMatched, "20", 2},
		{"allocation 0 is band 2, so the later answer is 20", decisiontable.DecisionMatched, "20", 2},
	}
	for i, tc := range want {
		got := read.Rows[i].Ordered
		if got.Inference.Outcome != tc.outcome {
			t.Fatalf("row %d (%s): outcome=%q, want %q", i, tc.name, got.Inference.Outcome, tc.outcome)
		}
		if got.Inference.Answer != tc.answer {
			t.Fatalf("row %d (%s): answer=%q, want %q", i, tc.name, got.Inference.Answer, tc.answer)
		}
		// The predecessor that fed the answer is named, and the answer it gave
		// for this row is the one the reader can check against the seed.
		if len(got.Predecessors) != 1 {
			t.Fatalf("row %d (%s): predecessors=%d, want the one the mark states", i, tc.name, len(got.Predecessors))
		}
		predecessor := got.Predecessors[0]
		if predecessor.Operator != "organization.allocation_rate" {
			t.Fatalf("row %d (%s): predecessor=%q", i, tc.name, predecessor.Operator)
		}
		if !predecessor.Offered {
			t.Fatalf("row %d (%s): the predecessor's answer was not offered", i, tc.name)
		}
		if predecessor.Input != "band" {
			t.Fatalf("row %d (%s): feed=%q, want band", i, tc.name, predecessor.Input)
		}
		if predecessor.Inference.Outcome != decisiontable.DecisionMatched {
			t.Fatalf("row %d (%s): the predecessor did not answer: %+v", i, tc.name, predecessor.Inference)
		}
		if predecessor.Inference.Row != tc.row {
			t.Fatalf("row %d (%s): the predecessor answered from row %d, want row %d of its table",
				i, tc.name, predecessor.Inference.Row, tc.row)
		}
		if predecessor.Inference.Answer == "" {
			t.Fatalf("row %d (%s): the predecessor gave no answer", i, tc.name)
		}
	}
	// The SQL NULL row: the earlier decision cannot decide it, so the fed input
	// is not fetched and the later decision stays undecided. It does not answer
	// from zero or from any default.
	null := read.Rows[3].Ordered
	if null.Inference.Outcome != decisiontable.DecisionUndecided {
		t.Fatalf("the null row: outcome=%q, want undecided", null.Inference.Outcome)
	}
	if len(null.Predecessors) != 1 {
		t.Fatalf("the null row: predecessors=%d, want the one the mark states", len(null.Predecessors))
	}
	if null.Predecessors[0].Offered {
		t.Fatalf("the null row: the predecessor offered an answer it cannot have")
	}
	if null.Predecessors[0].Inference.Outcome != decisiontable.DecisionUndecided {
		t.Fatalf("the null row: the predecessor decided a record without its value: %+v", null.Predecessors[0].Inference)
	}
}

// A caller binding that competes with the feed the mark states is refused, not
// silently resolved: the table is the source the business reads, and two
// statements that name different predecessors for one input cannot both hold.
func TestOrderedDecisionRefusesACallerBindingThatCompetesWithTheMark(t *testing.T) {
	t.Parallel()
	executor := membershipExecutor(t)
	detail := readMembers(t, executor, "members", "D1", validationeval.CoverageComplete)

	other, err := core.ParseCanonicalID("organization.allocation_priority")
	if err != nil {
		t.Fatal(err)
	}
	_, err = detail.ApplyOrderedDecision(
		finalRateTable(),
		decisiontable.DecisionTables{rateTable()},
		map[string]core.CanonicalID{"band": allocation},
		nil,
		map[string]map[string]core.CanonicalID{
			"organization.allocation_rate": {"allocation": allocation},
		},
		[]decisiontable.DecisionAnswerBinding{{From: other, To: "band"}},
	)
	if err == nil {
		t.Fatal("the competing binding was accepted")
	}
}

// A row set whose column the earlier decision needs is missing keeps the
// undecided the read stated: the fed input is not fetched and no answer is
// invented for it.
func TestOrderedDecisionOnRowsWithoutTheEarlierDecisionKeepsThemUndecided(t *testing.T) {
	t.Parallel()
	executor := membershipExecutor(t)
	// members_narrow returns person_id, seat_number and starts_on only, so the
	// earlier decision's input (allocation) was not fetched.
	detail := readMembers(t, executor, "members_narrow", "D1", validationeval.CoverageComplete)

	read, err := detail.ApplyOrderedDecision(
		finalRateTable(),
		decisiontable.DecisionTables{rateTable()},
		map[string]core.CanonicalID{"band": allocation},
		nil,
		map[string]map[string]core.CanonicalID{
			"organization.allocation_rate": {"allocation": allocation},
		},
		nil,
	)
	if err != nil {
		t.Fatalf("the ordered decision was refused: %v", err)
	}
	for i, row := range read.Rows {
		if row.Ordered.Inference.Outcome != decisiontable.DecisionUndecided {
			t.Fatalf("row %d: outcome=%q, want undecided (allocation was not fetched)", i, row.Ordered.Inference.Outcome)
		}
	}
}
