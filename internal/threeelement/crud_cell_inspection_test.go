package threeelement

import (
	"errors"
	"testing"
)

func TestInspectCRUDCellAtSnapshotKeepsOneCellAndAllOperations(t *testing.T) {
	model := NewThreeElementModel("order-entry", "Order")
	model.DataElements = []DataElement{{ID: "order", Name: "Order"}}
	model.FunctionElements = []FunctionElement{{
		ID: "submit", Name: "Submit",
		Operations: []FunctionOperation{
			{DataID: "order", Operations: "R"},
			{DataID: "order", Operations: "U"},
		},
	}}
	original := ModelFingerprint(model)
	got, err := InspectCRUDCellAtSnapshot(model, original, "submit", "order")
	if err != nil {
		t.Fatal(err)
	}
	if got.ModelFingerprint != original || got.SourceQualification != "model-local-only" ||
		!got.Row.Read || !got.Row.Update || len(got.Facts) != 2 ||
		got.Facts[0].Operations != "R" || got.Facts[1].Operations != "U" {
		t.Fatalf("lost model-local facts or falsely claimed Source qualification: %+v", got)
	}
	got.Facts[0].Operations = "D"
	if model.FunctionElements[0].Operations[0].Operations != "R" {
		t.Fatal("inspector modified the model")
	}

	model.FunctionElements[0].Operations[1].Operations = "D"
	if _, err := InspectCRUDCellAtSnapshot(model, original, "submit", "order"); !errors.Is(err, ErrCRUDSnapshotStale) {
		t.Fatalf("same IDs with changed operations should be stale: %v", err)
	}
}

func TestInspectCRUDCellAtSnapshotRequiresFingerprintAndQualifiedPair(t *testing.T) {
	model := NewThreeElementModel("scope-a", "A")
	model.DataElements = []DataElement{{ID: "shared", Name: "Data"}}
	model.FunctionElements = []FunctionElement{{
		ID: "shared", Name: "Function",
		Operations: []FunctionOperation{{DataID: "shared", Operations: "R"}},
	}}
	fingerprint := ModelFingerprint(model)
	for _, invalid := range []string{"", " " + fingerprint} {
		if _, err := InspectCRUDCellAtSnapshot(model, invalid, "shared", "shared"); !errors.Is(err, ErrCRUDSnapshotRequired) {
			t.Fatalf("invalid expected fingerprint %q was accepted: %v", invalid, err)
		}
	}
	if _, err := InspectCRUDCellAtSnapshot(model, fingerprint, "shared", "missing"); !errors.Is(err, ErrCRUDCellNotFound) {
		t.Fatalf("unknown Data was not refused: %v", err)
	}
	// Identical spelling across element kinds is valid.
	if _, err := InspectCRUDCellAtSnapshot(model, fingerprint, "shared", "shared"); err != nil {
		t.Fatal(err)
	}
	otherScope := model
	otherScope.ModelID = "scope-b"
	if _, err := InspectCRUDCellAtSnapshot(otherScope, fingerprint, "shared", "shared"); !errors.Is(err, ErrCRUDSnapshotStale) {
		t.Fatalf("identical pair in another model scope was accepted: %v", err)
	}
}

func TestInspectCRUDCellAtSnapshotDoesNotHideExplicitConflicts(t *testing.T) {
	model := NewThreeElementModel("conflict", "Conflict")
	model.DataElements = []DataElement{{ID: "order", Name: "Order"}}
	model.FunctionElements = []FunctionElement{{ID: "submit", Name: "Submit"}}
	model.CRUDDefinitions = []CRUDDefinition{
		{ID: "first", FunctionID: "submit", DataID: "order", Create: true},
		{ID: "second", FunctionID: "submit", DataID: "order", Delete: true},
	}
	got, err := InspectCRUDCellAtSnapshot(model, ModelFingerprint(model), "submit", "order")
	if err != nil {
		t.Fatal(err)
	}
	if !got.Row.ConflictingDeclarations || len(got.Facts) != 2 ||
		got.Facts[0].DefinitionID != "first" || got.Facts[1].DefinitionID != "second" {
		t.Fatalf("conflicting declarations were hidden: %+v", got)
	}
}

func TestInspectCRUDCellAtSnapshotRejectsAmbiguousKindIdentity(t *testing.T) {
	model := NewThreeElementModel("duplicates", "Duplicates")
	model.DataElements = []DataElement{{ID: "order", Name: "Order"}}
	model.FunctionElements = []FunctionElement{
		{ID: "submit", Operations: []FunctionOperation{{DataID: "order", Operations: "R"}}},
		{ID: "submit", Operations: []FunctionOperation{{DataID: "order", Operations: "U"}}},
	}
	if _, err := InspectCRUDCellAtSnapshot(model, ModelFingerprint(model), "submit", "order"); !errors.Is(err, ErrCRUDCellAmbiguous) {
		t.Fatalf("duplicated Function identity was silently accepted: %v", err)
	}
	model.FunctionElements = model.FunctionElements[:1]
	model.DataElements = append(model.DataElements, DataElement{ID: "order", Name: "Other"})
	if _, err := InspectCRUDCellAtSnapshot(model, ModelFingerprint(model), "submit", "order"); !errors.Is(err, ErrCRUDCellAmbiguous) {
		t.Fatalf("duplicated Data identity was silently accepted: %v", err)
	}
}

func TestInspectCRUDCellAtSnapshotDistinguishesMissingEndpoints(t *testing.T) {
	for _, tc := range []struct {
		name            string
		functionPresent bool
		dataPresent     bool
	}{
		{"both present", true, true},
		{"missing data", true, false},
		{"missing function", false, true},
		{"both missing", false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			model := NewThreeElementModel("endpoint-presence", "Endpoint presence")
			// Same spelling across kinds must not satisfy the other endpoint.
			if tc.functionPresent {
				model.FunctionElements = []FunctionElement{{ID: "shared", Name: "Function"}}
			}
			if tc.dataPresent {
				model.DataElements = []DataElement{{ID: "shared", Name: "Data"}}
			}
			model.CRUDDefinitions = []CRUDDefinition{
				{ID: "declared", FunctionID: "shared", DataID: "shared", Read: true},
			}
			got, err := InspectCRUDCellAtSnapshot(model, ModelFingerprint(model), "shared", "shared")
			if err != nil {
				t.Fatal(err)
			}
			if got.FunctionPresent != tc.functionPresent || got.DataPresent != tc.dataPresent {
				t.Fatalf("incorrect model-local endpoint presence: %+v", got)
			}
			if !got.Row.Read || len(got.Facts) != 1 || got.Facts[0].DefinitionID != "declared" ||
				got.SourceQualification != "model-local-only" {
				t.Fatalf("lost diagnostic evidence or overstated qualification: %+v", got)
			}
		})
	}
}

func TestInspectCRUDCellAtSnapshotPresenceIsLocalToSelectedPair(t *testing.T) {
	model := NewThreeElementModel("local", "Local")
	model.DataElements = []DataElement{{ID: "order", Name: "Order"}}
	model.FunctionElements = []FunctionElement{{
		ID: "submit", Name: "Submit",
		Operations: []FunctionOperation{
			{DataID: "order", Operations: "R"},
			{DataID: "missing", Operations: "U"},
		},
	}}
	fp := ModelFingerprint(model)
	good, err := InspectCRUDCellAtSnapshot(model, fp, "submit", "order")
	if err != nil || !good.FunctionPresent || !good.DataPresent {
		t.Fatalf("unrelated broken operation contaminated selected pair: %+v, %v", good, err)
	}
	broken, err := InspectCRUDCellAtSnapshot(model, fp, "submit", "missing")
	if err != nil || !broken.FunctionPresent || broken.DataPresent ||
		len(broken.Facts) != 1 || broken.Facts[0].OperationPosition != 2 {
		t.Fatalf("missing operation endpoint or origin not exposed: %+v, %v", broken, err)
	}
}

func TestInspectCRUDCellAtSnapshotDistinguishesAbsentPairFromEmptyDeclaration(t *testing.T) {
	model := NewThreeElementModel("sparse", "Sparse")
	model.FunctionElements = []FunctionElement{{ID: "submit", Name: "Submit"}}
	model.DataElements = []DataElement{{ID: "order", Name: "Order"}}
	before := ModelFingerprint(model)
	if _, err := InspectCRUDCellAtSnapshot(model, before, "submit", "order"); !errors.Is(err, ErrCRUDCellNotFound) {
		t.Fatalf("undeclared pair should not be synthesized: %v", err)
	}
	model.CRUDDefinitions = []CRUDDefinition{
		{ID: "empty", FunctionID: "submit", DataID: "order", Source: CRUDSourceDeclared},
	}
	if _, err := InspectCRUDCellAtSnapshot(model, before, "submit", "order"); !errors.Is(err, ErrCRUDSnapshotStale) {
		t.Fatalf("old snapshot accepted after declaration added: %v", err)
	}
	got, err := InspectCRUDCellAtSnapshot(model, ModelFingerprint(model), "submit", "order")
	if err != nil {
		t.Fatal(err)
	}
	if !got.FunctionPresent || !got.DataPresent || got.Row.Create || got.Row.Read ||
		got.Row.Update || got.Row.Delete || len(got.Facts) != 1 || got.Facts[0].DefinitionID != "empty" {
		t.Fatalf("explicit empty declaration was lost or changed: %+v", got)
	}
}

func TestInspectCRUDCellAtSnapshotRejectsActivityOnlyChange(t *testing.T) {
	model := NewThreeElementModel("activity-change", "Activity change")
	model.DataElements = []DataElement{{ID: "order", Name: "Order"}}
	model.FunctionElements = []FunctionElement{{
		ID: "submit", Operations: []FunctionOperation{{DataID: "order", Operations: "C"}},
	}}
	model.BusinessElements = []BusinessElement{{
		ID: "sales", Activities: []BusinessActivity{{ID: "accept", Name: "Accept order", FunctionIDs: []string{"submit"}}},
	}}
	before := ModelFingerprint(model)
	model.BusinessElements[0].Activities[0].Name = "Accept confirmed order"
	if _, err := InspectCRUDCellAtSnapshot(model, before, "submit", "order"); !errors.Is(err, ErrCRUDSnapshotStale) {
		t.Fatalf("activity-only change must invalidate the prior model snapshot: %v", err)
	}
	got, err := InspectCRUDCellAtSnapshot(model, ModelFingerprint(model), "submit", "order")
	if err != nil {
		t.Fatal(err)
	}
	if !got.FunctionPresent || !got.DataPresent || !got.Row.Create || len(got.Facts) != 1 ||
		got.Facts[0].Operations != "C" || got.ModelFingerprint == before {
		t.Fatalf("fresh snapshot lost unchanged CRUD evidence: %+v", got)
	}
}

func TestInspectCRUDCellAtSnapshotDoesNotQualifyChangedAuthority(t *testing.T) {
	model := NewThreeElementModel("authority-change", "Authority change")
	model.DataElements = []DataElement{{ID: "order", Name: "Order"}}
	model.FunctionElements = []FunctionElement{{
		ID: "submit", Operations: []FunctionOperation{{DataID: "order", Operations: "U"}},
	}}
	before := ModelFingerprint(model)
	model.FunctionElements[0].AuthorityLimits = []string{"write-authority-unverified"}
	if ModelFingerprint(model) != before {
		t.Fatal("authority metadata must not change the structural fingerprint")
	}
	got, err := InspectCRUDCellAtSnapshot(model, before, "submit", "order")
	if err != nil {
		t.Fatal(err)
	}
	if !got.FunctionPresent || !got.DataPresent || !got.Row.Update ||
		got.SourceQualification != "model-local-only" || got.ModelFingerprint != before {
		t.Fatalf("structural inspection must not qualify write authority: %+v", got)
	}
}
