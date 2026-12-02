//go:build !tei_repair_only

// plan/NOW.md road item 5 asks that the remainder be closed as an inventory:
// every type, in both the one-record and the row-set form, is decided on real
// PostgreSQL rows.
//
// The guard in shipped_impl_db_coverage_test.go checks every shipped
// implementation one by one. It cannot see a *missing* cell: if a type never
// gained a row-set implementation at all, every implementation that does exist
// would still have evidence, and nothing would fail. This test reads the
// registry as a table instead — types across, forms down — and requires a cell
// in each place.
//
// The table is written from the decision in
// plan/design/RULE_NORMAL_FORM_AND_OPERATOR_SIGNATURE_DECISION_2026-11.md:
// section 3 makes the range (one value / every row's value) a part of the
// signature, so a form is not optional for a type; and section 8.4 makes the
// value a typed one, so a type is not optional for a form.
package shippedcoverage_test

import (
	"testing"

	"tei/internal/semantic/validationeval"
)

// predicateTypes are the input types the signature decision names: number,
// calendar date, text, truth, any, and presence. `presence` reads whether a
// value is there rather than which value it is (section 5), and it is listed
// here because it answers satisfied/not-satisfied like the others.
var predicateTypes = []string{"number", "date", "text", "truth", "any", "presence"}

// inventoryCell reports which (type, form) cell an implementation occupies. The
// type is the one the registry states for the implementation's input; the form
// is read from the decision function the registry carries, the same way
// type_form_matrix_test.go reads it, so a name cannot fake a cell.
func inventoryCell(i validationeval.NamedImplementation) (typ, form string) {
	typ = string(i.Input)
	switch {
	case i.Number != nil, i.Numbers != nil, i.Values != nil, i.Presence != nil:
		form = "one-record"
	case i.NumberRows != nil, i.ValueRows != nil, i.PresenceRows != nil:
		form = "all-rows"
	}
	return typ, form
}

// TestEveryTypeIsDecidedInBothFormsOnRealRows is the inventory: each type ×
// form cell must hold at least one shipped implementation, and that
// implementation must name evidence the postgres workflow requires.
func TestEveryTypeIsDecidedInBothFormsOnRealRows(t *testing.T) {
	required := requiredTestNames(t)
	if len(required) == 0 {
		t.Fatal("the workflow names no required tests; the guard would be vacuous")
	}
	realDB := realDatabaseTestNames(t)
	if len(realDB) == 0 {
		t.Fatal("no real-database test found; the guard would be vacuous")
	}

	// cell holds the implementations of one (type, form), each with its evidence.
	cell := map[string]map[string][]string{}
	for _, implementation := range validationeval.BuiltinImplementations() {
		typ, form := inventoryCell(implementation)
		if typ == "" || form == "" {
			t.Fatalf("implementation %q carries no input type or no decision function", implementation.ID)
		}
		key := typ + "/" + form
		if cell[key] == nil {
			cell[key] = map[string][]string{}
		}
		evidence := implementationEvidence[implementation.ID]
		cell[key][implementation.ID] = append(cell[key][implementation.ID], evidence)
	}

	for _, typ := range predicateTypes {
		for _, form := range []string{"one-record", "all-rows"} {
			key := typ + "/" + form
			implementations := cell[key]
			if len(implementations) == 0 {
				t.Errorf("type %s has no shipped implementation in the %s form; "+
					"road item 5 asks for both forms of every type, so add one or say why this type has no %s form",
					typ, form, form)
				continue
			}
			// One implementation of the cell must carry usable evidence: an
			// implementation whose test the workflow does not require leaves
			// the cell undecided in CI even though it exists.
			usable := 0
			for id, named := range implementations {
				for _, evidence := range named {
					if evidence != "" && realDB[evidence] && required[evidence] {
						usable++
						break
					}
					t.Errorf("%s is the only implementation of %s, but its evidence %q is not a required real-DB test",
						id, key, evidence)
				}
			}
			if usable == 0 {
				t.Errorf("type %s in the %s form has implementations but no required real-DB test; "+
					"the cell is not decided on real rows", typ, form)
			}
		}
	}

	// A type in the registry that the table does not list would make the table
	// incomplete in the other direction: the inventory would silently skip a
	// type someone added.
	for _, implementation := range validationeval.BuiltinImplementations() {
		typ, _ := inventoryCell(implementation)
		listed := false
		for _, want := range predicateTypes {
			if typ == want {
				listed = true
				break
			}
		}
		if !listed {
			t.Errorf("the registry ships %s of type %s, which the inventory table does not list", implementation.ID, typ)
		}
	}
}
