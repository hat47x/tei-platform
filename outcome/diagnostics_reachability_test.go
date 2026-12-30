package threeelement

import (
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"testing"
)

// Every diagnostic code this package can emit must be reachable from a test.
// A code a caller branches on is a contract; a code no test can produce is a
// name that promises more than the implementation delivers
// (tools/repository-plan-check/TestEveryDiagnosticCodeIsMentionedByATest).
//
// The table below builds the SMALLEST model that triggers each code, so the
// test asserts reachability rather than merely mentioning a string.
func TestEveryDiagnosticCodeIsReachable(t *testing.T) {
	cases := []struct {
		code  string
		model func() ThreeElementModel
	}{
		{"EMPTY_DATA_ID", func() ThreeElementModel {
			m := NewThreeElementModel("probe", "Probe")
			m.DataElements = []DataElement{{Name: "no id"}}
			return m
		}},
		{"EMPTY_DATA_NAME", func() ThreeElementModel {
			m := NewThreeElementModel("probe", "Probe")
			m.DataElements = []DataElement{{ID: "d1"}}
			return m
		}},
		{"EMPTY_ATTRIBUTE_ID", func() ThreeElementModel {
			m := NewThreeElementModel("probe", "Probe")
			m.DataElements = []DataElement{{ID: "d1", Name: "D1",
				Attributes: []DataAttribute{{Name: "n", Type: "text"}}}}
			return m
		}},
		{"EMPTY_RELATION_TARGET", func() ThreeElementModel {
			m := NewThreeElementModel("probe", "Probe")
			m.DataElements = []DataElement{{ID: "d1", Name: "D1",
				Relations: []DataRelation{{ID: "r1"}}}}
			return m
		}},
		{"UNKNOWN_RELATION_TARGET", func() ThreeElementModel {
			m := NewThreeElementModel("probe", "Probe")
			m.DataElements = []DataElement{{ID: "d1", Name: "D1",
				Relations: []DataRelation{{ID: "r1", TargetID: "absent"}}}}
			return m
		}},
		{"COMPOSITE_KEY_MISSING_ATTRIBUTE", func() ThreeElementModel {
			m := NewThreeElementModel("probe", "Probe")
			m.DataElements = []DataElement{{ID: "d1", Name: "D1",
				Attributes:   []DataAttribute{{ID: "a1", Name: "A1", Type: "text"}},
				CompositeKey: []string{"absent"}}}
			return m
		}},
		{"COMPOSITE_KEY_DUPLICATE_ATTRIBUTE", func() ThreeElementModel {
			m := NewThreeElementModel("probe", "Probe")
			m.DataElements = []DataElement{{ID: "d1", Name: "D1",
				Attributes:   []DataAttribute{{ID: "a1", Name: "A1", Type: "text"}},
				CompositeKey: []string{"a1", "a1"}}}
			return m
		}},
		{"KEY_DECLARATION_MISMATCH", func() ThreeElementModel {
			m := NewThreeElementModel("probe", "Probe")
			m.DataElements = []DataElement{{ID: "d1", Name: "D1",
				Attributes:   []DataAttribute{{ID: "a1", Name: "A1", Type: "text", Key: true}, {ID: "a2", Name: "A2", Type: "text"}},
				CompositeKey: []string{"a1", "a2"}}}
			return m
		}},
		{"EMPTY_FUNCTION_ID", func() ThreeElementModel {
			m := NewThreeElementModel("probe", "Probe")
			m.FunctionElements = []FunctionElement{{Name: "no id"}}
			return m
		}},
		{"EMPTY_FUNCTION_NAME", func() ThreeElementModel {
			m := NewThreeElementModel("probe", "Probe")
			m.FunctionElements = []FunctionElement{{ID: "f1"}}
			return m
		}},
		{"UNKNOWN_OPERATION_TARGET", func() ThreeElementModel {
			m := NewThreeElementModel("probe", "Probe")
			m.FunctionElements = []FunctionElement{{ID: "f1", Name: "F1",
				Operations: []FunctionOperation{{DataID: "absent", Operations: "R"}}}}
			return m
		}},
		{"UNKNOWN_OPERATION_LETTER", func() ThreeElementModel {
			m := NewThreeElementModel("probe", "Probe")
			m.DataElements = []DataElement{{ID: "d1", Name: "D1"}}
			m.FunctionElements = []FunctionElement{{ID: "f1", Name: "F1",
				Operations: []FunctionOperation{{DataID: "d1", Operations: "X"}}}}
			return m
		}},
		{"UNKNOWN_INVOKE_TARGET", func() ThreeElementModel {
			m := NewThreeElementModel("probe", "Probe")
			m.FunctionElements = []FunctionElement{{ID: "f1", Name: "F1",
				Invokes: []string{"absent"}}}
			return m
		}},
		{"EMPTY_BUSINESS_ID", func() ThreeElementModel {
			m := NewThreeElementModel("probe", "Probe")
			m.BusinessElements = []BusinessElement{{Name: "no id"}}
			return m
		}},
		{"EMPTY_BUSINESS_NAME", func() ThreeElementModel {
			m := NewThreeElementModel("probe", "Probe")
			m.BusinessElements = []BusinessElement{{ID: "b1"}}
			return m
		}},
		{"EMPTY_ACTIVITY_ID", func() ThreeElementModel {
			m := NewThreeElementModel("probe", "Probe")
			m.BusinessElements = []BusinessElement{{ID: "b1", Name: "B1",
				Activities: []BusinessActivity{{Name: "no id"}}}}
			return m
		}},
		{"UNKNOWN_ACTIVITY_FUNCTION", func() ThreeElementModel {
			m := NewThreeElementModel("probe", "Probe")
			m.BusinessElements = []BusinessElement{{ID: "b1", Name: "B1",
				Activities: []BusinessActivity{{ID: "a1", FunctionIDs: []string{"absent"}}}}}
			return m
		}},
		{"EMPTY_CROSS_REF_ID", func() ThreeElementModel {
			m := NewThreeElementModel("probe", "Probe")
			m.CrossReferences = []CrossReference{{Kind: "data-to-data", FromKind: "data", FromID: "d1", ToKind: "data", ToID: "d2"}}
			return m
		}},
		{"UNKNOWN_CROSS_REF_FROM", func() ThreeElementModel {
			m := NewThreeElementModel("probe", "Probe")
			m.CrossReferences = []CrossReference{{ID: "x1", Kind: "data-to-data", FromKind: "data", FromID: "absent", ToKind: "data", ToID: "also-absent"}}
			return m
		}},
		{"UNKNOWN_CROSS_REF_TO", func() ThreeElementModel {
			m := NewThreeElementModel("probe", "Probe")
			m.DataElements = []DataElement{{ID: "d1", Name: "D1"}}
			m.CrossReferences = []CrossReference{{ID: "x1", Kind: "data-to-data", FromKind: "data", FromID: "d1", ToKind: "data", ToID: "absent"}}
			return m
		}},
		{"DECLARED_CROSS_REF_NOT_PROJECTED", func() ThreeElementModel {
			m := NewThreeElementModel("probe", "Probe")
			m.DataElements = []DataElement{{ID: "d1", Name: "D1"}}
			m.FunctionElements = []FunctionElement{{ID: "f1", Name: "F1", Operations: []FunctionOperation{{DataID: "d1", Operations: "R"}}}}
			// The Function/Data edge is implied by the operation, so only the
			// declared-to-declared reference is unprojected.
			m.CrossReferences = []CrossReference{{ID: "x1", Kind: "data-to-data", FromKind: "data", FromID: "d1", ToKind: "data", ToID: "d1"}}
			return m
		}},
		{"DECLARED_CROSS_REF_CONFLICTS_WITH_DERIVED", func() ThreeElementModel {
			m := NewThreeElementModel("probe", "Probe")
			m.DataElements = []DataElement{
				{ID: "from", Name: "From", Relations: []DataRelation{
					{ID: "rel", TargetID: "to", Kind: "many-to-one"},
				}},
				{ID: "to", Name: "To"},
			}
			m.CrossReferences = []CrossReference{{
				ID: "conflicting_role", Kind: "data-to-data",
				FromKind: "data", FromID: "from", ToKind: "data", ToID: "to",
				Role: "not-the-derived-role",
			}}
			return m
		}},
		{"UNKNOWN_CRUD_FUNCTION", func() ThreeElementModel {
			m := NewThreeElementModel("probe", "Probe")
			m.DataElements = []DataElement{{ID: "d1", Name: "D1"}}
			m.CRUDDefinitions = []CRUDDefinition{{ID: "c1", FunctionID: "absent", DataID: "d1", Read: true}}
			return m
		}},
		{"UNKNOWN_CRUD_DATA", func() ThreeElementModel {
			m := NewThreeElementModel("probe", "Probe")
			m.FunctionElements = []FunctionElement{{ID: "f1", Name: "F1"}}
			m.CRUDDefinitions = []CRUDDefinition{{ID: "c1", FunctionID: "f1", DataID: "absent", Read: true}}
			return m
		}},
		{"EMPTY_CRUD_DEFINITION", func() ThreeElementModel {
			m := NewThreeElementModel("probe", "Probe")
			m.DataElements = []DataElement{{ID: "d1", Name: "D1"}}
			m.FunctionElements = []FunctionElement{{ID: "f1", Name: "F1"}}
			m.CRUDDefinitions = []CRUDDefinition{{ID: "c1", FunctionID: "f1", DataID: "d1"}}
			return m
		}},
		// Nested identities: a duplicate or empty identity inside a data
		// element, a cross-reference or a CRUD definition is as ambiguous as a
		// duplicate top-level one, and the projection keeps only one of the
		// declarations (#6113).
		{"DUPLICATE_ATTRIBUTE_ID", func() ThreeElementModel {
			m := NewThreeElementModel("probe", "Probe")
			m.DataElements = []DataElement{{ID: "d1", Name: "D1",
				Attributes: []DataAttribute{
					{ID: "a1", Name: "A", Type: "text"},
					{ID: "a1", Name: "A again", Type: "text"},
				}}}
			return m
		}},
		{"DUPLICATE_RELATION_ID", func() ThreeElementModel {
			m := NewThreeElementModel("probe", "Probe")
			m.DataElements = []DataElement{
				{ID: "d1", Name: "D1",
					Relations: []DataRelation{
						{ID: "r1", TargetID: "d2", Kind: "many-to-one"},
						{ID: "r1", TargetID: "d2", Kind: "lookup"},
					}},
				{ID: "d2", Name: "D2"},
			}
			return m
		}},
		{"EMPTY_RELATION_ID", func() ThreeElementModel {
			m := NewThreeElementModel("probe", "Probe")
			m.DataElements = []DataElement{
				{ID: "d1", Name: "D1",
					Relations: []DataRelation{{TargetID: "d2", Kind: "many-to-one"}}},
				{ID: "d2", Name: "D2"},
			}
			return m
		}},
		{"DUPLICATE_CROSS_REF_ID", func() ThreeElementModel {
			m := NewThreeElementModel("probe", "Probe")
			m.DataElements = []DataElement{{ID: "d1", Name: "D1"}, {ID: "d2", Name: "D2"}}
			m.CrossReferences = []CrossReference{
				{ID: "x1", Kind: "data-to-data", FromKind: "data", FromID: "d1", ToKind: "data", ToID: "d2"},
				{ID: "x1", Kind: "data-to-data", FromKind: "data", FromID: "d2", ToKind: "data", ToID: "d1"},
			}
			return m
		}},
		{"DUPLICATE_CRUD_ID", func() ThreeElementModel {
			m := NewThreeElementModel("probe", "Probe")
			m.DataElements = []DataElement{{ID: "d1", Name: "D1"}}
			m.FunctionElements = []FunctionElement{{ID: "f1", Name: "F1"}}
			m.CRUDDefinitions = []CRUDDefinition{
				{ID: "c1", FunctionID: "f1", DataID: "d1", Read: true},
				{ID: "c1", FunctionID: "f1", DataID: "d1", Update: true},
			}
			return m
		}},
		// A stated kind outside the closed vocabulary, and a relation that
		// states none: the model cannot interpret what it declares (#6113).
		{"UNKNOWN_RELATION_KIND", func() ThreeElementModel {
			m := NewThreeElementModel("probe", "Probe")
			m.DataElements = []DataElement{
				{ID: "d1", Name: "D1",
					Relations: []DataRelation{{ID: "r1", TargetID: "d2", Kind: "not-a-multiplicity"}}},
				{ID: "d2", Name: "D2"},
			}
			return m
		}},
		{"MISSING_RELATION_KIND", func() ThreeElementModel {
			m := NewThreeElementModel("probe", "Probe")
			m.DataElements = []DataElement{
				{ID: "d1", Name: "D1",
					Relations: []DataRelation{{ID: "r1", TargetID: "d2"}}},
				{ID: "d2", Name: "D2"},
			}
			return m
		}},
		{"UNKNOWN_CROSS_REF_KIND", func() ThreeElementModel {
			m := NewThreeElementModel("probe", "Probe")
			m.DataElements = []DataElement{{ID: "d1", Name: "D1"}}
			m.FunctionElements = []FunctionElement{{ID: "f1", Name: "F1"}}
			m.CrossReferences = []CrossReference{
				{ID: "x1", Kind: "not-a-reference-kind", FromKind: "function", FromID: "f1", ToKind: "data", ToID: "d1"},
			}
			return m
		}},
		// The following six codes were emitted by Validate but missing from this
		// table. Three came from the duplicated top-level identity work, and three
		// from the effect and attribute-declaration work (#6217, #6223) whose
		// commits said the case was added here but the file was not touched.
		// The table called itself the reachability list while silently omitting
		// them, and every test still passed (#6241).
		{"DUPLICATE_DATA_ID", func() ThreeElementModel {
			m := NewThreeElementModel("probe", "Probe")
			m.DataElements = []DataElement{{ID: "d1", Name: "A"}, {ID: "d1", Name: "B"}}
			return m
		}},
		{"DUPLICATE_FUNCTION_ID", func() ThreeElementModel {
			m := NewThreeElementModel("probe", "Probe")
			m.FunctionElements = []FunctionElement{{ID: "f1", Name: "A"}, {ID: "f1", Name: "B"}}
			return m
		}},
		{"DUPLICATE_BUSINESS_ID", func() ThreeElementModel {
			m := NewThreeElementModel("probe", "Probe")
			m.BusinessElements = []BusinessElement{{ID: "b1", Name: "A"}, {ID: "b1", Name: "B"}}
			return m
		}},
		{"UNKNOWN_MODEL_EFFECT", func() ThreeElementModel {
			m := NewThreeElementModel("probe", "Probe")
			m.Effect = "not-a-read-only-effect"
			return m
		}},
		{"EMPTY_ATTRIBUTE_TYPE", func() ThreeElementModel {
			m := NewThreeElementModel("probe", "Probe")
			m.DataElements = []DataElement{{ID: "d1", Name: "D1",
				Attributes: []DataAttribute{{ID: "a1", Name: "A"}}}}
			return m
		}},
		{"NULLABLE_KEY_ATTRIBUTE", func() ThreeElementModel {
			m := NewThreeElementModel("probe", "Probe")
			m.DataElements = []DataElement{{ID: "d1", Name: "D1",
				Attributes: []DataAttribute{{ID: "a1", Name: "A", Type: "text", Key: true, Nullable: true}}}}
			return m
		}},
		// The three remaining closed vocabularies (#6113, TE-MS-01).
		{"UNKNOWN_ATTRIBUTE_TYPE", func() ThreeElementModel {
			m := NewThreeElementModel("probe", "Probe")
			m.DataElements = []DataElement{{ID: "d1", Name: "D1",
				Attributes: []DataAttribute{{ID: "a1", Name: "A", Type: "not-a-type"}}}}
			return m
		}},
		{"UNKNOWN_BUSINESS_ROLE", func() ThreeElementModel {
			m := NewThreeElementModel("probe", "Probe")
			m.BusinessElements = []BusinessElement{{ID: "b1", Name: "B1", Role: "not-a-role"}}
			return m
		}},
		{"CROSS_REF_KIND_CONTRADICTS_ENDPOINTS", func() ThreeElementModel {
			m := NewThreeElementModel("probe", "Probe")
			m.FunctionElements = []FunctionElement{{ID: "f1", Name: "F1", Description: "a function"}}
			m.DataElements = []DataElement{{ID: "d1", Name: "D1"}}
			// function -> data endpoints, but the Kind claims business -> function.
			m.CrossReferences = []CrossReference{{ID: "x1", Kind: "business-to-function",
				FromKind: "function", FromID: "f1", ToKind: "data", ToID: "d1"}}
			return m
		}},
		{"MANUAL_ACTIVITY_NAMES_FUNCTIONS", func() ThreeElementModel {
			m := NewThreeElementModel("probe", "Probe")
			m.FunctionElements = []FunctionElement{{ID: "f1", Name: "F1", Description: "a function"}}
			m.BusinessElements = []BusinessElement{{ID: "b1", Name: "B1", Role: "actor",
				Activities: []BusinessActivity{{ID: "a1", Name: "A1", Manual: true, FunctionIDs: []string{"f1"}}}}}
			return m
		}},
		{"UNKNOWN_CRUD_SOURCE", func() ThreeElementModel {
			m := NewThreeElementModel("probe", "Probe")
			m.DataElements = []DataElement{{ID: "d1", Name: "D1"}}
			m.FunctionElements = []FunctionElement{{ID: "f1", Name: "F1"}}
			m.CRUDDefinitions = []CRUDDefinition{{ID: "c1", FunctionID: "f1", DataID: "d1", Read: true, Source: "not-a-source"}}
			return m
		}},
	}
	seen := map[string]bool{}
	for _, tc := range cases {
		t.Run(tc.code, func(t *testing.T) {
			diagnostics := tc.model().Validate()
			for _, diagnostic := range diagnostics {
				if diagnostic.Code == tc.code {
					seen[tc.code] = true
					return
				}
			}
			t.Fatalf("%s is not reachable; diagnostics = %+v", tc.code, diagnostics)
		})
	}
	if len(seen) != len(cases) {
		t.Fatalf("only %d of %d diagnostic codes were observed", len(seen), len(cases))
	}
}

// The schema identifiers this package writes are pinned, so a rename cannot
// slip past a test that only reads the response shape
// (tools/repository-plan-check/TestSchemaVersionLiteralsHaveATest).
func TestSchemaVersionsAreStable(t *testing.T) {
	if model := NewThreeElementModel("probe", "Probe"); model.SchemaVersion != "tei.three-element.model/v0" {
		t.Fatalf("model schemaVersion = %q", model.SchemaVersion)
	}
	if diff := DiffModels(NewThreeElementModel("a", "A"), NewThreeElementModel("b", "B")); diff.SchemaVersion != "tei.three-element.diff/v0" {
		t.Fatalf("diff schemaVersion = %q", diff.SchemaVersion)
	}
}

// The table above must name EVERY code Validate can emit. Before this guard
// existed, six codes were emitted and absent from the table; some had a test
// elsewhere so the repository check passed, and the table still called itself
// the reachability list (#6241). The source of truth is the literal Code
// strings in model.go, read here so a new code cannot be added without a case.
func TestDiagnosticReachabilityTableCoversEveryEmittedCode(t *testing.T) {
	emitted := emittedDiagnosticCodes(t)
	listed := reachabilityCaseCodes(t)
	for code := range emitted {
		if !listed[code] {
			t.Errorf("%s is emitted by Validate but has no reachability case", code)
		}
	}
	if len(emitted) == 0 {
		t.Fatalf("no diagnostic codes were read from model.go; the guard is looking at the wrong file")
	}
}

// emittedDiagnosticCodes reads the literal Code strings a Diagnostic is built
// with. Codes are literals on purpose (model.go says so), which is what lets a
// test read them without a registry that could drift.
func emittedDiagnosticCodes(t *testing.T) map[string]bool {
	t.Helper()
	source := readPackageFile(t, "model.go")
	codes := map[string]bool{}
	for _, match := range emittedDiagnosticCode.FindAllStringSubmatch(source, -1) {
		codes[match[1]] = true
	}
	return codes
}

var emittedDiagnosticCode = regexp.MustCompile(`Code:\s+"([A-Z][A-Z_0-9]*)"`)

// reachabilityCaseCodes returns the codes the reachability table names.
func reachabilityCaseCodes(t *testing.T) map[string]bool {
	t.Helper()
	source := readPackageFile(t, "diagnostics_reachability_test.go")
	codes := map[string]bool{}
	for _, match := range reachabilityCaseCode.FindAllStringSubmatch(source, -1) {
		codes[match[1]] = true
	}
	return codes
}

var reachabilityCaseCode = regexp.MustCompile(`\{"([A-Z][A-Z_0-9]*)"`)

// readPackageFile reads a file next to this test.
func readPackageFile(t *testing.T, name string) string {
	t.Helper()
	_, thisFile, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatalf("cannot locate the test file")
	}
	raw, err := os.ReadFile(filepath.Join(filepath.Dir(thisFile), name))
	if err != nil {
		t.Fatalf("read %s: %v", name, err)
	}
	return string(raw)
}
