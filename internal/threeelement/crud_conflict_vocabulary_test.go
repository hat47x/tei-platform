package threeelement

import (
	"encoding/json"
	"testing"
)

// CRUDConflictStatus answers one question: does a declared CRUD and a derived
// operation set disagree about this pair? A consumer must branch on the value; an
// empty ContradictoryCRUDs list does not by itself mean "no conflict", because the
// opposition can come from Operations. The two values were prose literals written in
// validate.go and asserted as literals in a dozen tests.
//
// These expectations publish the set and tie it to the two paths that produce it.

// The vocabulary is exactly the two constants.
func TestCRUDConflictStatusVocabularyIsClosed(t *testing.T) {
	published := CRUDConflictStatuses()
	if len(published) != 2 {
		t.Fatalf("CRUDConflictStatuses() has %d values, want 2: %v", len(published), published)
	}
	for _, value := range []string{CRUDConflictNone, CRUDConflictRequiresReview} {
		if _, ok := crudConflictStatuses[value]; !ok {
			t.Fatalf("%q is not in the published set", value)
		}
	}

	seen := map[string]bool{}
	for _, value := range published {
		if seen[value] {
			t.Fatalf("duplicate crudConflictStatus %q", value)
		}
		seen[value] = true
	}

	// A caller mutating the returned slice must not change the package's vocabulary.
	published[0] = "mutated"
	if CRUDConflictStatuses()[0] == "mutated" {
		t.Fatalf("CRUDConflictStatuses returned the package slice itself")
	}
}

// A clean model reports the none value, and a model whose declared CRUD disagrees with
// its operations reports the review value.
func TestCRUDConflictStatusUsesTheConstantsOnBothPaths(t *testing.T) {
	clean := NewThreeElementModel("clean", "Clean")
	clean.FunctionElements = []FunctionElement{{
		ID: "f", Name: "F",
		Operations: []FunctionOperation{{DataID: "d", Operations: "R"}},
	}}
	clean.DataElements = []DataElement{{ID: "d", Name: "D"}}
	if status := ValidateModel(clean).CRUDConflictStatus; status != CRUDConflictNone {
		t.Fatalf("clean model reported %q, want %s", status, CRUDConflictNone)
	}

	conflicted := NewThreeElementModel("conflicted", "Conflicted")
	conflicted.FunctionElements = []FunctionElement{{
		ID: "f", Name: "F",
		Operations: []FunctionOperation{{DataID: "d", Operations: "R"}},
	}}
	conflicted.DataElements = []DataElement{{ID: "d", Name: "D"}}
	// The declaration claims write access the operations do not.
	conflicted.CRUDDefinitions = []CRUDDefinition{{
		ID: "crud", FunctionID: "f", DataID: "d", Create: true, Source: CRUDSourceDeclared,
	}}
	if status := ValidateModel(conflicted).CRUDConflictStatus; status != CRUDConflictRequiresReview {
		t.Fatalf("conflicted model reported %q, want %s", status, CRUDConflictRequiresReview)
	}
}

// Every report serialises the status as one of the published values, so a consumer
// switching on the JSON field never sees an unknown string.
func TestCRUDConflictStatusJSONIsInThePublishedSet(t *testing.T) {
	for _, model := range []ThreeElementModel{
		NewThreeElementModel("clean", "Clean"),
		func() ThreeElementModel {
			m := NewThreeElementModel("conflicted", "Conflicted")
			m.FunctionElements = []FunctionElement{{
				ID: "f", Name: "F",
				Operations: []FunctionOperation{{DataID: "d", Operations: "R"}},
			}}
			m.DataElements = []DataElement{{ID: "d", Name: "D"}}
			m.CRUDDefinitions = []CRUDDefinition{{
				ID: "crud", FunctionID: "f", DataID: "d", Create: true, Source: CRUDSourceDeclared,
			}}
			return m
		}(),
	} {
		report := ValidateModel(model)
		raw, err := json.Marshal(report)
		if err != nil {
			t.Fatalf("encode report: %v", err)
		}
		var decoded struct {
			CRUDConflictStatus string `json:"crudConflictStatus"`
		}
		if err := json.Unmarshal(raw, &decoded); err != nil {
			t.Fatalf("decode report: %v", err)
		}
		if _, ok := crudConflictStatuses[decoded.CRUDConflictStatus]; !ok {
			t.Fatalf("serialised crudConflictStatus %q is outside the published set", decoded.CRUDConflictStatus)
		}
	}
}
