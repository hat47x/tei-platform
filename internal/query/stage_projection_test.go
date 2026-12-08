package query_test

import (
	"encoding/json"
	"testing"

	"tei/internal/query"
)

// The fixture is #2387's own, and the expected rows below are its hand-computed
// middle results. They are written here by hand from the issue's table, not
// generated from any execution:
//
//	line_amount:  (O1,600) (O1,0) (O2,400)      -- three lines, line_no kept
//	order_total:  O1=600   O2=400   O3=0        -- LEFT JOIN + SUM + COALESCE
//	root:         C1=600   C2=400   C3=0
//
// The C3=0 and O3=0 rows exist only because the fixture declares
// LEFT JOIN + COALESCE. Without COALESCE the same query yields NULL, which is a
// different value and must not be read as zero.

func lineAmountExpected() []query.BoundaryRow {
	return []query.BoundaryRow{
		{Cells: map[string]query.BoundaryCell{
			"order_id": query.TextCell("O1"), "line_no": query.TextCell("1"), "amount": query.DecimalCell("600"),
		}},
		{Cells: map[string]query.BoundaryCell{
			"order_id": query.TextCell("O1"), "line_no": query.TextCell("2"), "amount": query.DecimalCell("0"),
		}},
		{Cells: map[string]query.BoundaryCell{
			"order_id": query.TextCell("O2"), "line_no": query.TextCell("1"), "amount": query.DecimalCell("400"),
		}},
	}
}

func orderTotalExpected() []query.BoundaryRow {
	return []query.BoundaryRow{
		{Cells: map[string]query.BoundaryCell{"order_id": query.TextCell("O1"), "total": query.DecimalCell("600")}},
		{Cells: map[string]query.BoundaryCell{"order_id": query.TextCell("O2"), "total": query.TextCell("400")}},
		{Cells: map[string]query.BoundaryCell{"order_id": query.TextCell("O3"), "total": query.DecimalCell("0")}},
	}
}

func rootExpected() []query.BoundaryRow {
	return []query.BoundaryRow{
		{Cells: map[string]query.BoundaryCell{"customer_id": query.TextCell("C1"), "total": query.DecimalCell("600")}},
		{Cells: map[string]query.BoundaryCell{"customer_id": query.TextCell("C2"), "total": query.TextCell("400")}},
		{Cells: map[string]query.BoundaryCell{"customer_id": query.TextCell("C3"), "total": query.DecimalCell("0")}},
	}
}

// A boundary with an expectation and no observation is "not-observed": the
// expectation is displayed, and nothing is claimed about it. This is the normal
// state before an execution, not a failure.
func TestAnUnexecutedBoundaryIsNotObservedRatherThanFailed(t *testing.T) {
	boundary := query.BuildBoundary(query.Boundary{
		ScopeID:  "scope:cte:line_amount",
		Name:     "line_amount",
		Columns:  []string{"order_id", "line_no", "amount"},
		Expected: lineAmountExpected(),
	})
	if boundary.State != query.BoundaryNotObserved {
		t.Fatalf("state=%q, want %q", boundary.State, query.BoundaryNotObserved)
	}
	if len(boundary.Differences) != 0 {
		t.Fatalf("an unexecuted boundary reported differences: %v", boundary.Differences)
	}
	if boundary.Observed != nil {
		t.Fatal("an unexecuted boundary has an observation")
	}
}

// An observation that agrees with the hand-written expectation matches, and the
// answer still refuses to claim the expectation was right.
func TestAMatchingObservationMatchesWithoutClaimingCorrectness(t *testing.T) {
	boundary := query.BuildBoundary(query.Boundary{
		ScopeID:  "scope:cte:line_amount",
		Columns:  []string{"order_id", "line_no", "amount"},
		Expected: lineAmountExpected(),
		Observed: &query.Observation{Rows: lineAmountExpected(), Complete: true},
	})
	if boundary.State != query.BoundaryMatched {
		t.Fatalf("state=%q, want %q; differences=%v", boundary.State, query.BoundaryMatched, boundary.Differences)
	}
	if !contains(boundary.Unresolved, "row-identity-not-asserted") {
		t.Fatalf("the boundary does not record that row identity was not asserted: %v", boundary.Unresolved)
	}
	if !contains(boundary.Unresolved, "business-order-not-asserted") {
		t.Fatalf("the boundary does not record that business order was not asserted: %v", boundary.Unresolved)
	}
}

// NULL and zero are different values, and the comparison says so. Reading NULL as
// zero is one of #2387's named negative cases.
func TestNullAndZeroAreADifference(t *testing.T) {
	expected := []query.BoundaryRow{{
		Cells: map[string]query.BoundaryCell{"order_id": query.TextCell("O3"), "total": query.DecimalCell("0")},
	}}
	observed := []query.BoundaryRow{{
		Cells: map[string]query.BoundaryCell{"order_id": query.TextCell("O3"), "total": query.NullCell()},
	}}
	boundary := query.BuildBoundary(query.Boundary{
		ScopeID:  "scope:cte:order_total",
		Columns:  []string{"order_id", "total"},
		Expected: expected,
		Observed: &query.Observation{Rows: observed, Complete: true},
	})
	if boundary.State != query.BoundaryMismatched {
		t.Fatalf("state=%q, want mismatched: NULL is not zero", boundary.State)
	}
	if len(boundary.Differences) != 1 {
		t.Fatalf("differences=%v, want one cell difference", boundary.Differences)
	}
	difference := boundary.Differences[0]
	if difference.Kind != query.DifferenceCell || difference.Column != "total" {
		t.Fatalf("difference=%+v, want a cell difference on total", difference)
	}
	if difference.Expected != query.BoundaryCellZero || difference.Observed != query.BoundaryCellNull {
		t.Fatalf("difference kinds expected=%q observed=%q, want zero/null",
			difference.Expected, difference.Observed)
	}
}

// A missing row and an unexpected row are different differences: the first means
// the expectation has something the execution did not produce, the second the
// reverse. Collapsing them would lose which side is short.
func TestMissingAndUnexpectedRowsAreDifferentDifferences(t *testing.T) {
	expected := orderTotalExpected()
	// The observation drops O3 and adds an extra row.
	observed := []query.BoundaryRow{
		{Cells: map[string]query.BoundaryCell{"order_id": query.TextCell("O1"), "total": query.DecimalCell("600")}},
		{Cells: map[string]query.BoundaryCell{"order_id": query.TextCell("O2"), "total": query.TextCell("400")}},
		{Cells: map[string]query.BoundaryCell{"order_id": query.TextCell("O9"), "total": query.DecimalCell("1")}},
	}
	boundary := query.BuildBoundary(query.Boundary{
		ScopeID:  "scope:cte:order_total",
		Columns:  []string{"order_id", "total"},
		Expected: expected,
		Observed: &query.Observation{Rows: observed, Complete: true},
	})
	if boundary.State != query.BoundaryMismatched {
		t.Fatalf("state=%q, want mismatched", boundary.State)
	}
	var sawCell bool
	for _, difference := range boundary.Differences {
		if difference.Kind == query.DifferenceCell && difference.Row == 3 {
			sawCell = true
		}
	}
	if !sawCell {
		t.Fatalf("the third row's difference was not reported as a cell difference: %v", boundary.Differences)
	}
}

// An observation that did not reach its end cannot support a match, even when
// every row it returned agrees. A partial read shown as a match is the "partial
// success shown as success" case QX-02 forbids.
func TestAnIncompleteObservationCannotMatch(t *testing.T) {
	boundary := query.BuildBoundary(query.Boundary{
		ScopeID:  "scope:cte:line_amount",
		Columns:  []string{"order_id", "line_no", "amount"},
		Expected: lineAmountExpected(),
		Observed: &query.Observation{
			Rows:             lineAmountExpected()[:1],
			Complete:         false,
			IncompleteReason: "read stopped after row 1",
		},
	})
	if boundary.State != query.BoundaryObservationIncomplete {
		t.Fatalf("state=%q, want %q", boundary.State, query.BoundaryObservationIncomplete)
	}
	var found bool
	for _, unresolved := range boundary.Unresolved {
		if unresolved == "observation-incomplete: read stopped after row 1" {
			found = true
		}
	}
	if !found {
		t.Fatalf("the incomplete observation's reason is not recorded: %v", boundary.Unresolved)
	}
}

// An execution that returned no rows is a non-nil empty observation, which
// compares against an expectation of no rows as a match. It is different from not
// having run at all.
func TestAnEmptyObservationIsNotTheSameAsNoObservation(t *testing.T) {
	empty := query.BuildBoundary(query.Boundary{
		ScopeID:  "scope:cte:line_amount",
		Columns:  []string{"order_id", "line_no", "amount"},
		Expected: []query.BoundaryRow{},
		Observed: &query.Observation{Rows: []query.BoundaryRow{}, Complete: true},
	})
	if empty.State != query.BoundaryMatched {
		t.Fatalf("an empty expected and empty observed is a match; state=%q", empty.State)
	}

	unrun := query.BuildBoundary(query.Boundary{
		ScopeID:  "scope:cte:line_amount",
		Columns:  []string{"order_id", "line_no", "amount"},
		Expected: []query.BoundaryRow{},
	})
	if unrun.State != query.BoundaryNotObserved {
		t.Fatalf("an unexecuted boundary with no expected rows is not-observed; state=%q", unrun.State)
	}
}

// The projection counts each state and keeps the boundaries in the order given,
// so a reader follows the stages and the summary is not a substitute for them.
func TestTheProjectionKeepsStageOrderAndCountsStates(t *testing.T) {
	projection := query.BuildStageProjection("app.customer_totals", []query.Boundary{
		{ScopeID: "scope:cte:line_amount", Columns: []string{"order_id", "line_no", "amount"},
			Expected: lineAmountExpected(), Observed: &query.Observation{Rows: lineAmountExpected(), Complete: true}},
		{ScopeID: "scope:cte:order_total", Columns: []string{"order_id", "total"},
			Expected: orderTotalExpected()},
		{ScopeID: "scope:root", Columns: []string{"customer_id", "total"},
			Expected: rootExpected(), Observed: &query.Observation{Rows: rootExpected(), Complete: true}},
	})
	if len(projection.Boundaries) != 3 {
		t.Fatalf("boundaries=%d, want 3", len(projection.Boundaries))
	}
	order := []string{}
	for _, boundary := range projection.Boundaries {
		order = append(order, boundary.ScopeID)
	}
	want := "scope:cte:line_amount,scope:cte:order_total,scope:root"
	if got := joinStrings(order); got != want {
		t.Fatalf("boundary order=%s, want %s", got, want)
	}
	if projection.Summary.Matched != 2 || projection.Summary.NotObserved != 1 {
		t.Fatalf("summary=%+v, want 2 matched and 1 not-observed", projection.Summary)
	}
	if projection.Summary.Boundaries != 3 {
		t.Fatalf("summary boundaries=%d, want 3", projection.Summary.Boundaries)
	}
}

// Display order is declared, and no field claims business order. #2387 forbids
// promoting a display order to a row's business rank.
func TestDisplayOrderIsDeclaredAndNotABusinessClaim(t *testing.T) {
	boundary := query.BuildBoundary(query.Boundary{
		ScopeID:  "scope:root",
		Columns:  []string{"customer_id", "total"},
		Expected: rootExpected(),
	})
	if boundary.DisplayOrder != query.DisplayOrderAsDeclared {
		t.Fatalf("displayOrder=%q, want %q", boundary.DisplayOrder, query.DisplayOrderAsDeclared)
	}
	if !contains(boundary.Unresolved, "business-order-not-asserted") {
		t.Fatalf("the boundary does not record that business order was not asserted: %v", boundary.Unresolved)
	}
}

// Absent and NULL are different: absence is a column the row does not carry,
// NULL is a value the source produced.
func TestAbsentAndNullAreDifferentCellKinds(t *testing.T) {
	expected := []query.BoundaryRow{{Cells: map[string]query.BoundaryCell{
		"order_id": query.TextCell("O3"), "total": query.AbsentCell(),
	}}}
	observed := []query.BoundaryRow{{Cells: map[string]query.BoundaryCell{
		"order_id": query.TextCell("O3"), "total": query.NullCell(),
	}}}
	boundary := query.BuildBoundary(query.Boundary{
		ScopeID: "scope:root", Columns: []string{"order_id", "total"},
		Expected: expected, Observed: &query.Observation{Rows: observed, Complete: true},
	})
	if boundary.State != query.BoundaryMismatched {
		t.Fatalf("state=%q, want mismatched: absent is not NULL", boundary.State)
	}
	if boundary.Differences[0].Expected != query.BoundaryCellAbsent ||
		boundary.Differences[0].Observed != query.BoundaryCellNull {
		t.Fatalf("difference=%+v, want absent/null", boundary.Differences[0])
	}
}

// The same projection twice produces the same bytes, so two readers comparing it
// are comparing the same observation.
func TestTheProjectionIsReproducible(t *testing.T) {
	build := func() query.StageProjection {
		return query.BuildStageProjection("app.customer_totals", []query.Boundary{
			{ScopeID: "scope:cte:order_total", Columns: []string{"order_id", "total"},
				Expected: orderTotalExpected(), Observed: &query.Observation{Rows: orderTotalExpected(), Complete: true}},
		})
	}
	first, err := json.Marshal(build())
	if err != nil {
		t.Fatal(err)
	}
	second, err := json.Marshal(build())
	if err != nil {
		t.Fatal(err)
	}
	if string(first) != string(second) {
		t.Fatalf("two projections differ:\n%s\n%s", first, second)
	}
}

func joinStrings(values []string) string {
	out := ""
	for i, value := range values {
		if i > 0 {
			out += ","
		}
		out += value
	}
	return out
}

func contains(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

// A row set shorter than the expectation produces a missing difference; a longer
// one produces an unexpected difference. These are different claims about which
// side is short, so they are different kinds rather than one "row count differs".
func TestShorterAndLongerObservationsReportDifferentKinds(t *testing.T) {
	short := query.BuildBoundary(query.Boundary{
		ScopeID: "scope:cte:order_total", Columns: []string{"order_id", "total"},
		Expected: orderTotalExpected(),
		Observed: &query.Observation{Rows: orderTotalExpected()[:2], Complete: true},
	})
	if short.State != query.BoundaryMismatched {
		t.Fatalf("a short observation: state=%q, want mismatched", short.State)
	}
	if len(short.Differences) != 1 || short.Differences[0].Kind != query.DifferenceMissing {
		t.Fatalf("a short observation: differences=%v, want one %s", short.Differences, query.DifferenceMissing)
	}
	if short.Differences[0].Row != 3 {
		t.Fatalf("the missing row is reported at position %d, want 3", short.Differences[0].Row)
	}

	long := query.BuildBoundary(query.Boundary{
		ScopeID: "scope:cte:order_total", Columns: []string{"order_id", "total"},
		Expected: orderTotalExpected()[:2],
		Observed: &query.Observation{Rows: orderTotalExpected(), Complete: true},
	})
	if long.State != query.BoundaryMismatched {
		t.Fatalf("a long observation: state=%q, want mismatched", long.State)
	}
	if len(long.Differences) != 1 || long.Differences[0].Kind != query.DifferenceUnexpected {
		t.Fatalf("a long observation: differences=%v, want one %s", long.Differences, query.DifferenceUnexpected)
	}
	if long.Differences[0].Row != 3 {
		t.Fatalf("the unexpected row is reported at position %d, want 3", long.Differences[0].Row)
	}
}

// The decimal and text cell kinds are distinct values, and a decimal that is not
// zero keeps its text while a textual value is not read as a number.
func TestDecimalAndTextCellsAreDifferentKinds(t *testing.T) {
	decimal := query.DecimalCell("600")
	if decimal.Kind != query.BoundaryCellDecimal {
		t.Fatalf("DecimalCell(600) kind=%q, want %q", decimal.Kind, query.BoundaryCellDecimal)
	}
	if decimal.Text != "600" {
		t.Fatalf("DecimalCell(600) text=%q, want 600", decimal.Text)
	}

	text := query.TextCell("O1")
	if text.Kind != query.BoundaryCellText {
		t.Fatalf("TextCell(O1) kind=%q, want %q", text.Kind, query.BoundaryCellText)
	}
	if text.Text != "O1" {
		t.Fatalf("TextCell(O1) text=%q, want O1", text.Text)
	}

	// A decimal spelling of zero is the zero kind, not the decimal kind, so a
	// caller can find zeros without matching text.
	if zero := query.DecimalCell("0.00"); zero.Kind != query.BoundaryCellZero {
		t.Fatalf("DecimalCell(0.00) kind=%q, want %q", zero.Kind, query.BoundaryCellZero)
	}
}
