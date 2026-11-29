package threeelement

import (
	"reflect"
	"testing"
)

// These expectations are written from the contract, not from ValidateModel: the
// four limits are statements about the model document kind, so every report
// states them whatever the model happens to declare.

// A reader must be able to learn from the response, without parsing prose, that
// a model file cannot judge value presence, Source position, runtime use, or
// disclosure. Absence of a finding was being read as a finding (#6113).
func TestValidateModelStatesWhatItDoesNotCover(t *testing.T) {
	report := ValidateModel(NewThreeElementModel("probe", "Probe"))
	want := []string{
		"value-presence",
		"source-position",
		"runtime-use",
		"disclosure-scope",
	}
	if !reflect.DeepEqual(report.NotCovered, want) {
		t.Fatalf("notCovered = %v, want %v", report.NotCovered, want)
	}
}

// The statement does not depend on what the model declares: a model with
// elements, a model with findings, and a model with none all state the same
// limits. A per-model list would let a caller think the limits were judged.
func TestNotCoveredDoesNotDependOnTheModel(t *testing.T) {
	empty := ValidateModel(NewThreeElementModel("empty", "Empty"))

	withElements := NewThreeElementModel("full", "Full")
	withElements.DataElements = []DataElement{{ID: "order", Name: "Order"}}
	withElements.FunctionElements = []FunctionElement{{ID: "submit", Name: "Submit",
		Operations: []FunctionOperation{{DataID: "order", Operations: "R"}}}}
	withElements.BusinessElements = []BusinessElement{{ID: "desk", Name: "Desk",
		Activities: []BusinessActivity{{ID: "act", Name: "Act", FunctionIDs: []string{"submit"}}}}}
	withElements.CRUDDefinitions = []CRUDDefinition{{ID: "c1", FunctionID: "submit", DataID: "order", Read: true}}
	full := ValidateModel(withElements)

	// A model with findings states the same limits as a clean one.
	broken := NewThreeElementModel("broken", "Broken")
	broken.DataElements = []DataElement{{Name: "no id"}}
	withFindings := ValidateModel(broken)

	for name, report := range map[string]ValidationReport{
		"empty": empty, "full": full, "with findings": withFindings,
	} {
		if !reflect.DeepEqual(report.NotCovered, empty.NotCovered) {
			t.Fatalf("%s model states different limits: %v", name, report.NotCovered)
		}
	}
}

// The four limits are a closed set: a caller branches on them, so a value that
// silently disappears or appears changes the contract.
func TestNotCoveredIsTheClosedSetTheConstantsName(t *testing.T) {
	want := map[string]bool{
		NotCoveredValuePresence:  false,
		NotCoveredSourcePosition: false,
		NotCoveredRuntimeUse:     false,
		NotCoveredDisclosure:     false,
	}
	report := ValidateModel(NewThreeElementModel("probe", "Probe"))
	for _, value := range report.NotCovered {
		if _, known := want[value]; !known {
			t.Fatalf("notCovered carries %q, which is not one of the declared limits", value)
		}
		if want[value] {
			t.Fatalf("%q is listed twice", value)
		}
		want[value] = true
	}
	if len(want) != 4 {
		t.Fatalf("this test names %d limits; the report carries %d", len(want), len(report.NotCovered))
	}
	for value, seen := range want {
		if !seen {
			t.Fatalf("%q is declared but the report does not state it", value)
		}
	}
}

// The limits are about the model document; they must not be read as a claim
// that the application was observed. `ok` stays what it was, and the statement
// is additive, so a Consumer that ignores it sees the same report as before.
func TestNotCoveredLeavesOKAndItsScopeUnchanged(t *testing.T) {
	report := ValidateModel(NewThreeElementModel("probe", "Probe"))
	if !report.OK {
		t.Fatalf("an empty model is structurally OK: %+v", report.Diagnostics)
	}
	if report.OKScope != "structural-diagnostics-only" {
		t.Fatalf("okScope = %q, want structural-diagnostics-only", report.OKScope)
	}
	if len(report.NotCovered) == 0 {
		t.Fatal("the report states no limits")
	}
}
