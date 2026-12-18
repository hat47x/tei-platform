package notebook

import (
	"math"
	"strings"
	"testing"
)

// TestReferenceComparisonMatchesNativeOrder is the lowering's correctness
// check: every numeric comparison the adapter claims to lower must answer the
// same as the notebook native comparator, for values on both sides of the
// boundary and at it.
func TestReferenceComparisonMatchesNativeOrder(t *testing.T) {
	pairs := [][2]float64{{-1, 0}, {0, 0}, {1, 0}, {10, 20}, {20, 10}, {20, 20}, {100, 99}, {99, 100}}
	for _, pair := range pairs {
		left, right := Number(pair[0]), Number(pair[1])
		for _, op := range []string{"<", "<=", ">", ">="} {
			result, lowered := sharedComparison(op, left, right)
			if !lowered {
				t.Fatalf("%v %s %v was not lowered", pair[0], op, pair[1])
			}
			comparison, err := compareValues(left, right)
			if err != nil {
				t.Fatal(err)
			}
			want := false
			switch op {
			case "<":
				want = comparison < 0
			case "<=":
				want = comparison <= 0
			case ">":
				want = comparison > 0
			case ">=":
				want = comparison >= 0
			}
			if result != want {
				t.Fatalf("%v %s %v: lowered=%v native=%v", pair[0], op, pair[1], result, want)
			}
		}
	}
}

// TestReferenceComparisonTruthAndEmptyText fixes the two non-numeric
// mappings; the expected answers are written here, not read from the adapter.
func TestReferenceComparisonTruthAndEmptyText(t *testing.T) {
	cases := []struct {
		op    string
		left  Value
		right Value
		want  bool
	}{
		{"==", TruthValue(false), TruthValue(false), true},
		{"==", TruthValue(true), TruthValue(false), false},
		{"==", TruthValue(true), TruthValue(true), true},
		{"!=", TruthValue(false), TruthValue(true), true},
		{"==", TextValue("x"), TextValue(""), false},
		{"==", TextValue(""), TextValue(""), true},
		{"!=", TextValue("x"), TextValue(""), true},
		{"!=", TextValue(""), TextValue(""), false},
	}
	for _, test := range cases {
		result, lowered := sharedComparison(test.op, test.left, test.right)
		if !lowered {
			t.Fatalf("%v %s %v was not lowered", test.left, test.op, test.right)
		}
		if result != test.want {
			t.Fatalf("%v %s %v=%v want %v", test.left, test.op, test.right, result, test.want)
		}
	}
}

// TestReferenceComparisonLeavesUnsupportedShapesNative records the boundary:
// null, non-finite numbers, text equality other than empty, and number equality
// are not lowered.
func TestReferenceComparisonLeavesUnsupportedShapesNative(t *testing.T) {
	cases := []struct {
		op    string
		left  Value
		right Value
	}{
		{"<", Null(), Number(1)},
		{"==", Number(1), Number(1)},
		{"!=", TextValue("x"), TextValue("y")},
		{"<", Number(math.NaN()), Number(1)},
		{"<", Number(math.Inf(1)), Number(1)},
		{"==", TruthValue(true), TextValue("true")},
	}
	for _, test := range cases {
		if _, lowered := sharedComparison(test.op, test.left, test.right); lowered {
			t.Fatalf("%v %s %v was lowered but is outside the contract", test.left, test.op, test.right)
		}
	}
}

// TestFilterWithLoweredPredicateMatchesIndependentExpected checks the cell
// surface: the rows a filter keeps must be exactly the hand-written expectation
// for each lowered comparison.
func TestFilterWithLoweredPredicateMatchesIndependentExpected(t *testing.T) {
	table := &Table{
		Columns: []Column{{Name: "region", Kind: KindText}, {Name: "amount", Kind: KindNumber}, {Name: "active", Kind: KindTruth}},
		Rows: [][]Value{
			{TextValue("East"), Number(10), TruthValue(true)},
			{TextValue("West"), Number(100), TruthValue(false)},
			{TextValue("North"), Number(101), TruthValue(true)},
			{TextValue("South"), Number(0), TruthValue(false)},
		},
	}
	cases := []struct {
		cell    string
		regions []string
	}{
		{"rows2 = filter(rows, amount <= 100)", []string{"East", "West", "South"}},
		{"rows2 = filter(rows, amount < 100)", []string{"East", "South"}},
		{"rows2 = filter(rows, amount >= 100)", []string{"West", "North"}},
		{"rows2 = filter(rows, amount > 100)", []string{"North"}},
		{"rows2 = filter(rows, active == false)", []string{"West", "South"}},
		{`rows2 = filter(rows, region == "")`, []string{}},
		{`rows2 = filter(rows, region != "")`, []string{"East", "West", "North", "South"}},
	}
	for _, test := range cases {
		session := NewSession(SessionOptions{})
		session.bindings["rows"] = TableValue(table)
		observations, err := session.Execute(test.cell)
		if err != nil {
			t.Fatalf("%s: %v", test.cell, err)
		}
		result := observations[0].Value.Table
		if result.Height() != len(test.regions) {
			t.Fatalf("%s rows=%d want %d", test.cell, result.Height(), len(test.regions))
		}
		for i, region := range test.regions {
			if result.Rows[i][0].Text != region {
				t.Fatalf("%s row %d=%q want %q", test.cell, i, result.Rows[i][0].Text, region)
			}
		}
	}
}

// TestLoweredPredicateDoesNotHideNull records the chosen boundary: a null
// comparison is still an error, not a false row, even though the shared
// scalar operations never receive absence.
func TestLoweredPredicateDoesNotHideNull(t *testing.T) {
	table := &Table{
		Columns: []Column{{Name: "amount", Kind: KindNumber}},
		Rows:    [][]Value{{Null()}, {Number(10)}},
	}
	session := NewSession(SessionOptions{})
	session.bindings["rows"] = TableValue(table)
	if _, err := session.Execute(`filter(rows, amount <= 10)`); err == nil || !strings.Contains(err.Error(), "null has no order") {
		t.Fatalf("error=%v", err)
	}
}

// TestFilterDoesNotSkipNullAfterMatch pins the row-specific consequence of the
// boundary above: a predicate that already matched an earlier row must still
// abort on a later null comparison instead of returning the rows it kept so
// far. The guarded form is the expectation a domain reader would write by
// hand: isNull() short-circuits the order comparison, so only 4 is kept.
func TestFilterDoesNotSkipNullAfterMatch(t *testing.T) {
	table := &Table{
		Columns: []Column{{Name: "qty", Kind: KindNumber}},
		Rows:    [][]Value{{Number(4)}, {Null()}, {Number(6)}},
	}
	session := NewSession(SessionOptions{})
	defer session.Close()
	session.bindings["rows"] = TableValue(table)

	observations, err := session.Execute(`filter(rows, qty <= 5)`)
	if err == nil {
		t.Fatal("a null comparison after a matching row was not reported")
	}
	if !strings.Contains(err.Error(), "filter row 2") || !strings.Contains(err.Error(), "null has no order") {
		t.Fatalf("error=%v", err)
	}
	if len(observations) != 0 {
		t.Fatalf("observations=%d want 0", len(observations))
	}

	observations, err = session.Execute(`filter(rows, !isNull(qty) && qty <= 5)`)
	if err != nil {
		t.Fatalf("guarded filter: %v", err)
	}
	if len(observations) != 1 {
		t.Fatalf("observations=%d want 1", len(observations))
	}
	result := observations[0].Value.Table
	if result.Height() != 1 {
		t.Fatalf("rows=%d want 1", result.Height())
	}
	if result.Rows[0][0].Number != 4 {
		t.Fatalf("kept qty=%v want 4", result.Rows[0][0])
	}
}
