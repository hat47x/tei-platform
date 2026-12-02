//go:build !tei_repair_only

// This guard complements the per-implementation one: it pins the *matrix*.
package shippedcoverage_test

import (
	"testing"

	"tei/internal/semantic/validationeval"
)

// NOW.md road item 5's next change is to close the remaining work as a list of
// "which typed predicate is decided on real database rows". That list has two
// axes: the input type, and the form (one record versus all rows of a relation).
//
// The per-implementation guard already proves that each shipped implementation
// has a required real-DB test. This guard proves the stronger, coarser claim the
// plan states: every (type, form) cell of the matrix is occupied by at least one
// shipped implementation. Without it, a cell could quietly disappear -- say the
// row form for `date` -- and no test would notice, because the surviving
// implementations would still all be covered.
//
// The expected cells are written from the shipped set as it stands, so removing
// an implementation from a cell fails here and the author must decide whether
// the cell is still promised.
func TestEveryTypeAndFormCellHasAShippedImplementation(t *testing.T) {
	// The cells the plan promises: every input type in both forms. `presence`
	// reads whether a value is held, so it has both forms as well.
	want := map[string]map[string]bool{
		"number":   {"one-record": true, "all-rows": true},
		"date":     {"one-record": true, "all-rows": true},
		"text":     {"one-record": true, "all-rows": true},
		"truth":    {"one-record": true, "all-rows": true},
		"any":      {"one-record": true, "all-rows": true},
		"presence": {"one-record": true, "all-rows": true},
	}

	seen := map[string]map[string]bool{}
	for _, implementation := range validationeval.BuiltinImplementations() {
		kind := string(implementation.Input)
		form := decisionForm(implementation)
		if form == "" {
			t.Errorf("implementation %s carries no decision function, so its form is unknown",
				implementation.ID)
			continue
		}
		if seen[kind] == nil {
			seen[kind] = map[string]bool{}
		}
		seen[kind][form] = true
	}

	for kind, forms := range want {
		for form := range forms {
			if !seen[kind][form] {
				t.Errorf("no shipped implementation decides %s inputs in the %s form; "+
					"either ship one or remove the cell from this list deliberately", kind, form)
			}
		}
	}

	// A kind or form outside the promised matrix means the matrix grew; that is a
	// decision, not an accident, so it is reported rather than ignored.
	for kind, forms := range seen {
		if want[kind] == nil {
			t.Errorf("shipped implementations use input type %q, which is not in the promised matrix", kind)
			continue
		}
		for form := range forms {
			if !want[kind][form] {
				t.Errorf("shipped implementations decide %s inputs in an unpromised form %q", kind, form)
			}
		}
	}
}

// decisionForm reports whether the implementation decides one record or all
// rows of a relation. It reads the decision function the registry carries, not
// the implementation's name, so a misnamed entry cannot fake a cell.
//
// This is a different question from `implementationForm` in
// typed_form_inventory_test.go, which reads the NAME. Keeping both is the point:
// the name-based answer and the function-based answer have to agree, and a name
// that claims a form its functions do not carry is exactly what this check
// catches.
func decisionForm(i validationeval.NamedImplementation) string {
	switch {
	case i.Number != nil, i.Numbers != nil, i.Values != nil, i.Presence != nil:
		return "one-record"
	case i.NumberRows != nil, i.ValueRows != nil, i.PresenceRows != nil:
		return "all-rows"
	default:
		return ""
	}
}
