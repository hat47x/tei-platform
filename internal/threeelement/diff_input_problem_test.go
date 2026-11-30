package threeelement

import (
	"os"
	"strings"
	"testing"
)

// #6369: DiffModels compared two models without checking whether either passes
// Validate. A model with a duplicated data id still produced ok:true and a
// changed entry, so a consumer that read only `changed` took it as a change
// between two sound models. The diff now names the invalid inputs.

// An invalid `after` is named, with the failing code.
func TestDiffNamesAnInvalidAfterInput(t *testing.T) {
	before := NewThreeElementModel("m", "Same")
	before.DataElements = []DataElement{{ID: "order", Name: "Order"}}

	after := NewThreeElementModel("m2", "Same")
	after.DataElements = []DataElement{
		{ID: "order", Name: "Order"},
		{ID: "order", Name: "Order duplicate"},
	}

	diff := DiffModels(before, after)
	if len(diff.InputProblems) != 1 {
		t.Fatalf("input problems = %+v", diff.InputProblems)
	}
	problem := diff.InputProblems[0]
	if problem.Side != "after" {
		t.Fatalf("side = %q, want after", problem.Side)
	}
	if problem.Model != "m2" {
		t.Fatalf("modelId = %q, want m2", problem.Model)
	}
	if len(problem.Codes) != 1 || !strings.Contains(problem.Codes[0], "DUPLICATE") {
		t.Fatalf("codes = %v, want the duplicate-data code", problem.Codes)
	}
}

// Both sides can be invalid, and each is reported separately.
func TestDiffNamesBothInvalidInputs(t *testing.T) {
	broken := func(id string) ThreeElementModel {
		m := NewThreeElementModel(id, "Broken")
		m.DataElements = []DataElement{{ID: "d", Name: "A"}, {ID: "d", Name: "B"}}
		return m
	}
	diff := DiffModels(broken("left"), broken("right"))
	if len(diff.InputProblems) != 2 {
		t.Fatalf("input problems = %+v", diff.InputProblems)
	}
	sides := map[string]bool{}
	for _, problem := range diff.InputProblems {
		sides[problem.Side] = true
	}
	if !sides["before"] || !sides["after"] {
		t.Fatalf("sides = %v, want before and after", sides)
	}
}

// Two valid models produce no input problem, so the field is absent on the normal
// path and the response does not change shape for sound inputs.
func TestDiffOfValidInputsNamesNoProblem(t *testing.T) {
	before := NewThreeElementModel("m", "Same")
	before.DataElements = []DataElement{{ID: "order", Name: "Order"}}
	after := NewThreeElementModel("m", "Same")
	after.DataElements = []DataElement{{ID: "order", Name: "Renamed"}}

	diff := DiffModels(before, after)
	if len(diff.InputProblems) != 0 {
		t.Fatalf("a valid pair reported input problems: %+v", diff.InputProblems)
	}
	if len(diff.Changed) != 1 {
		t.Fatalf("the comparison was not produced: %+v", diff.Changed)
	}
}

// The comparison is NOT suppressed for invalid inputs: a reader may need to see
// what a broken document would change. The field states the fact, and the
// authority limits say the problem is named rather than repaired.
func TestDiffStillComparesInvalidInputsButSaysSo(t *testing.T) {
	before := NewThreeElementModel("m", "Same")
	before.DataElements = []DataElement{{ID: "order", Name: "Order"}}
	after := NewThreeElementModel("m", "Same")
	after.DataElements = []DataElement{
		{ID: "order", Name: "Order"},
		{ID: "order", Name: "Duplicate"},
	}

	diff := DiffModels(before, after)
	if len(diff.InputProblems) == 0 {
		t.Fatalf("the invalid input was not named")
	}
	found := false
	for _, limit := range diff.AuthorityLimits {
		if limit == "input-problems-are-named-not-repaired" {
			found = true
		}
	}
	if !found {
		t.Fatalf("authorityLimits do not state that problems are named, not repaired: %v", diff.AuthorityLimits)
	}
}

// The two shipped fixtures are valid, so their comparison names no problem.
func TestShippedModelsDiffWithoutInputProblems(t *testing.T) {
	for _, name := range []string{"order-system", "tei-self-model"} {
		raw, err := os.ReadFile("../../testdata/three-element/" + name + "/model.json")
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		model, err := DecodeModel(raw)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if len(DiffModels(model, model).InputProblems) != 0 {
			t.Fatalf("%s reported its own model as an invalid input", name)
		}
	}
}
