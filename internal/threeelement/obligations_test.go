package threeelement

import (
	"encoding/json"
	"sort"
	"strings"
	"testing"
)

// #4134 P0-A asks for a read-only list of the obligations an accepted
// three-element model states, with a source and a status on each, and with no
// promotion of a guess to an accepted requirement. These expectations are
// written from that meaning — the model document's own declarations — not from
// the projection's output, so the code cannot define its own expectations
// (method contract §33.4).

// obligationKeys renders the report as comparable strings for set comparison.
func obligationKeys(report ObligationReport) []string {
	out := make([]string, 0, len(report.Obligations))
	for _, obligation := range report.Obligations {
		out = append(out, obligation.Kind+"|"+obligation.Status+"|"+
			obligation.SubjectKind+"|"+obligation.SubjectID+"|"+obligation.Detail)
	}
	sort.Strings(out)
	return out
}

func hasObligation(report ObligationReport, kind, status, subjectKind, subjectID, detail string) bool {
	for _, obligation := range report.Obligations {
		if obligation.Kind == kind && obligation.Status == status &&
			obligation.SubjectKind == subjectKind && obligation.SubjectID == subjectID &&
			obligation.Detail == detail {
			return true
		}
	}
	return false
}

// A declared key obliges a uniqueness check and a presence check per key
// attribute. The checks name a row-level fact the document cannot settle, so
// their status is needs-data rather than stated.
func TestObligationsFromADeclaredKey(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{{
		ID: "order", Name: "Order",
		Attributes: []DataAttribute{
			{ID: "orderId", Name: "Order ID", Type: "text", Key: true},
			{ID: "amount", Name: "Amount", Type: "number"},
		},
		CompositeKey: []string{"orderId"},
	}}

	report := DiscoverObligations(model)

	// One uniqueness obligation, plus one presence obligation for the one key
	// attribute. The non-key attribute produces neither.
	if !hasObligation(report, ObligationKeyUnique, ObligationNeedsData, "data", "order", "orderId") {
		t.Errorf("no uniqueness obligation for the declared key: %v", obligationKeys(report))
	}
	if !hasObligation(report, ObligationKeyPresent, ObligationNeedsData, "data", "order", "orderId") {
		t.Errorf("no presence obligation for the declared key attribute: %v", obligationKeys(report))
	}
	if len(report.Obligations) != 2 {
		t.Fatalf("got %d obligations, want 2 (one unique, one present): %v",
			len(report.Obligations), obligationKeys(report))
	}
}

// A Data element with no declared key obliges nothing: there is nothing to be
// unique about, and inventing a key would be adding a constraint the model does
// not state.
// A Data element with no declared key states no key obligation. The earlier version
// of this test used a model whose only element had no key, so DiscoverObligations
// returned nothing and the loop over its output ran zero times — the test passed
// without inspecting anything. The fixture now states obligations on one element and
// leaves another unkeyed, so the loop has something to reject.
func TestObligationsSkipADataElementWithNoDeclaredKey(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{
		// States key obligations.
		{ID: "customer", Name: "Customer", CompositeKey: []string{"customerId"},
			Attributes: []DataAttribute{{ID: "customerId", Name: "Customer ID", Type: "text", Key: true}}},
		// States none: no key, no relation, no operation.
		{ID: "memo", Name: "Memo",
			Attributes: []DataAttribute{{ID: "text", Name: "Text", Type: "text"}}},
	}

	report := DiscoverObligations(model)
	// The loop below must have something to iterate, or it proves nothing.
	if len(report.Obligations) == 0 {
		t.Fatalf("the fixture states no obligation, so this test cannot show anything is skipped")
	}
	for _, obligation := range report.Obligations {
		if obligation.SubjectID == "memo" {
			t.Fatalf("a Data element with no declared key produced %q; the model states no key to check",
				obligation.Kind)
		}
	}
	// And the keyed element really is covered, so the absence above is about `memo`
	// rather than about the walk emitting nothing at all.
	if len(report.Obligations) != 2 {
		t.Fatalf("%d obligation(s), want 2 (present and unique for customer)",
			len(report.Obligations))
	}
}

// A composite key is checked as one uniqueness obligation and one presence
// obligation per member, so a caller can see which member it is about.
func TestObligationsFromACompositeKey(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{{
		ID: "line", Name: "Line",
		Attributes: []DataAttribute{
			{ID: "orderId", Name: "Order ID", Type: "text"},
			{ID: "lineNo", Name: "Line no", Type: "number"},
		},
		CompositeKey: []string{"orderId", "lineNo"},
	}}

	report := DiscoverObligations(model)
	if !hasObligation(report, ObligationKeyUnique, ObligationNeedsData, "data", "line", "orderId,lineNo") {
		t.Errorf("the composite key is not checked as one uniqueness obligation: %v", obligationKeys(report))
	}
	for _, member := range []string{"orderId", "lineNo"} {
		if !hasObligation(report, ObligationKeyPresent, ObligationNeedsData, "data", "line", member) {
			t.Errorf("no presence obligation for composite-key member %q: %v", member, obligationKeys(report))
		}
	}
}

// A relation whose target the model declares is stated; one whose target it does
// not declare is blocked. The blocked case is a fact the projection reports, not
// a reason to invent the missing element.
func TestObligationsDistinguishAResolvedRelationFromADanglingOne(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{
		{ID: "customer", Name: "Customer"},
		{ID: "order", Name: "Order", Relations: []DataRelation{
			{ID: "order-to-customer", TargetID: "customer", Kind: "many-to-one"},
			{ID: "order-to-missing", TargetID: "ghost", Kind: "many-to-one"},
		}},
	}

	report := DiscoverObligations(model)
	if !hasObligation(report, ObligationRelationResolves, ObligationStated, "relation", "order-to-customer", "customer") {
		t.Errorf("a resolved relation is not stated: %v", obligationKeys(report))
	}
	if !hasObligation(report, ObligationRelationResolves, ObligationBlocked, "relation", "order-to-missing", "ghost") {
		t.Errorf("a dangling relation is not blocked: %v", obligationKeys(report))
	}
}

// A manual activity is a legitimate element. It names no Function by design, so
// it obliges no resolution check.
func TestObligationsSkipAManualActivity(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.FunctionElements = []FunctionElement{{ID: "submit", Name: "Submit"}}
	model.BusinessElements = []BusinessElement{{ID: "clerk", Name: "Clerk",
		Activities: []BusinessActivity{
			{ID: "phone", Name: "Phone", Manual: true},
			{ID: "enter", Name: "Enter", FunctionIDs: []string{"submit"}},
		}}}

	report := DiscoverObligations(model)
	for _, obligation := range report.Obligations {
		if obligation.Kind == ObligationActivityResolves && obligation.Claim == "activity phone names a declared Function" {
			t.Fatalf("a manual activity produced a resolution obligation: %v", obligationKeys(report))
		}
	}
	if !hasObligation(report, ObligationActivityResolves, ObligationStated, "business", "clerk", "submit") {
		t.Errorf("the linked activity's Function is not stated: %v", obligationKeys(report))
	}
}

// The model document's `effect` says how the file is to be read (this package
// only ever produces a read-only projection), not what the modelled business
// system may do. A CRUD definition that claims a write is therefore not in
// conflict with it: the shipped order-system fixture declares `read-only` and
// describes a system that creates and cancels orders.
//
// An obligation that tied the two fired five false positives on that clean
// fixture, so the projection must not derive one.
func TestObligationsDoNotTieCRUDWritesToTheDocumentEffect(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.Effect = EffectReadOnly
	model.DataElements = []DataElement{{ID: "order", Name: "Order"}}
	model.FunctionElements = []FunctionElement{{ID: "submit", Name: "Submit"}}
	model.CRUDDefinitions = []CRUDDefinition{
		{ID: "writes", FunctionID: "submit", DataID: "order", Create: true, Update: true, Delete: true, Source: CRUDSourceDeclared},
	}

	report := DiscoverObligations(model)
	// The CRUD definition still obliges its resolution check; it must not oblige a
	// write-versus-effect check.
	if !hasObligation(report, ObligationCRUDResolves, ObligationStated, "crud", "writes", "submit/order") {
		t.Errorf("the CRUD definition's resolution is not stated: %v", obligationKeys(report))
	}
	for _, obligation := range report.Obligations {
		if strings.Contains(obligation.Kind, "effect") {
			t.Fatalf("the projection tied a CRUD write to the document effect: %+v", obligation)
		}
	}
}

// The vocabulary is closed and every emitted value is a member, so a consumer may
// branch on it. The status set is the repository's own three words.
func TestObligationVocabulariesAreClosedAndEmitted(t *testing.T) {
	publishedKinds := map[string]bool{}
	for _, kind := range ObligationKinds() {
		publishedKinds[kind] = true
	}
	publishedStatuses := map[string]bool{}
	for _, status := range ObligationStatuses() {
		publishedStatuses[status] = true
	}
	if len(publishedKinds) != 10 {
		t.Fatalf("ObligationKinds has %d values, want 10: the six declaration kinds plus the "+
			"cross reference kind, the declared unique constraint kind, the declared "+
			"foreign key kind and the declared relation storage kind", len(publishedKinds))
	}
	if len(publishedStatuses) != 3 {
		t.Fatalf("ObligationStatuses has %d values, want 3", len(publishedStatuses))
	}

	// A model that exercises every kind: keys, relations (resolved and dangling),
	// operations (resolved and dangling), activities, CRUD (resolved, dangling and
	// resolved and dangling).
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{
		{ID: "order", Name: "Order", CompositeKey: []string{"orderId"},
			Attributes: []DataAttribute{{ID: "orderId", Name: "Order ID", Type: "text", Key: true}}},
		{ID: "line", Name: "Line", Relations: []DataRelation{
			{ID: "r-ok", TargetID: "order", Kind: "many-to-one"},
			{ID: "r-bad", TargetID: "ghost", Kind: "many-to-one"},
		}},
	}
	model.FunctionElements = []FunctionElement{
		{ID: "submit", Name: "Submit", Operations: []FunctionOperation{
			{DataID: "order", Operations: "C"},
			{DataID: "ghost", Operations: "R"},
		}},
	}
	model.BusinessElements = []BusinessElement{{ID: "clerk", Name: "Clerk",
		Activities: []BusinessActivity{{ID: "enter", Name: "Enter", FunctionIDs: []string{"submit", "ghost"}}}}}
	model.CRUDDefinitions = []CRUDDefinition{
		{ID: "crud-ok", FunctionID: "submit", DataID: "order", Create: true},
		{ID: "crud-bad", FunctionID: "ghost", DataID: "order", Read: true},
	}
	// A cross reference whose endpoints both resolve, so its kind is emitted as
	// `stated`. Both endpoints exist in this model: `submit` is a Function and `order`
	// is a Data element.
	model.CrossReferences = []CrossReference{
		{ID: "xref-ok", Kind: "function-to-data", FromKind: "function", FromID: "submit",
			ToKind: "data", ToID: "order", Directed: true},
		{ID: "xref-bad", Kind: "function-to-data", FromKind: "function", FromID: "submit",
			ToKind: "data", ToID: "absent", Directed: true},
	}
	// A declared unique constraint besides the key, so that kind is emitted too. This is a
	// constraint a source can state on a column that is not the primary key.
	model.DataElements[0].UniqueConstraints = []UniqueConstraint{
		{Attributes: []string{"orderId"}},
	}
	// A declared reference into another declared element, so that kind is emitted too.
	model.DataElements[0].ForeignKeys = []ForeignKeyConstraint{
		{Attributes: []string{"orderId"}, TargetDataID: "line",
			TargetAttributes: []string{"orderId"}},
	}
	// A relation whose own storage is declared, so that kind is emitted too. The relation
	// must exist first: a storage attaches to a relation, not to nothing.
	model.DataElements[0].Relations = append(model.DataElements[0].Relations,
		DataRelation{ID: "lines", TargetID: "line", Kind: "one-to-many",
			StorageTable: "public.lines",
			StorageColumns: []RelationStorageColumn{
				{SourceAttribute: "orderId", Column: "order_id"},
			}})

	report := DiscoverObligations(model)
	seenKind := map[string]bool{}
	seenStatus := map[string]bool{}
	for _, obligation := range report.Obligations {
		if !publishedKinds[obligation.Kind] {
			t.Errorf("emitted kind %q is not in ObligationKinds()", obligation.Kind)
		}
		if !publishedStatuses[obligation.Status] {
			t.Errorf("emitted status %q is not in ObligationStatuses()", obligation.Status)
		}
		if obligation.Claim == "" || obligation.Source == "" {
			t.Errorf("obligation %+v has no claim or no source", obligation)
		}
		seenKind[obligation.Kind] = true
		seenStatus[obligation.Status] = true
	}
	for _, kind := range ObligationKinds() {
		if !seenKind[kind] {
			t.Errorf("published kind %q is never emitted by this model", kind)
		}
	}
	for _, status := range ObligationStatuses() {
		if !seenStatus[status] {
			t.Errorf("published status %q is never emitted by this model", status)
		}
	}
}

// The summary is derived from the list rather than computed beside it, so the two
// cannot disagree.
func TestObligationSummaryIsDerivedFromTheList(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{
		{ID: "order", Name: "Order", CompositeKey: []string{"orderId"},
			Attributes: []DataAttribute{{ID: "orderId", Name: "Order ID", Type: "text", Key: true}}},
		{ID: "line", Name: "Line", Relations: []DataRelation{
			{ID: "r-bad", TargetID: "ghost", Kind: "many-to-one"},
		}},
	}

	report := DiscoverObligations(model)
	if report.Summary.Total != len(report.Obligations) {
		t.Fatalf("summary total %d, list %d", report.Summary.Total, len(report.Obligations))
	}
	kindCount, statusCount := 0, 0
	for _, n := range report.Summary.ByKind {
		kindCount += n
	}
	for _, n := range report.Summary.ByStatus {
		statusCount += n
	}
	if kindCount != report.Summary.Total || statusCount != report.Summary.Total {
		t.Fatalf("summary does not add up: total=%d byKind=%d byStatus=%d",
			report.Summary.Total, kindCount, statusCount)
	}
	if len(report.Summary.BlockedKinds) == 0 {
		t.Fatalf("a blocked obligation did not appear in blockedKinds")
	}
	// blockedKinds is sorted, so a consumer can compare it.
	if !sort.StringsAreSorted(report.Summary.BlockedKinds) {
		t.Fatalf("blockedKinds is not sorted: %v", report.Summary.BlockedKinds)
	}
}

// The projection states what it does not derive and does not claim acceptance.
func TestObligationsStateTheirLimits(t *testing.T) {
	report := DiscoverObligations(NewThreeElementModel("probe", "Probe"))

	want := map[string]bool{
		ObligationNotCoveredValueRange:  false,
		ObligationNotCoveredCardinality: false,
		ObligationNotCoveredInteraction: false,
		ObligationNotCoveredRuntime:     false,
	}
	for _, value := range report.NotCovered {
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
	if len(report.AuthorityLimits) == 0 {
		t.Fatalf("the report states no authority limit")
	}
}

// An empty model produces an empty list, not a missing one: the wire form must
// let a caller tell "no obligations" from "not read".
func TestEmptyObligationsAreAnEmptyArray(t *testing.T) {
	report := DiscoverObligations(NewThreeElementModel("probe", "Probe"))
	if len(report.Obligations) != 0 {
		t.Fatalf("an empty model produced %d obligations", len(report.Obligations))
	}
	encoded, err := json.Marshal(report)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(encoded, &decoded); err != nil {
		t.Fatalf("decode: %v", err)
	}
	list, ok := decoded["obligations"].([]any)
	if !ok {
		t.Fatalf("obligations is %v, want an array: %s", decoded["obligations"], encoded)
	}
	if len(list) != 0 {
		t.Fatalf("obligations has %d entries, want 0", len(list))
	}
}

// The order is deterministic, so two runs produce the same document.
func TestObligationOrderIsDeterministic(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{
		{ID: "b", Name: "B", CompositeKey: []string{"id"},
			Attributes: []DataAttribute{{ID: "id", Name: "ID", Type: "text", Key: true}}},
		{ID: "a", Name: "A", CompositeKey: []string{"id"},
			Attributes: []DataAttribute{{ID: "id", Name: "ID", Type: "text", Key: true}}},
	}
	first := DiscoverObligations(model)
	second := DiscoverObligations(model)
	firstKeys := obligationKeys(first)
	secondKeys := obligationKeys(second)
	if len(firstKeys) != len(secondKeys) {
		t.Fatalf("two runs disagree in length")
	}
	for i := range firstKeys {
		if firstKeys[i] != secondKeys[i] {
			t.Fatalf("two runs disagree at %d: %q vs %q", i, firstKeys[i], secondKeys[i])
		}
	}
}

// Discovering obligations does not change the model it reads.
func TestObligationsLeaveTheModelUnchanged(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{{ID: "order", Name: "Order", CompositeKey: []string{"id"},
		Attributes: []DataAttribute{{ID: "id", Name: "ID", Type: "text", Key: true}}}}
	before := ModelFingerprint(model)
	report := DiscoverObligations(model)
	if after := ModelFingerprint(model); after != before {
		t.Fatalf("the model changed: %s -> %s", before, after)
	}
	// The report states the fingerprint it was derived from, so a caller can tie
	// the obligations to one model revision.
	if report.ModelFingerprint != before {
		t.Fatalf("the report names fingerprint %s, the model is %s", report.ModelFingerprint, before)
	}
}

// The obligations a model states do not depend on the order its elements were
// declared in: a model is a set of declarations, not a sequence.
func TestObligationsDoNotDependOnDeclarationOrder(t *testing.T) {
	build := func(reverse bool) ThreeElementModel {
		model := NewThreeElementModel("probe", "Probe")
		elements := []DataElement{
			{ID: "order", Name: "Order", CompositeKey: []string{"orderId"},
				Attributes: []DataAttribute{{ID: "orderId", Name: "Order ID", Type: "text", Key: true}}},
			{ID: "line", Name: "Line", CompositeKey: []string{"lineId"},
				Attributes: []DataAttribute{{ID: "lineId", Name: "Line ID", Type: "text", Key: true}}},
		}
		if reverse {
			elements[0], elements[1] = elements[1], elements[0]
		}
		model.DataElements = elements
		return model
	}
	forward := obligationKeys(DiscoverObligations(build(false)))
	backward := obligationKeys(DiscoverObligations(build(true)))
	if len(forward) != len(backward) {
		t.Fatalf("two declaration orders produced %d and %d obligations", len(forward), len(backward))
	}
	for i := range forward {
		if forward[i] != backward[i] {
			t.Fatalf("declaration order changed the obligations at %d: %q vs %q",
				i, forward[i], backward[i])
		}
	}
}

// A declared cross reference states two endpoints, so the obligation is that both
// exist under the kinds the reference names. Validate reports a missing endpoint as
// UNKNOWN_CROSS_REF_FROM/_TO; the obligation walk must state the same fact, because
// otherwise the list is silent about a declaration kind the rest of the package
// checks.
func TestObligationsCoverACrossReferencesEndpoints(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{{ID: "order", Name: "Order"}}
	model.FunctionElements = []FunctionElement{{ID: "submit", Name: "Submit"}}
	model.CrossReferences = []CrossReference{
		// Both endpoints exist, under the stated kinds.
		{ID: "xref-ok", Kind: "function-to-data", FromKind: "function", FromID: "submit",
			ToKind: "data", ToID: "order", Directed: true},
		// The target does not exist.
		{ID: "xref-bad", Kind: "function-to-data", FromKind: "function", FromID: "submit",
			ToKind: "data", ToID: "absent", Directed: true},
	}

	report := DiscoverObligations(model)
	// The literals are named here so a rename of the vocabulary is visible.
	if ObligationCrossReferenceResolves != "declared-cross-reference-resolves" {
		t.Fatalf("ObligationCrossReferenceResolves = %q", ObligationCrossReferenceResolves)
	}

	if !hasObligation(report, ObligationCrossReferenceResolves, ObligationStated,
		"cross-reference", "xref-ok", "function:submit->data:order") {
		t.Errorf("a cross reference whose endpoints resolve is not stated as satisfied: %v",
			obligationKeys(report))
	}
	if !hasObligation(report, ObligationCrossReferenceResolves, ObligationBlocked,
		"cross-reference", "xref-bad", "function:submit->data:absent") {
		t.Errorf("a cross reference naming an absent endpoint is not blocked: %v",
			obligationKeys(report))
	}
}

// A cross reference whose endpoint exists under a different kind than the one it
// states does not resolve: the reference names both an id and a kind, and the kind is
// part of what it claims.
func TestObligationsDoNotAcceptAnEndpointUnderTheWrongKind(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	// `submit` is a Function, but the reference says its `from` is a Data element.
	model.FunctionElements = []FunctionElement{{ID: "submit", Name: "Submit"}}
	model.DataElements = []DataElement{{ID: "order", Name: "Order"}}
	model.CrossReferences = []CrossReference{
		{ID: "xref-wrong-kind", Kind: "function-to-data", FromKind: "data", FromID: "submit",
			ToKind: "data", ToID: "order", Directed: true},
	}

	report := DiscoverObligations(model)
	if !hasObligation(report, ObligationCrossReferenceResolves, ObligationBlocked,
		"cross-reference", "xref-wrong-kind", "data:submit->data:order") {
		t.Errorf("an endpoint declared under the wrong kind is accepted: %v", obligationKeys(report))
	}
}
