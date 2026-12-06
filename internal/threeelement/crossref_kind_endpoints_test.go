package threeelement

import "testing"

// A cross-reference declares the layers it connects twice: once in `Kind`
// ("function-to-data") and once in the two endpoint kinds (`fromKind`/`toKind`).
// GenerateCRUDGaps BRANCHES on Kind, so a reference whose endpoints are
// function/data but whose Kind says something else is silently ineligible for the
// gap rule: the same model reports a gap or no gap depending only on the Kind
// spelling (measured: crudGaps=1 with kind=function-to-data, crudGaps=0 with
// kind=business-to-function on otherwise identical models, both ok=true).
//
// Validate therefore requires the two declarations to agree.

func modelWithCrossReference(kind, fromKind, toKind string) ThreeElementModel {
	return ThreeElementModel{
		ModelID:          "crossref-kind-probe",
		Name:             "Cross-ref kind probe",
		DataElements:     []DataElement{{ID: "d1", Name: "D1"}},
		FunctionElements: []FunctionElement{{ID: "f1", Name: "F1", Description: "a function"}},
		BusinessElements: []BusinessElement{{ID: "b1", Name: "B1", Role: "actor"}},
		CrossReferences: []CrossReference{{ID: "x1", Kind: kind,
			FromKind: fromKind, FromID: layerFirst(fromKind), ToKind: toKind, ToID: layerSecond(toKind)}},
	}
}

func layerFirst(layer string) string {
	switch layer {
	case "function":
		return "f1"
	case "business":
		return "b1"
	}
	return "d1"
}

func layerSecond(layer string) string {
	switch layer {
	case "function":
		return "f1"
	case "business":
		return "b1"
	}
	return "d1"
}

// Every Kind accepts its own endpoint pair.
func TestCrossReferenceKindAgreesWithItsEndpoints(t *testing.T) {
	for kind, pair := range crossReferenceKindLayers {
		model := modelWithCrossReference(kind, pair.from, pair.to)
		report := ValidateModel(model)
		for _, diag := range report.Diagnostics {
			if diag.Code == "CROSS_REF_KIND_CONTRADICTS_ENDPOINTS" {
				t.Errorf("kind %q with endpoints %s->%s was called a contradiction: %q", kind, pair.from, pair.to, diag.Message)
			}
		}
	}
}

// A Kind that names other layers than its endpoints is an error.
func TestCrossReferenceKindContradictingEndpointsIsAnError(t *testing.T) {
	// function -> data endpoints, Kind says business -> function.
	model := modelWithCrossReference("business-to-function", "function", "data")
	report := ValidateModel(model)

	if report.OK {
		t.Fatalf("a reference whose Kind contradicts its endpoints validated as ok")
	}
	found := false
	for _, diag := range report.Diagnostics {
		if diag.Code == "CROSS_REF_KIND_CONTRADICTS_ENDPOINTS" {
			found = true
			if diag.Severity != SeverityError {
				t.Errorf("the contradiction has severity %q; it must be an error because GenerateCRUDGaps branches on Kind", diag.Severity)
			}
			if diag.SubjectIDs == nil || len(diag.SubjectIDs) == 0 {
				t.Errorf("the diagnostic names no subject")
			}
		}
	}
	if !found {
		t.Fatalf("no CROSS_REF_KIND_CONTRADICTS_ENDPOINTS diagnostic; got %+v", report.Diagnostics)
	}
}

// Data-to-data endpoints with a data-to-data Kind is the legitimate self-referential
// case and stays an error only about the endpoints, never about the Kind.
func TestDataToDataSelfReferenceKindIsAccepted(t *testing.T) {
	model := ThreeElementModel{
		ModelID: "self-ref", Name: "Self reference",
		DataElements: []DataElement{{ID: "d1", Name: "D1"}},
		CrossReferences: []CrossReference{{ID: "x1", Kind: "data-to-data",
			FromKind: "data", FromID: "d1", ToKind: "data", ToID: "d1"}},
	}
	report := ValidateModel(model)
	for _, diag := range report.Diagnostics {
		if diag.Code == "CROSS_REF_KIND_CONTRADICTS_ENDPOINTS" {
			t.Fatalf("a data-to-data self reference was called a Kind contradiction: %q", diag.Message)
		}
	}
}
