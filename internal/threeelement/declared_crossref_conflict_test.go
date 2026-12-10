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

// The declaration has endpoints, not a relation ID. A role that occurs on
// either parallel edge is not a contradiction. Swapping IDs must not change
// the result, and a truly absent role must name both projected roles.
func TestDeclaredCrossReferenceParallelRoles(t *testing.T) {
	var conflictMessage string
	for _, ids := range [][2]string{{"rel-a", "rel-z"}, {"rel-z", "rel-a"}} {
		for _, role := range []string{"buyer", "payer", "", "other"} {
			model := NewThreeElementModel("probe", "Probe")
			model.DataElements = []DataElement{
				{ID: "from", Name: "From", Relations: []DataRelation{
					{ID: ids[0], TargetID: "to", Kind: "many-to-one", Role: "buyer"},
					{ID: ids[1], TargetID: "to", Kind: "many-to-one", Role: "payer"},
				}},
				{ID: "to", Name: "To"},
			}
			model.CrossReferences = []CrossReference{{
				ID: "declared", Kind: "data-to-data",
				FromKind: "data", FromID: "from", ToKind: "data", ToID: "to", Role: role,
			}}
			diags := model.Validate()
			got := findDiagnostic(diags, "DECLARED_CROSS_REF_CONFLICTS_WITH_DERIVED")
			if findDiagnostic(diags, "DECLARED_CROSS_REF_NOT_PROJECTED") != nil {
				t.Fatalf("the endpoint group is projected: ids=%v role=%q", ids, role)
			}
			if role == "other" {
				if got == nil || got.Severity != SeverityWarning {
					t.Fatalf("ids=%v: missing role contradiction: %+v", ids, got)
				}
				for _, want := range []string{`role="other"`, `role="buyer"`, `role="payer"`} {
					if !strings.Contains(got.Message, want) {
						t.Fatalf("message lacks %s: %s", want, got.Message)
					}
				}
				if conflictMessage != "" && got.Message != conflictMessage {
					t.Fatalf("relation ID order changed the diagnostic: %q != %q", got.Message, conflictMessage)
				}
				conflictMessage = got.Message
			} else if got != nil {
				t.Fatalf("ids=%v role=%q: false conflict: %s", ids, role, got.Message)
			}
			projected := GenerateDataDataCrossReference(model)
			if len(projected) != 2 {
				t.Fatalf("parallel projection was changed: %+v", projected)
			}
			roles := map[string]string{}
			for _, edge := range projected {
				roles[edge.RelationID] = edge.Role
			}
			if roles[ids[0]] != "buyer" || roles[ids[1]] != "payer" {
				t.Fatalf("relation identity or role changed: %+v", projected)
			}
		}
	}
}

// Equal role values do not make two relation identities equal.
func TestDeclaredCrossReferenceParallelEdgesWithSameRole(t *testing.T) {
	for _, role := range []string{"buyer", "other"} {
		model := NewThreeElementModel("probe", "Probe")
		model.DataElements = []DataElement{
			{ID: "from", Name: "From", Relations: []DataRelation{
				{ID: "rel-a", TargetID: "to", Kind: "many-to-one", Role: "buyer"},
				{ID: "rel-b", TargetID: "to", Kind: "many-to-one", Role: "buyer"},
			}},
			{ID: "to", Name: "To"},
		}
		model.CrossReferences = []CrossReference{{
			ID: "declared", Kind: "data-to-data",
			FromKind: "data", FromID: "from", ToKind: "data", ToID: "to", Role: role,
		}}
		count := 0
		for _, d := range model.Validate() {
			switch d.Code {
			case "DECLARED_CROSS_REF_CONFLICTS_WITH_DERIVED":
				count++
				if d.Severity != SeverityWarning || !strings.Contains(d.Message, `role="other"`) ||
					strings.Count(d.Message, `role="buyer"`) != 1 {
					t.Fatalf("unexpected contradiction: %+v", d)
				}
			case "DECLARED_CROSS_REF_NOT_PROJECTED":
				t.Fatalf("the endpoint group is projected: %+v", d)
			}
		}
		want := 0
		if role == "other" {
			want = 1
		}
		if count != want {
			t.Fatalf("role=%q: got %d contradictions, want %d", role, count, want)
		}
		projected := GenerateDataDataCrossReference(model)
		if len(projected) != 2 || projected[0].RelationID != "rel-a" ||
			projected[1].RelationID != "rel-b" || projected[0].Role != "buyer" || projected[1].Role != "buyer" {
			t.Fatalf("equal roles collapsed distinct relations: %+v", projected)
		}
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
