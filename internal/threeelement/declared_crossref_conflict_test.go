package threeelement

import (
	"strings"
	"testing"
)

// A declared cross-reference whose edge the projection derives is not silently
// dropped, but its own attributes are still compared: a role the derived entry
// does not state contradicts the projection, and saying nothing would tell the
// author their declaration was honoured when the role was discarded (#6548).
func TestDeclaredCrossReferenceRoleConflictIsNamed(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{
		{ID: "from", Name: "From", Relations: []DataRelation{
			{ID: "rel", TargetID: "to", Kind: "many-to-one"},
		}},
		{ID: "to", Name: "To"},
	}
	model.CrossReferences = []CrossReference{{
		ID: "conflicting", Kind: "data-to-data",
		FromKind: "data", FromID: "from", ToKind: "data", ToID: "to",
		Role: "not-the-derived-role",
	}}

	got := findDiagnostic(model.Validate(), "DECLARED_CROSS_REF_CONFLICTS_WITH_DERIVED")
	if got == nil {
		t.Fatal("a declaration contradicting the derived role was not named")
	}
	if got.Severity != SeverityWarning {
		t.Fatalf("severity=%s, want a warning: the model is still structurally sound", got.Severity)
	}
	// The message must let the author read their own claim and the derived value
	// against each other, not just say "conflict".
	for _, want := range []string{`role="not-the-derived-role"`, `role=""`} {
		if !strings.Contains(got.Message, want) {
			t.Errorf("the message does not state %s: %s", want, got.Message)
		}
	}
	for _, want := range []string{"conflicting", "from", "to"} {
		if !containsSubject(got.SubjectIDs, want) {
			t.Errorf("subjects=%v do not name %s", got.SubjectIDs, want)
		}
	}
	// The projection itself is unchanged: the derived entry, not the declaration.
	dataData := GenerateDataDataCrossReference(model)
	if len(dataData) != 1 || dataData[0].Role != "" {
		t.Fatalf("the projection changed to match the declaration: %+v", dataData)
	}
}

// A declaration that agrees with the derived entry, and one that states nothing
// at all, must not be reported. The second case is the false-positive guard: an
// omitted role is not a claimed role.
func TestDeclaredCrossReferenceAgreementIsNotReported(t *testing.T) {
	for _, tc := range []struct {
		name string
		role string
	}{
		{name: "the derived role", role: "derived-role"},
		{name: "no role at all", role: ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			model := NewThreeElementModel("probe", "Probe")
			model.DataElements = []DataElement{
				{ID: "from", Name: "From", Relations: []DataRelation{
					{ID: "rel", TargetID: "to", Kind: "many-to-one", Role: "derived-role"},
				}},
				{ID: "to", Name: "To"},
			}
			model.CrossReferences = []CrossReference{{
				ID: "declared", Kind: "data-to-data",
				FromKind: "data", FromID: "from", ToKind: "data", ToID: "to",
				Role: tc.role,
			}}
			if got := findDiagnostic(model.Validate(), "DECLARED_CROSS_REF_CONFLICTS_WITH_DERIVED"); got != nil {
				t.Fatalf("an agreeing declaration was reported: %s", got.Message)
			}
		})
	}
}

// A declaration for a kind whose projection carries no role has nothing to
// contradict. Comparing against a zero value would turn every such declaration
// into a false conflict.
func TestDeclaredCrossReferenceForAnAttributeFreeKindIsNotReported(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{{ID: "report", Name: "Report"}}
	model.FunctionElements = []FunctionElement{{
		ID: "validate", Name: "Validate",
		Operations: []FunctionOperation{{DataID: "report", Operations: "R"}},
	}}
	// The edge is derived, and the declaration states a role the
	// function-to-data projection has no field for.
	model.CrossReferences = []CrossReference{{
		ID: "fn_to_data", Kind: "function-to-data",
		FromKind: "function", FromID: "validate", ToKind: "data", ToID: "report",
		Role: "no-projection-field-for-this",
	}}
	if got := findDiagnostic(model.Validate(), "DECLARED_CROSS_REF_CONFLICTS_WITH_DERIVED"); got != nil {
		t.Fatalf("a kind with no role field was reported: %s", got.Message)
	}
}

func findDiagnostic(diags []Diagnostic, code string) *Diagnostic {
	for i := range diags {
		if diags[i].Code == code {
			return &diags[i]
		}
	}
	return nil
}

func containsSubject(ids []string, want string) bool {
	for _, id := range ids {
		if id == want {
			return true
		}
	}
	return false
}
