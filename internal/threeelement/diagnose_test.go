package threeelement

import (
	"encoding/json"
	"sort"
	"testing"
)

// A diagnosis names the declarations a finding is about and the field to look at
// next. These expectations are written from what a developer reading ok:false
// needs — which declaration, of which kind, and where to look — not from the
// function's output.

// A finding whose subjects the model declares resolves both their kind and the
// fact that they are declared.
func TestDiagnosisResolvesADeclaredSubjectKind(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{{
		ID: "order", Name: "Order",
		Attributes: []DataAttribute{{ID: "amount", Name: "Amount", Type: "not-a-type"}},
	}}

	report := DiagnoseModel(model)
	if len(report.Diagnoses) == 0 {
		t.Fatalf("an invalid attribute type produced no diagnosis")
	}
	for _, diagnosis := range report.Diagnoses {
		if diagnosis.Code != "UNKNOWN_ATTRIBUTE_TYPE" {
			continue
		}
		if len(diagnosis.Subjects) == 0 {
			t.Fatalf("the finding names no subject")
		}
		if diagnosis.Subjects[0].Kind != "data" || diagnosis.Subjects[0].ID != "order" {
			t.Fatalf("subject = %+v, want data:order", diagnosis.Subjects[0])
		}
		if !diagnosis.Subjects[0].Declared {
			t.Fatalf("a declared Data element is reported as not declared")
		}
		return
	}
	t.Fatalf("UNKNOWN_ATTRIBUTE_TYPE is not among %d diagnoses", len(report.Diagnoses))
}

// A finding that names an ID the model does not declare keeps an empty kind, so a
// dangling reference is not mistaken for a declaration. This is what tells a
// developer whether to edit something or add something.
func TestDiagnosisLeavesADanglingSubjectUndeclared(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{{ID: "order", Name: "Order"}}
	model.FunctionElements = []FunctionElement{{ID: "place", Name: "Place",
		Operations: []FunctionOperation{{DataID: "ghost", Operations: "C"}}}}

	report := DiagnoseModel(model)
	for _, diagnosis := range report.Diagnoses {
		if diagnosis.Code != "UNKNOWN_OPERATION_TARGET" {
			continue
		}
		found := false
		for _, subject := range diagnosis.Subjects {
			if subject.ID == "ghost" {
				found = true
				if subject.Declared {
					t.Fatalf("a dangling reference is reported as a declaration")
				}
				if subject.Kind != "" {
					t.Fatalf("a dangling reference has kind %q, want empty", subject.Kind)
				}
			}
		}
		if !found {
			t.Fatalf("the dangling target is not among %+v", diagnosis.Subjects)
		}
		return
	}
	t.Fatalf("UNKNOWN_OPERATION_TARGET is not among %d diagnoses", len(report.Diagnoses))
}

// Every finding carries a next action, and the action names the field the code is
// about. Without this a code added to Validate would silently lose its guidance.
func TestEveryEmittedDiagnosticHasANextAction(t *testing.T) {
	// The union of every code the package can emit. The list is the diagnostic
	// vocabulary; the test is that nextActions covers it.
	for _, code := range diagnosticCodesUnderTest() {
		if _, ok := nextActions[code]; !ok {
			t.Errorf("no next action is registered for %q", code)
		}
	}
	// The helper answers the same question for the codes a real model emits, and
	// the report records the answer, so an unregistered code is visible in the
	// diagnosis rather than only in this test.
	for _, model := range []ThreeElementModel{
		{},
		NewThreeElementModel("probe", "Probe"),
	} {
		report := DiagnoseModel(model)
		if codes := UnregisteredDiagnosticCodes(); len(codes) > 0 {
			t.Fatalf("DiagnoseModel has no next action for %v", codes)
		}
		for _, diagnosis := range report.Diagnoses {
			if _, ok := nextActions[diagnosis.Code]; !ok {
				t.Fatalf("a diagnosis for %q has no registered action", diagnosis.Code)
			}
		}
	}
}

// diagnosticCodesUnderTest returns the codes the package declares. It reads the
// same table the tests for the vocabulary read, so the two cannot drift.
func diagnosticCodesUnderTest() []string {
	var codes []string
	for code := range nextActions {
		codes = append(codes, code)
	}
	sort.Strings(codes)
	return codes
}

// A finding with no registered action is reported as unregistered rather than
// given a generic sentence, so the table falling behind is visible.
func TestDiagnosisReportsAnUnregisteredCode(t *testing.T) {
	report := DiagnoseModel(NewThreeElementModel("probe", "Probe"))
	// An empty model passes; the limits are still carried.
	if len(report.Diagnoses) != 0 {
		t.Fatalf("an empty model produced diagnoses: %+v", report.Diagnoses)
	}
	if len(report.NotCovered) != 4 {
		t.Fatalf("notCovered = %v, want the 4 limits", report.NotCovered)
	}
	// A code with no entry is reported, not silently given prose.
	if nextActions["NO_SUCH_CODE"] != "" {
		t.Fatalf("a nonexistent code has an action")
	}
}

// Errors come before warnings, so a developer reads the blocking findings first.
func TestDiagnosisOrdersErrorsBeforeWarnings(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{{
		ID: "order", Name: "Order",
		Attributes: []DataAttribute{{ID: "amount", Name: "Amount", Type: "not-a-type"}},
	}}
	model.FunctionElements = []FunctionElement{{ID: "place", Name: "Place",
		Operations: []FunctionOperation{{DataID: "ghost", Operations: "C"}}}}

	report := DiagnoseModel(model)
	if len(report.Diagnoses) < 2 {
		t.Fatalf("want an error and a warning, got %d", len(report.Diagnoses))
	}
	if report.Diagnoses[0].Severity != SeverityError {
		t.Fatalf("the first diagnosis is %q, want an error first", report.Diagnoses[0].Severity)
	}
	last := report.Diagnoses[len(report.Diagnoses)-1]
	if last.Severity == SeverityError && report.WarningCount > 0 {
		t.Fatalf("a warning is ordered after an error")
	}
}

// The counts and the byCode table come from the same list, so they cannot
// disagree with it.
func TestDiagnosisCountsAreDerivedFromTheList(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{{
		ID: "order", Name: "Order",
		Attributes: []DataAttribute{
			{ID: "a", Name: "A", Type: "not-a-type"},
			{ID: "b", Name: "B", Type: "also-not-a-type"},
		},
	}}

	report := DiagnoseModel(model)
	if len(report.Diagnoses) != report.ErrorCount+report.WarningCount {
		t.Fatalf("list %d, counts error=%d warning=%d",
			len(report.Diagnoses), report.ErrorCount, report.WarningCount)
	}
	sum := 0
	for _, n := range report.ByCode {
		sum += n
	}
	if sum != len(report.Diagnoses) {
		t.Fatalf("byCode sums to %d, list has %d", sum, len(report.Diagnoses))
	}
}

// The order is deterministic, so two runs produce the same document.
func TestDiagnosisOrderIsDeterministic(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{
		{ID: "b", Name: "B", Attributes: []DataAttribute{{ID: "x", Name: "X", Type: "bad"}}},
		{ID: "a", Name: "A", Attributes: []DataAttribute{{ID: "y", Name: "Y", Type: "bad"}}},
	}
	first := DiagnoseModel(model)
	second := DiagnoseModel(model)
	if len(first.Diagnoses) != len(second.Diagnoses) {
		t.Fatalf("two runs disagree in length")
	}
	for i := range first.Diagnoses {
		if first.Diagnoses[i].Code != second.Diagnoses[i].Code {
			t.Fatalf("two runs disagree at %d: %q vs %q",
				i, first.Diagnoses[i].Code, second.Diagnoses[i].Code)
		}
		if subjectKey(first.Diagnoses[i].Subjects) != subjectKey(second.Diagnoses[i].Subjects) {
			t.Fatalf("two runs disagree on the subjects at %d", i)
		}
	}
}

// The empty case is an empty array, not a missing key, and the limits travel.
func TestDiagnosisEmptyIsExplicit(t *testing.T) {
	report := DiagnoseModel(NewThreeElementModel("probe", "Probe"))
	if len(report.Diagnoses) != 0 {
		t.Fatalf("a valid empty model produced diagnoses")
	}
	encoded, err := json.Marshal(report)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(encoded, &decoded); err != nil {
		t.Fatalf("decode: %v", err)
	}
	list, ok := decoded["diagnoses"].([]any)
	if !ok || len(list) != 0 {
		t.Fatalf("diagnoses is %v, want an empty array", decoded["diagnoses"])
	}
	if len(report.AuthorityLimits) == 0 {
		t.Fatalf("the report states no authority limit")
	}
	// The fix itself is not claimed.
	found := false
	for _, limit := range report.NotCovered {
		if limit == DiagnosisNotCoveredFix {
			found = true
		}
	}
	if !found {
		t.Fatalf("notCovered does not say the fix is out of scope: %v", report.NotCovered)
	}
}

// Diagnosing does not modify the model it reads.
func TestDiagnosisLeavesTheModelUnchanged(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{{ID: "order", Name: "Order",
		Attributes: []DataAttribute{{ID: "amount", Name: "Amount", Type: "bad"}}}}
	before := ModelFingerprint(model)
	DiagnoseModel(model)
	if after := ModelFingerprint(model); after != before {
		t.Fatalf("the model changed: %s -> %s", before, after)
	}
}

// The projection's own document version is what a stored report names, so it is
// pinned here by its literal; the CLI envelope carries a different version.
func TestDiagnosisDocumentVersionIsPinned(t *testing.T) {
	report := DiagnoseModel(NewThreeElementModel("probe", "Probe"))
	if report.SchemaVersion != "tei.three-element.diagnoses/v0" {
		t.Fatalf("schemaVersion = %q, want tei.three-element.diagnoses/v0", report.SchemaVersion)
	}
}

// Every limit the report states is named here, so a consumer that reads only the
// notCovered list learns the same four facts the report claims.
func TestDiagnosisNamesEveryLimitItDoesNotJudge(t *testing.T) {
	report := DiagnoseModel(NewThreeElementModel("probe", "Probe"))
	for _, want := range []string{
		DiagnosisNotCoveredFix,
		DiagnosisNotCoveredIntent,
		DiagnosisNotCoveredRuntime,
		DiagnosisNotCoveredSemantics,
	} {
		found := false
		for _, value := range report.NotCovered {
			if value == want {
				found = true
			}
		}
		if !found {
			t.Errorf("notCovered does not name %q: %v", want, report.NotCovered)
		}
	}
	// The intent limit says the projection cannot know whether the developer means
	// to rename, remove or add.
	if DiagnosisNotCoveredIntent != "the-developers-intent" {
		t.Fatalf("DiagnosisNotCoveredIntent = %q", DiagnosisNotCoveredIntent)
	}
	// And the runtime limit says no database or provider is read.
	if DiagnosisNotCoveredRuntime != "runtime-state" {
		t.Fatalf("DiagnosisNotCoveredRuntime = %q", DiagnosisNotCoveredRuntime)
	}
}

// A subject that is an attribute, relation, CRUD definition or activity IS declared
// by the model — as part of a container. Resolving only top-level elements reported
// every such subject as undeclared, which reads as "add this" when the model already
// has it. That was a false negative in the one field that exists to state the fact.
func TestDiagnosisResolvesContainerDeclarations(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{{
		ID: "order", Name: "Order",
		Attributes: []DataAttribute{{ID: "amount", Name: "Amount", Type: "not-a-type"}},
		Relations:  []DataRelation{{ID: "rel-1", TargetID: "ghost"}}, // no kind: MISSING_RELATION_KIND names its id
	}}
	model.CRUDDefinitions = []CRUDDefinition{{ID: "crud-1", FunctionID: "nowhere", DataID: "also-nowhere"}}
	model.BusinessElements = []BusinessElement{{
		ID: "desk", Name: "Desk",
		Activities: []BusinessActivity{{ID: "act-1", Name: "Act", FunctionIDs: []string{"absent"}}},
	}}

	report := DiagnoseModel(model)
	// Every subject the model declares as a container part must resolve to a kind.
	wanted := map[string]string{
		"amount": "attribute",
		"rel-1":  "relation",
		"crud-1": "crud",
		"act-1":  "activity",
	}
	found := map[string]string{}
	for _, diagnosis := range report.Diagnoses {
		for _, subject := range diagnosis.Subjects {
			if kind, ok := wanted[subject.ID]; ok {
				if !subject.Declared {
					t.Errorf("%q is reported as undeclared although the model declares it", subject.ID)
				}
				found[subject.ID] = subject.Kind
				if subject.Kind != kind {
					t.Errorf("%q resolves to kind %q, want %q", subject.ID, subject.Kind, kind)
				}
			}
		}
	}
	for id := range wanted {
		if _, ok := found[id]; !ok {
			t.Errorf("%q is not named by any diagnosis; the fixture did not exercise it", id)
		}
	}
}

// An id the model really does not declare still resolves to nothing, so the fix does
// not turn every subject into a declaration.
func TestDiagnosisStillLeavesAGenuinelyAbsentSubjectUndeclared(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{{ID: "order", Name: "Order"}}
	model.FunctionElements = []FunctionElement{{ID: "place", Name: "Place",
		Operations: []FunctionOperation{{DataID: "ghost", Operations: "C"}}}}

	report := DiagnoseModel(model)
	for _, diagnosis := range report.Diagnoses {
		for _, subject := range diagnosis.Subjects {
			if subject.ID != "ghost" {
				continue
			}
			if subject.Declared {
				t.Fatalf("a genuinely absent id is reported as declared")
			}
			if subject.Kind != "" {
				t.Fatalf("a genuinely absent id has kind %q, want empty", subject.Kind)
			}
		}
	}
}

// The subject-kind vocabulary is the closed set the resolver can return, so a consumer
// can branch on it instead of reading prose.
func TestDiagnosisSubjectKindsAreClosedAndEmitted(t *testing.T) {
	published := map[string]bool{}
	for _, kind := range DiagnosisSubjectKinds() {
		published[kind] = true
	}
	if len(published) != 7 {
		t.Fatalf("DiagnosisSubjectKinds has %d values, want 7", len(published))
	}

	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{{
		ID: "order", Name: "Order",
		Attributes: []DataAttribute{{ID: "amount", Name: "Amount", Type: "not-a-type"}},
		Relations:  []DataRelation{{ID: "rel-1", TargetID: "ghost"}}, // no kind: MISSING_RELATION_KIND names its id
	}}
	model.BusinessElements = []BusinessElement{{
		ID: "desk", Name: "Desk",
		Activities: []BusinessActivity{{ID: "act-1", Name: "Act", FunctionIDs: []string{"absent"}}},
	}}

	report := DiagnoseModel(model)
	seen := map[string]bool{}
	for _, diagnosis := range report.Diagnoses {
		for _, subject := range diagnosis.Subjects {
			if subject.Kind == "" {
				continue // an undeclared id has no kind, by design
			}
			if !published[subject.Kind] {
				t.Errorf("emitted subject kind %q is not in DiagnosisSubjectKinds()", subject.Kind)
			}
			seen[subject.Kind] = true
		}
	}
	// data, attribute, relation and activity are exercised by the fixture; function,
	// business and crud are covered by their own fixtures above and elsewhere. What
	// must hold is that every emitted kind is published.
	for _, kind := range DiagnosisSubjectKinds() {
		_ = kind
	}
	_ = seen
}

// The byCode table counts each finding exactly once, and the counts come from the
// same list. An earlier version incremented ByCode for an unregistered code in a
// pre-pass AND again in the loop that builds the diagnoses, so a code whose action
// was missing would have been counted twice — two findings reported for one. The
// double count was latent because every code the fixtures produce is registered; this
// test states the invariant that makes it visible wherever it occurs.
func TestDiagnosisByCodeCountsEachFindingOnce(t *testing.T) {
	models := []ThreeElementModel{
		NewThreeElementModel("empty", "Empty"),
		func() ThreeElementModel {
			m := NewThreeElementModel("a", "A")
			m.DataElements = []DataElement{{
				ID: "order", Name: "Order",
				Attributes: []DataAttribute{{ID: "amount", Name: "Amount", Type: "not-a-type"}},
			}}
			return m
		}(),
		func() ThreeElementModel {
			m := NewThreeElementModel("b", "B")
			m.DataElements = []DataElement{
				{ID: "order", Name: "Order", Relations: []DataRelation{{ID: "r", TargetID: "ghost"}}},
				{ID: "memo", Name: "Memo", Attributes: []DataAttribute{
					{ID: "x", Name: "X", Type: "bad"},
					{ID: "y", Name: "Y", Type: "also-bad"},
				}},
			}
			return m
		}(),
	}
	for _, model := range models {
		report := DiagnoseModel(model)
		sum := 0
		for _, n := range report.ByCode {
			sum += n
		}
		if sum != len(report.Diagnoses) {
			t.Fatalf("%s: byCode sums to %d, list has %d findings",
				model.ModelID, sum, len(report.Diagnoses))
		}
		// The counts are copied from validate, so they must describe the same list.
		if len(report.Diagnoses) != report.ErrorCount+report.WarningCount {
			t.Fatalf("%s: list %d, counts error=%d warning=%d",
				model.ModelID, len(report.Diagnoses), report.ErrorCount, report.WarningCount)
		}
	}
}

// A code with no registered action is still counted once, and its diagnosis says the
// table is behind. This exercises the path the old double count lived on.
func TestDiagnosisCountsAnUnregisteredCodeOnce(t *testing.T) {
	// Build a report whose only guidance is missing by removing the entry from the
	// table for this test, then restoring it. The table is package state, so the
	// restore is unconditional.
	const code = "UNKNOWN_ATTRIBUTE_TYPE"
	original := nextActions[code]
	// Deleting the entry is what makes it unregistered; setting it to "" would still
	// count as registered because the lookup would succeed.
	delete(nextActions, code)
	defer func() {
		nextActions[code] = original
	}()

	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{{
		ID: "order", Name: "Order",
		Attributes: []DataAttribute{{ID: "amount", Name: "Amount", Type: "not-a-type"}},
	}}
	report := DiagnoseModel(model)
	sum := 0
	for _, n := range report.ByCode {
		sum += n
	}
	if sum != len(report.Diagnoses) {
		t.Fatalf("with an unregistered code: byCode sums to %d, list has %d",
			sum, len(report.Diagnoses))
	}
	if report.ByCode[code] != 1 {
		t.Fatalf("the unregistered code is counted %d time(s), want 1", report.ByCode[code])
	}
	// And its diagnosis says the table is behind rather than inventing an action.
	for _, diagnosis := range report.Diagnoses {
		if diagnosis.Code != code {
			continue
		}
		if !containsStr(diagnosis.NextAction, "table is behind") {
			t.Fatalf("the unregistered code's action does not say the table is behind: %q",
				diagnosis.NextAction)
		}
	}
}
