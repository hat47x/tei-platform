//go:build !tei_repair_only

// This guard pins the quantifier axis of the shipped operator matrix.
package shippedcoverage_test

import (
	"strings"
	"testing"

	"tei/internal/semantic/validationeval"
)

// The type-and-form guard beside this file proves that every input type has
// both forms shipped: one record and all rows of a relation. It says nothing
// about the QUANTIFIER, which is the third axis.
//
// The plan now states that every type carries both a universal (∀) and an
// existential (∃) reading, and that the existential reading is a different
// question rather than the negation of the universal one: "some row holds a
// value" and "every row holds a value" are decided by different folds over the
// same rows, and the empty relation answers them differently.
//
// That claim is prose in a design table, so it can go stale exactly like the
// type-and-form claim did before its guard existed. A `some-` implementation
// removed from the registry would leave every other shipped implementation
// still covered, and no existing test would notice.
//
// This guard therefore pins, per input type, that the universal and the
// existential readings are both shipped in the row form. The one-record form is
// not quantifier-bearing (a single record is not a scope), so it is not part of
// this claim.
//
// The classification reads the implementation's NAME, because the quantifier is
// a property of what the author wrote in the declaration, not of the shape of
// the decision function: `every-` and `some-` implementations of the same type
// share their shape and differ only in the question they answer.
func TestEveryTypeShipsBothQuantifiersOverRows(t *testing.T) {
	// The types the plan promises carry both readings. The names are the
	// registry's own: the calendar-day type is `day`, not `date` (the
	// type-and-form guard beside this file lists them the same way).
	want := []string{"number", "day", "text", "truth", "any", "presence"}

	seen := map[string]map[string]bool{}
	for _, implementation := range validationeval.BuiltinImplementations() {
		// Only the row form is quantifier-bearing.
		if implementationFormFromFunctions(implementation) != "all-rows" {
			continue
		}
		parts := strings.Split(implementation.ID, ".")
		if len(parts) != 3 {
			continue
		}
		kind, name := parts[1], parts[2]
		quantifier := ""
		switch {
		case strings.HasPrefix(name, "every-"):
			quantifier = "universal"
		case strings.HasPrefix(name, "some-"):
			quantifier = "existential"
		default:
			// A row-form implementation that names neither quantifier is
			// reported below as an unpromised reading.
			quantifier = "unquantified"
		}
		if seen[kind] == nil {
			seen[kind] = map[string]bool{}
		}
		seen[kind][quantifier] = true
	}

	for _, kind := range want {
		for _, quantifier := range []string{"universal", "existential"} {
			if !seen[kind][quantifier] {
				t.Errorf("no shipped implementation decides %s inputs in the %s reading over the rows of a relation; "+
					"either ship one or remove the cell from this list deliberately", kind, quantifier)
			}
		}
	}

	// A type outside the promised set, or a row-form implementation that names
	// neither quantifier, means the matrix grew in a way nobody decided. It is
	// reported rather than ignored.
	for kind, quantifiers := range seen {
		promised := false
		for _, wantKind := range want {
			if kind == wantKind {
				promised = true
				break
			}
		}
		if !promised {
			t.Errorf("shipped implementations use input type %q, which is not in the promised matrix", kind)
			continue
		}
		if quantifiers["unquantified"] {
			t.Errorf("a shipped %s implementation decides rows of a relation without naming a quantifier; "+
				"the row form is either universal or existential, and the name says which", kind)
		}
	}
}
