package dslsurface

import (
	"math"
	"path/filepath"
	"strings"
	"testing"
)

// The expected answers were written by hand from the product's contract
// (internal/semantic/validationeval/reading.go, decideRelationUnique) before
// this evaluator was changed, by someone other than its author (#5847).
// A row is a value, `null` or `unread`.
func TestUniqueAnswersAsTheProductDoes(t *testing.T) {
	w := lowerFiles(t, filepath.Join("fixtures", "sales.demo.dsl"))
	for _, c := range []struct{ coverage, rows, want string }{
		{CoverageComplete, "", StateSatisfied},
		{CoverageComplete, "1 2", StateSatisfied},
		{CoverageComplete, "1 1", StateNotSatisfied},
		{CoverageComplete, "1 null", StateSatisfied},
		{CoverageComplete, "null", StateSatisfied},
		{CoverageComplete, "null null", StateUndecided},
		{CoverageComplete, "unread", StateSatisfied},
		{CoverageComplete, "unread 1", StateUndecided},
		{CoverageComplete, "1 unread", StateUndecided},
		{CoverageComplete, "1 unread null 1", StateNotSatisfied},
		{CoverageComplete, "1 null 1", StateNotSatisfied},
		{CoverageComplete, "null 1 1", StateNotSatisfied},
		{CoverageComplete, "1 1 unread", StateNotSatisfied},
		{CoverageComplete, "1 null null 2", StateUndecided},
		{CoverageComplete, "null null 1", StateUndecided},
		{CoverageComplete, "1 2 null", StateSatisfied},
		{CoveragePartial, "1 2", StateUndecided},
		{CoveragePartial, "1 1", StateNotSatisfied},
		{CoveragePartial, "1 unread null null 1", StateNotSatisfied},
		{CoveragePartial, "1 unread", StateUndecided},
		{CoveragePartial, "null null", StateUndecided},
		{CoveragePartial, "", StateUndecided},
		{CoveragePartial, "unread", StateUndecided},
		{CoveragePartial, "1 null", StateUndecided},
		{CoveragePartial, "unread null", StateUndecided},
		{CoveragePartial, "null 1 1", StateNotSatisfied},
		{CoveragePartial, "null", StateUndecided},
		{CoverageComplete, "1 2 3", StateSatisfied},
		{CoverageComplete, "unread unread", StateUndecided},
		{CoverageComplete, "unread null 1", StateUndecided},
		{CoverageComplete, "null null unread", StateUndecided},
	} {
		set := RowSet{Coverage: c.coverage}
		for _, cell := range strings.Fields(c.rows) {
			value := TypedValue{Kind: ValueNumber, Number: float64(cell[0] - '0')}
			switch cell {
			case "null":
				value = TypedValue{Kind: ValueAbsent}
			case "unread":
				value = TypedValue{Kind: ValueUnread}
			}
			set.Rows = append(set.Rows, Row{"sales.order_line.line_number": value})
		}
		got, err := w.Decide("sales.order.lines.line_number_unique", Rows{"sales.order_line": set})
		if err != nil {
			t.Fatalf("%s [%s]: %v", c.coverage, c.rows, err)
		}
		if got.State != c.want {
			t.Errorf("%s [%s]: got %+v, want %s", c.coverage, c.rows, got, c.want)
		}
	}
}

func TestUniqueComparesTheValueItself(t *testing.T) {
	number := func(n float64) TypedValue { return TypedValue{Kind: ValueNumber, Number: n} }
	truth := func(b bool) TypedValue { return TypedValue{Kind: ValueTruth, Truth: b} }
	for _, c := range []struct {
		a, b TypedValue
		want string
	}{
		{truth(true), truth(false), StateSatisfied},
		{truth(true), truth(true), StateNotSatisfied},
		{number(0), number(math.Copysign(0, -1)), StateNotSatisfied},
		{number(1), TypedValue{Kind: ValueText, Text: "1"}, StateSatisfied},
	} {
		got, err := decideUnique([]Row{{"a": c.a}, {"a": c.b}}, CoverageComplete, &RuleDecl{Target: "t", Attribute: "a"})
		if err != nil || got.State != c.want {
			t.Errorf("%+v %+v: got %+v %v, want %s", c.a, c.b, got, err, c.want)
		}
	}
}

func TestGroupsPutBothZeroSignsTogether(t *testing.T) {
	row := func(n float64) Row { return Row{"a": {Kind: ValueNumber, Number: n}} }
	groups, unknown, diagnostic := groupIndices([]Row{row(0), row(math.Copysign(0, -1))}, "a")
	if diagnostic != nil || unknown != "" || len(groups) != 1 {
		t.Errorf("groups=%v unknown=%q diagnostic=%v, want one group", groups, unknown, diagnostic)
	}
}
