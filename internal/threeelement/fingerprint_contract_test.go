package threeelement

import (
	"encoding/json"
	"testing"
)

// ModelFingerprint's doc says it returns "a stable digest for the model content"
// and that "the derived fingerprint must not hash itself". It does not say WHICH
// fields are excluded from the content. Those exclusions are the contract: two
// models that differ only in observation or authority metadata must share a
// fingerprint, and a model that differs in a structural field must not.
//
// These expectations pin the exclusions the implementation makes, so a field added
// to (or removed from) the cleared set is noticed, and so a reader can tell from
// the code which changes move the digest.

// twoModelsDifferingOnlyIn returns the shared base model and a copy with one field
// changed by mutate.
func twoModelsDifferingOnlyIn(mutate func(*ThreeElementModel)) (ThreeElementModel, ThreeElementModel) {
	base := NewThreeElementModel("m", "Same")
	base.DataElements = []DataElement{{ID: "d", Name: "D"}}
	base.FunctionElements = []FunctionElement{{
		ID: "f", Name: "F",
		Operations: []FunctionOperation{{DataID: "d", Operations: "R"}},
	}}
	changed := base
	if len(base.DataElements) > 0 {
		changed.DataElements = append([]DataElement(nil), base.DataElements...)
	}
	if len(base.FunctionElements) > 0 {
		changed.FunctionElements = append([]FunctionElement(nil), base.FunctionElements...)
	}
	mutate(&changed)
	return base, changed
}

// The observation and authority fields do not move the fingerprint.
func TestModelFingerprintIgnoresObservationAndAuthorityFields(t *testing.T) {
	for _, tc := range []struct {
		name   string
		mutate func(*ThreeElementModel)
	}{
		{"ModelFingerprint", func(m *ThreeElementModel) { m.ModelFingerprint = "sha256:stale" }},
		{"Diagnostics", func(m *ThreeElementModel) { m.Diagnostics = []Diagnostic{{Code: "X", Severity: SeverityWarning}} }},
		{"AuthorityLimits", func(m *ThreeElementModel) { m.AuthorityLimits = []string{"anything"} }},
		{"DataElement.AuthorityLimits", func(m *ThreeElementModel) { m.DataElements[0].AuthorityLimits = []string{"anything"} }},
		{"FunctionElement.AuthorityLimits", func(m *ThreeElementModel) { m.FunctionElements[0].AuthorityLimits = []string{"anything"} }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			base, changed := twoModelsDifferingOnlyIn(tc.mutate)
			if ModelFingerprint(base) != ModelFingerprint(changed) {
				t.Fatalf("changing %s moved the fingerprint", tc.name)
			}
		})
	}
}

// A structural field does move the fingerprint.
func TestModelFingerprintSeesStructuralChanges(t *testing.T) {
	for _, tc := range []struct {
		name   string
		mutate func(*ThreeElementModel)
	}{
		{"Name", func(m *ThreeElementModel) { m.Name = "Different" }},
		{"DataElement.Name", func(m *ThreeElementModel) { m.DataElements[0].Name = "Different" }},
		{"FunctionElement.Operations", func(m *ThreeElementModel) {
			m.FunctionElements[0].Operations = []FunctionOperation{{DataID: "d", Operations: "C"}}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			base, changed := twoModelsDifferingOnlyIn(tc.mutate)
			if ModelFingerprint(base) == ModelFingerprint(changed) {
				t.Fatalf("changing %s did not move the fingerprint", tc.name)
			}
		})
	}
}

// The fingerprint is not the hash of a document that already contains it: a model
// stamped with a fingerprint hashes to the same value as the unstamped model.
func TestModelFingerprintDoesNotHashItself(t *testing.T) {
	model := NewThreeElementModel("m", "Same")
	model.DataElements = []DataElement{{ID: "d", Name: "D"}}

	unstamped := ModelFingerprint(model)
	model.ModelFingerprint = unstamped
	if stamped := ModelFingerprint(model); stamped != unstamped {
		t.Fatalf("the fingerprint changed after being written into the model: %s vs %s", unstamped, stamped)
	}

	// And the caller's model is not mutated by the call.
	before, err := json.Marshal(model)
	if err != nil {
		t.Fatalf("encode model: %v", err)
	}
	ModelFingerprint(model)
	after, err := json.Marshal(model)
	if err != nil {
		t.Fatalf("encode model: %v", err)
	}
	if string(before) != string(after) {
		t.Fatalf("ModelFingerprint mutated the caller's model")
	}
}
