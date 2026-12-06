package threeelement

import (
	"encoding/json"
	"errors"
	"reflect"
	"testing"
)

// #6113 §35.3 recorded that AnalyzeImpact had no caller and ModelChangeImpact was
// reachable from no subcommand. These expectations are written from the method
// contract's meaning of "impact" — the model document's own declared references,
// with the direction each declaration carries — not from the function's output, so
// the function cannot define its own expectations (method contract §33.4).

// wantImpact is one expected edge, spelled out by hand.
type wantImpact struct {
	kind      string
	direction string
	kindOf    string
	id        string
}

// impactKeys returns the edges as comparable strings.
func impactKeys(impacts []ModelChangeImpact) []string {
	out := make([]string, 0, len(impacts))
	for _, impact := range impacts {
		out = append(out, impact.Impact+"|"+impact.Direction+"|"+impact.SubjectKind+"|"+impact.SubjectID)
	}
	return out
}

// A data subject reports both the elements that reference it and the elements it
// references, each with the declaration that carries the edge.
func TestImpactReportsBothDirectionsAroundADataSubject(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{
		{ID: "order", Name: "Order", Relations: []DataRelation{
			{ID: "order-to-customer", TargetID: "customer", Kind: "many-to-one", Directed: true},
		}},
		{ID: "customer", Name: "Customer"},
		{ID: "orderLine", Name: "Order line", Relations: []DataRelation{
			{ID: "line-to-order", TargetID: "order", Kind: "many-to-one", Directed: true},
		}},
	}
	model.FunctionElements = []FunctionElement{{ID: "submit", Name: "Submit",
		Operations: []FunctionOperation{{DataID: "order", Operations: "C"}}}}

	analysis, err := AnalyzeChangeImpact(model, "order", ImpactSubjectKindData)
	if err != nil {
		t.Fatalf("analyze: %v", err)
	}
	want := []wantImpact{
		// order declares the relation, so customer is on the far side.
		{ImpactKindRelation, ImpactDirectionReferences, "data", "customer"},
		// orderLine declares a relation to order.
		{ImpactKindRelation, ImpactDirectionReferencedBy, "data", "orderLine"},
		// submit's declared operation names order.
		{ImpactKindOperation, ImpactDirectionReferencedBy, "function", "submit"},
	}
	got := map[string]bool{}
	for _, key := range impactKeys(analysis.Impacts) {
		got[key] = true
	}
	for _, w := range want {
		key := w.kind + "|" + w.direction + "|" + w.kindOf + "|" + w.id
		if !got[key] {
			t.Errorf("the model declares %s but the projection does not report it: %v", key, impactKeys(analysis.Impacts))
		}
	}
	if len(analysis.Impacts) != len(want) {
		t.Fatalf("got %d impacts, want %d: %v", len(analysis.Impacts), len(want), impactKeys(analysis.Impacts))
	}
}

// A function subject reports the CRUD definitions, the operations, the declared
// invocations, the business activities and the references that carry it.
func TestImpactReportsEveryEdgeKindForAFunctionSubject(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{{ID: "order", Name: "Order"}}
	model.FunctionElements = []FunctionElement{
		{ID: "submit", Name: "Submit"},
		{ID: "approve", Name: "Approve", Invokes: []string{"submit"}},
	}
	model.BusinessElements = []BusinessElement{{ID: "clerk", Name: "Clerk",
		Activities: []BusinessActivity{{ID: "enter", Name: "Enter", FunctionIDs: []string{"submit"}}}}}
	model.CRUDDefinitions = []CRUDDefinition{{ID: "c", FunctionID: "submit", DataID: "order", Create: true, Source: CRUDSourceDeclared}}

	analysis, err := AnalyzeChangeImpact(model, "submit", ImpactSubjectKindFunction)
	if err != nil {
		t.Fatalf("analyze: %v", err)
	}
	kinds := map[string]bool{}
	for _, impact := range analysis.Impacts {
		kinds[impact.Impact] = true
	}
	for _, want := range []string{ImpactKindCRUD, ImpactKindInvoke, ImpactKindActivity} {
		if !kinds[want] {
			t.Errorf("edge kind %q is missing from %v", want, impactKeys(analysis.Impacts))
		}
	}
	// The invoke edge reports the caller as the referencing element, and the
	// activity edge reports the business element, not the activity's function.
	got := map[string]bool{}
	for _, key := range impactKeys(analysis.Impacts) {
		got[key] = true
	}
	if !got[ImpactKindInvoke+"|"+ImpactDirectionReferencedBy+"|function|approve"] {
		t.Errorf("the invoke edge does not report the caller: %v", impactKeys(analysis.Impacts))
	}
	if !got[ImpactKindActivity+"|"+ImpactDirectionReferencedBy+"|business|clerk"] {
		t.Errorf("the activity edge does not report the business element: %v", impactKeys(analysis.Impacts))
	}
}

// A business subject reports its activities' functions and the references that
// start or end at it.
func TestImpactReportsABusinessSubject(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.FunctionElements = []FunctionElement{{ID: "submit", Name: "Submit"}}
	model.BusinessElements = []BusinessElement{{ID: "clerk", Name: "Clerk",
		Activities: []BusinessActivity{{ID: "enter", Name: "Enter", FunctionIDs: []string{"submit"}}}}}

	analysis, err := AnalyzeChangeImpact(model, "clerk", ImpactSubjectKindBusiness)
	if err != nil {
		t.Fatalf("analyze: %v", err)
	}
	if len(analysis.Impacts) != 1 {
		t.Fatalf("got %d impacts, want 1: %v", len(analysis.Impacts), impactKeys(analysis.Impacts))
	}
	if analysis.Impacts[0].SubjectID != "submit" || analysis.Impacts[0].Impact != ImpactKindActivity ||
		analysis.Impacts[0].Direction != ImpactDirectionReferences {
		t.Fatalf("got %+v, want the activity's function as a referenced element", analysis.Impacts[0])
	}
}

// A cross reference is counted whatever its two kinds are. The earlier walk read
// only the function/data pairs, so a business-to-business reference made one model
// answer "no dependency" here and "used" in UnusedData (#6113).
func TestImpactCountsACrossReferenceWhoseKindsAreNotFunctionAndData(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{{ID: "order", Name: "Order"}}
	model.FunctionElements = []FunctionElement{{ID: "submit", Name: "Submit"}}
	model.BusinessElements = []BusinessElement{
		{ID: "clerk", Name: "Clerk"},
		{ID: "approver", Name: "Approver"},
	}
	model.CrossReferences = []CrossReference{{
		ID: "xref-approver-clerk", Kind: "business-to-business",
		FromKind: "business", FromID: "approver", ToKind: "business", ToID: "clerk",
		Directed: true,
	}}

	analysis, err := AnalyzeChangeImpact(model, "clerk", ImpactSubjectKindBusiness)
	if err != nil {
		t.Fatalf("analyze: %v", err)
	}
	if len(analysis.Impacts) != 1 {
		t.Fatalf("got %d impacts, want the business-to-business reference: %v",
			len(analysis.Impacts), impactKeys(analysis.Impacts))
	}
	if analysis.Impacts[0].SubjectID != "approver" ||
		analysis.Impacts[0].Impact != ImpactKindCrossReference ||
		analysis.Impacts[0].Direction != ImpactDirectionReferencedBy {
		t.Fatalf("got %+v, want approver as the referencing element", analysis.Impacts[0])
	}
}

// An invoke or an activity that names a function the model does not declare is a
// dangling reference, which Validate reports. The impact walk must not invent an
// element for it.
func TestImpactDoesNotInventAnElementForADanglingReference(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.FunctionElements = []FunctionElement{
		{ID: "submit", Name: "Submit", Invokes: []string{"missing"}},
	}
	model.BusinessElements = []BusinessElement{{ID: "clerk", Name: "Clerk",
		Activities: []BusinessActivity{{ID: "enter", Name: "Enter", FunctionIDs: []string{"missing"}}}}}

	analysis, err := AnalyzeChangeImpact(model, "submit", ImpactSubjectKindFunction)
	if err != nil {
		t.Fatalf("analyze: %v", err)
	}
	if len(analysis.Impacts) != 0 {
		t.Fatalf("the walk reported an undeclared element: %v", impactKeys(analysis.Impacts))
	}
}

// An empty list is not "nothing depends on it". The projection states what an
// empty answer does and does not establish, so a consumer that reads only the
// array cannot take the two as the same fact (#6113 §35.3).
func TestEmptyImpactCarriesWhatItDoesNotEstablish(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{{ID: "order", Name: "Order"}}

	analysis, err := AnalyzeChangeImpact(model, "order", ImpactSubjectKindData)
	if err != nil {
		t.Fatalf("analyze: %v", err)
	}
	if len(analysis.Impacts) != 0 {
		t.Fatalf("a model with one unreferenced element reported impacts: %v", impactKeys(analysis.Impacts))
	}
	if analysis.EmptyMeans == "" {
		t.Fatalf("an empty impact list carries no statement about what it means")
	}
	// The wire form distinguishes "unknown" (absent) from "none found" (empty).
	encoded, err := json.Marshal(analysis)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(encoded, &decoded); err != nil {
		t.Fatalf("decode: %v", err)
	}
	impacts, ok := decoded["impacts"]
	if !ok {
		t.Fatalf("the empty list was dropped from the wire form: %s", encoded)
	}
	if list, ok := impacts.([]any); !ok || len(list) != 0 {
		t.Fatalf("impacts is %v, want an empty array", impacts)
	}
}

// A non-empty answer does not carry emptyMeans: the field says what an empty
// list means, and leaving it on a non-empty list would invite the same reading.
func TestNonEmptyImpactOmitsTheEmptyMeaning(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{{ID: "order", Name: "Order"}, {ID: "line", Name: "Line",
		Relations: []DataRelation{{ID: "line-to-order", TargetID: "order", Kind: "many-to-one", Directed: true}}}}

	analysis, err := AnalyzeChangeImpact(model, "order", ImpactSubjectKindData)
	if err != nil {
		t.Fatalf("analyze: %v", err)
	}
	if len(analysis.Impacts) == 0 {
		t.Fatalf("the relation was not reported")
	}
	if analysis.EmptyMeans != "" {
		t.Fatalf("a non-empty answer states what an empty one means: %q", analysis.EmptyMeans)
	}
}

// An unsupported kind is refused rather than answered with an empty list: "this
// surface cannot judge that kind" and "no edge names it" are different answers.
func TestImpactRefusesAKindItCannotResolve(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{{ID: "order", Name: "Order"}}

	for _, kind := range []string{"", "process", "Data", "data "} {
		if _, err := AnalyzeChangeImpact(model, "order", kind); !errors.Is(err, ErrImpactSubjectKindUnsupported) {
			t.Errorf("kind %q was not refused: %v", kind, err)
		}
	}
	// Every published kind is accepted, so the set the package exports is the set
	// the projection resolves.
	for _, kind := range ImpactSubjectKinds() {
		model := NewThreeElementModel("probe", "Probe")
		switch kind {
		case ImpactSubjectKindData:
			model.DataElements = []DataElement{{ID: "s", Name: "S"}}
		case ImpactSubjectKindFunction:
			model.FunctionElements = []FunctionElement{{ID: "s", Name: "S"}}
		case ImpactSubjectKindBusiness:
			model.BusinessElements = []BusinessElement{{ID: "s", Name: "S"}}
		}
		if _, err := AnalyzeChangeImpact(model, "s", kind); err != nil {
			t.Errorf("published kind %q was refused: %v", kind, err)
		}
	}
}

// A subject the model does not declare is refused, so an empty answer always means
// the subject exists and nothing names it.
func TestImpactRefusesAnUndeclaredSubject(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{{ID: "order", Name: "Order"}}
	model.FunctionElements = []FunctionElement{{ID: "submit", Name: "Submit"}}

	if _, err := AnalyzeChangeImpact(model, "orders", ImpactSubjectKindData); !errors.Is(err, ErrImpactSubjectNotFound) {
		t.Fatalf("a misspelt ID was accepted: %v", err)
	}
	// The ID is declared with another kind: that is also a not-found for the
	// kind asked about, not a silent empty answer.
	if _, err := AnalyzeChangeImpact(model, "submit", ImpactSubjectKindData); !errors.Is(err, ErrImpactSubjectNotFound) {
		t.Fatalf("an ID declared under another kind was accepted: %v", err)
	}
	if _, err := AnalyzeChangeImpact(model, "   ", ImpactSubjectKindData); !errors.Is(err, ErrImpactSubjectNotFound) {
		t.Fatalf("an empty ID was accepted: %v", err)
	}
}

// The projection states what it does not judge, as values a consumer can list,
// so the limits travel with the answer instead of living in prose (#6113).
func TestImpactStatesWhatItDoesNotJudge(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{{ID: "order", Name: "Order"}}
	analysis, err := AnalyzeChangeImpact(model, "order", ImpactSubjectKindData)
	if err != nil {
		t.Fatalf("analyze: %v", err)
	}
	want := map[string]bool{
		NotCoveredTransitive: false,
		NotCoveredRuntime:    false,
		NotCoveredSource:     false,
		NotCoveredOwner:      false,
	}
	for _, value := range analysis.NotCovered {
		if _, ok := want[value]; !ok {
			t.Errorf("notCovered names an unregistered value %q", value)
			continue
		}
		want[value] = true
	}
	for value, seen := range want {
		if !seen {
			t.Errorf("notCovered does not name %q", value)
		}
	}
	if len(analysis.AuthorityLimits) == 0 {
		t.Fatalf("the answer states no authority limit")
	}
}

// The impact vocabulary is closed and every emitted value is a member, so a
// consumer may branch on it.
func TestImpactKindsAreAClosedSetAndEveryEmittedValueIsAMember(t *testing.T) {
	if len(impactKindList) != 6 {
		t.Fatalf("impactKindList has %d values, want 6", len(impactKindList))
	}
	published := map[string]bool{}
	for _, kind := range impactKindList {
		published[kind] = true
	}
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{
		{ID: "order", Name: "Order"},
		{ID: "line", Name: "Line", Relations: []DataRelation{{ID: "r", TargetID: "order", Kind: "many-to-one"}}},
	}
	model.FunctionElements = []FunctionElement{
		{ID: "submit", Name: "Submit", Operations: []FunctionOperation{{DataID: "order", Operations: "C"}}, Invokes: []string{"approve"}},
		{ID: "approve", Name: "Approve"},
	}
	model.BusinessElements = []BusinessElement{{ID: "clerk", Name: "Clerk",
		Activities: []BusinessActivity{{ID: "a", Name: "A", FunctionIDs: []string{"submit"}}}}}
	model.CRUDDefinitions = []CRUDDefinition{{ID: "c", FunctionID: "submit", DataID: "order", Create: true}}
	model.CrossReferences = []CrossReference{{ID: "x", Kind: "function-to-data",
		FromKind: "function", FromID: "submit", ToKind: "data", ToID: "order"}}

	seen := map[string]bool{}
	for _, subject := range []struct{ id, kind string }{
		{"order", ImpactSubjectKindData},
		{"submit", ImpactSubjectKindFunction},
		{"clerk", ImpactSubjectKindBusiness},
	} {
		analysis, err := AnalyzeChangeImpact(model, subject.id, subject.kind)
		if err != nil {
			t.Fatalf("analyze %s: %v", subject.id, err)
		}
		for _, impact := range analysis.Impacts {
			if !published[impact.Impact] {
				t.Errorf("the walk emitted %q, which is not in impactKindList", impact.Impact)
			}
			seen[impact.Impact] = true
			if impact.Direction != ImpactDirectionReferencedBy && impact.Direction != ImpactDirectionReferences {
				t.Errorf("direction %q is not one of the two declared values", impact.Direction)
			}
		}
	}
	// Every published kind is actually emitted by one of these subjects, so the
	// vocabulary is not wider than the walk.
	for _, kind := range impactKindList {
		if !seen[kind] {
			t.Errorf("published kind %q is never emitted", kind)
		}
	}
}

// The order is deterministic, so two runs on the same model produce the same
// document. A map walk would make the JSON differ between runs.
func TestImpactOrderIsDeterministic(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{
		{ID: "a", Name: "A"}, {ID: "b", Name: "B"}, {ID: "c", Name: "C"},
		{ID: "z", Name: "Z", Relations: []DataRelation{
			{ID: "z-to-a", TargetID: "a", Kind: "many-to-one"},
			{ID: "z-to-b", TargetID: "b", Kind: "many-to-one"},
		}},
	}
	first, err := AnalyzeChangeImpact(model, "a", ImpactSubjectKindData)
	if err != nil {
		t.Fatalf("analyze: %v", err)
	}
	second, err := AnalyzeChangeImpact(model, "a", ImpactSubjectKindData)
	if err != nil {
		t.Fatalf("analyze: %v", err)
	}
	if !reflect.DeepEqual(first.Impacts, second.Impacts) {
		t.Fatalf("two runs disagree:\n%+v\n%+v", first.Impacts, second.Impacts)
	}
}

// The projection does not change the model it reads: a question is read-only.
func TestImpactLeavesTheModelUnchanged(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{{ID: "order", Name: "Order"}}
	before := ModelFingerprint(model)
	if _, err := AnalyzeChangeImpact(model, "order", ImpactSubjectKindData); err != nil {
		t.Fatalf("analyze: %v", err)
	}
	if after := ModelFingerprint(model); after != before {
		t.Fatalf("the model changed: %s -> %s", before, after)
	}
}

// One model must not answer "used" in UnusedData and "no dependency" in the impact
// walk. Every Data element that UnusedData reports as reached by a reference must
// be reachable from that reference's declaring element, and the reverse: an element
// that only a declared reference reaches is not reported unused (#6113).
func TestUnusedDataAndImpactAgreeAboutWhichReferencesCount(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{
		{ID: "order", Name: "Order"},
		{ID: "line", Name: "Line", Relations: []DataRelation{
			{ID: "line-to-order", TargetID: "order", Kind: "many-to-one", Directed: true},
		}},
	}
	model.UnusedData() // order is reached by the relation

	for _, unused := range model.UnusedData() {
		if unused == "order" {
			t.Fatalf("UnusedData says order is unused, but the model declares a relation to it")
		}
	}
	analysis, err := AnalyzeChangeImpact(model, "order", ImpactSubjectKindData)
	if err != nil {
		t.Fatalf("analyze: %v", err)
	}
	if len(analysis.Impacts) == 0 {
		t.Fatalf("the same relation is not reported as a dependency; one model answers two ways")
	}

	// The reverse direction: a purely unreferenced element is both unused and
	// impact-free, so the two statements are not opposites by accident.
	lonely := NewThreeElementModel("probe", "Probe")
	lonely.DataElements = []DataElement{{ID: "memo", Name: "Memo"}}
	if unused := lonely.UnusedData(); len(unused) != 1 || unused[0] != "memo" {
		t.Fatalf("unusedData = %v, want [memo]", unused)
	}
	empty, err := AnalyzeChangeImpact(lonely, "memo", ImpactSubjectKindData)
	if err != nil {
		t.Fatalf("analyze: %v", err)
	}
	if len(empty.Impacts) != 0 {
		t.Fatalf("an unreferenced element reports impacts: %v", impactKeys(empty.Impacts))
	}
}
