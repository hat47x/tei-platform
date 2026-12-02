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
	"strings"
	"testing"

	"tei/internal/semantic/validationeval"
)

// predicateTypes are the input types the signature decision names: number,
// calendar date, text, truth, any, and presence. `presence` reads whether a
// value is there rather than which value it is (section 5), and it is listed
// here because it answers satisfied/not-satisfied like the others.
var predicateTypes = []string{"number", "day", "text", "truth", "any", "presence"}

// implementationTypeForm reports which type and which record/row form an
// implementation name states. The registry names the row-set form with
// `every-`, which is the spelling the examples use (`of each row`).
//
// It was first called implementationForm, which collided with the helper of the
// same name in type_form_matrix_test.go that reads the registry's decision
// function. Both measure form, from different evidence, so they keep separate
// names rather than one trying to serve both questions.
func implementationTypeForm(id string) (typ, form string) {
	parts := strings.Split(id, ".")
	if len(parts) != 3 {
		return "", ""
	}
	typ, name := parts[1], parts[2]
	form = "one"
	if strings.HasPrefix(name, "every-") {
		form = "row"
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
		typ, form := implementationTypeForm(implementation.ID)
		if typ == "" {
			t.Fatalf("implementation %q does not name a type and a form", implementation.ID)
		}
		key := typ + "/" + form
		if cell[key] == nil {
			cell[key] = map[string][]string{}
		}
		evidence := implementationEvidence[implementation.ID]
		cell[key][implementation.ID] = append(cell[key][implementation.ID], evidence)
	}

	for _, typ := range predicateTypes {
		for _, form := range []string{"one", "row"} {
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
		typ, _ := implementationTypeForm(implementation.ID)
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
