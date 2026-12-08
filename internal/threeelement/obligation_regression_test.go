package threeelement

import (
	"encoding/json"
	"sort"
	"testing"
)

// #4134 asks for developer support that survives a model change. An obligation
// list answers "what must be checked now"; it cannot answer "what did this edit
// make uncheckable". These expectations fix that view.
//
// They are written from the meaning of a regression comparison — a check that
// disappeared, a check that appeared, and a check whose status changed are three
// different facts — not from the function's output.

// changeRows renders the changes as comparable strings.
func changeRows(regression ObligationRegression) []string {
	out := make([]string, 0, len(regression.Changes))
	for _, change := range regression.Changes {
		out = append(out, change.Kind+"|"+change.ObligationKind+"|"+
			change.SubjectKind+"|"+change.SubjectID+"|"+change.Detail+"|"+
			change.BeforeStatus+"|"+change.AfterStatus)
	}
	sort.Strings(out)
	return out
}

func hasChange(regression ObligationRegression, kind, obligationKind, subjectKind, subjectID, detail string) bool {
	for _, change := range regression.Changes {
		if change.Kind == kind && change.ObligationKind == obligationKind &&
			change.SubjectKind == subjectKind && change.SubjectID == subjectID &&
			change.Detail == detail {
			return true
		}
	}
	return false
}

// Dropping a key attribute removes both the uniqueness and the presence check.
// The removal is named, so a reviewer sees which check nobody will run again.
func TestRegressionNamesAnObligationThatADroppedKeyRemoves(t *testing.T) {
	before := NewThreeElementModel("probe", "Probe")
	before.DataElements = []DataElement{{
		ID: "order", Name: "Order",
		Attributes:   []DataAttribute{{ID: "orderId", Name: "Order ID", Type: "text", Key: true}},
		CompositeKey: []string{"orderId"},
	}}
	after := NewThreeElementModel("probe", "Probe")
	after.DataElements = []DataElement{{
		ID: "order", Name: "Order",
		Attributes: []DataAttribute{{ID: "memo", Name: "Memo", Type: "text"}},
	}}

	regression := CompareObligations(before, after)

	if !hasChange(regression, ObligationChangeRemoved, ObligationKeyUnique, "data", "order", "orderId") {
		t.Errorf("the removed uniqueness check is not named: %v", changeRows(regression))
	}
	if !hasChange(regression, ObligationChangeRemoved, ObligationKeyPresent, "data", "order", "orderId") {
		t.Errorf("the removed presence check is not named: %v", changeRows(regression))
	}
	// Nothing was added: the edit only took declarations away.
	if regression.Summary.ByKind[ObligationChangeAdded] != 0 {
		t.Errorf("a removal-only edit reported additions: %v", changeRows(regression))
	}
}

// Adding a key adds both checks, and they are reported as additions.
func TestRegressionNamesAnObligationThatAnAddedKeyAdds(t *testing.T) {
	before := NewThreeElementModel("probe", "Probe")
	before.DataElements = []DataElement{{
		ID: "order", Name: "Order",
		Attributes: []DataAttribute{{ID: "memo", Name: "Memo", Type: "text"}},
	}}
	after := NewThreeElementModel("probe", "Probe")
	after.DataElements = []DataElement{{
		ID: "order", Name: "Order",
		Attributes:   []DataAttribute{{ID: "orderId", Name: "Order ID", Type: "text", Key: true}},
		CompositeKey: []string{"orderId"},
	}}

	regression := CompareObligations(before, after)
	if !hasChange(regression, ObligationChangeAdded, ObligationKeyUnique, "data", "order", "orderId") {
		t.Errorf("the added uniqueness check is not named: %v", changeRows(regression))
	}
	if !hasChange(regression, ObligationChangeAdded, ObligationKeyPresent, "data", "order", "orderId") {
		t.Errorf("the added presence check is not named: %v", changeRows(regression))
	}
	if regression.Summary.ByKind[ObligationChangeRemoved] != 0 {
		t.Errorf("an addition-only edit reported removals: %v", changeRows(regression))
	}
}

// A dangling relation is blocked; making the target resolvable changes the
// obligation's status without adding or removing it. The three kinds are
// different answers and must not be collapsed.
func TestRegressionSeparatesAStatusChangeFromAddAndRemove(t *testing.T) {
	before := NewThreeElementModel("probe", "Probe")
	before.DataElements = []DataElement{
		{ID: "order", Name: "Order", Relations: []DataRelation{
			{ID: "order-to-customer", TargetID: "customer", Kind: "many-to-one"},
		}},
	}
	after := NewThreeElementModel("probe", "Probe")
	after.DataElements = []DataElement{
		{ID: "customer", Name: "Customer"},
		{ID: "order", Name: "Order", Relations: []DataRelation{
			{ID: "order-to-customer", TargetID: "customer", Kind: "many-to-one"},
		}},
	}

	regression := CompareObligations(before, after)

	if !hasChange(regression, ObligationChangeStatus, ObligationRelationResolves, "relation", "order-to-customer", "customer") {
		t.Fatalf("the relation's status change is not named: %v", changeRows(regression))
	}
	for _, change := range regression.Changes {
		if change.SubjectID == "order-to-customer" && change.Kind != ObligationChangeStatus {
			t.Errorf("the relation is reported as %q as well as a status change", change.Kind)
		}
	}
	// The status change names both values, so a reader does not have to diff two
	// reports to learn what moved.
	for _, change := range regression.Changes {
		if change.Kind != ObligationChangeStatus || change.SubjectID != "order-to-customer" {
			continue
		}
		if change.BeforeStatus != ObligationBlocked || change.AfterStatus != ObligationStated {
			t.Errorf("status change says %q -> %q, want blocked -> stated",
				change.BeforeStatus, change.AfterStatus)
		}
	}
	if regression.Summary.ByStatusOf != 1 {
		t.Errorf("byStatusChange = %d, want 1", regression.Summary.ByStatusOf)
	}
}

// Rewording a claim is not a change to the check. The comparison is by
// declaration, and the claim is prose.
// A claim cannot be reworded while the identity stays the same, and this test says
// so rather than pretending to exercise the case.
//
// The identity is kind + subjectKind + subjectId + detail. Every Claim is built by
// interpolating exactly those fields (relation.ID, operation's data id, activity.ID,
// the declared keys), so two obligations with the same identity carry the same claim.
// The earlier version of this test compared a model with itself and called that
// "ignoring a claim rewording" — it reworded nothing, and would have passed whatever
// the identity function did.
// A claim cannot be reworded while the identity stays the same, because the identity
// contains every field the claim is built from. This test states that as a property of
// the data rather than pretending to reword a claim.
//
// The earlier version compared a model with itself and called that "ignoring a claim
// rewording": it reworded nothing. A second attempt asserted that no two obligations
// share an identity but differ in claim, which was vacuously true — the fixture had no
// two obligations sharing an identity at all, so the check never ran.
func TestRegressionClaimIsDerivedFromTheIdentityFields(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{{
		ID: "order", Name: "Order", CompositeKey: []string{"orderId", "lineId"},
		Attributes: []DataAttribute{
			{ID: "orderId", Name: "Order ID", Type: "text", Key: true},
			{ID: "lineId", Name: "Line ID", Type: "text", Key: true},
		},
		Relations: []DataRelation{
			{ID: "rel-1", TargetID: "ghost", Kind: "many-to-one"},
		},
	}}
	model.FunctionElements = []FunctionElement{{ID: "place", Name: "Place",
		Operations: []FunctionOperation{{DataID: "absent", Operations: "C"}}}}

	report := DiscoverObligations(model)
	if len(report.Obligations) < 4 {
		t.Fatalf("%d obligation(s); the fixture must state several so identities can collide",
			len(report.Obligations))
	}

	// The identity includes the detail, and every claim interpolates a field that the
	// identity also carries — so distinct identities always differ somewhere the claim
	// mentions, and no two obligations can share an identity with different claims.
	identities := map[string]bool{}
	claims := map[string]bool{}
	for _, obligation := range report.Obligations {
		identity := obligationIdentity(obligation)
		if identities[identity] {
			t.Fatalf("the fixture produced two obligations with the same identity %q; "+
				"a claim-divergence check cannot distinguish anything on this data", identity)
		}
		identities[identity] = true
		if obligation.Claim == "" {
			t.Fatalf("an obligation states no claim: %+v", obligation)
		}
		if claims[obligation.Claim] {
			t.Fatalf("two obligations share a claim but have different identities; "+
				"the claim is not derived from the identity: %q", obligation.Claim)
		}
		claims[obligation.Claim] = true
	}
	// That both maps are one-to-one is the fact: claim and identity carry the same
	// information, so rewording one without the other is not representable.
	if len(identities) != len(claims) {
		t.Fatalf("identities %d, claims %d", len(identities), len(claims))
	}
}

// An empty comparison is an empty array on the wire, not a missing key, and it
// says what it does not establish.
func TestRegressionEmptyComparisonIsExplicit(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{{ID: "order", Name: "Order"}}

	regression := CompareObligations(model, model)
	if len(regression.Changes) != 0 {
		t.Fatalf("comparing a model with itself reported changes: %v", changeRows(regression))
	}
	encoded, err := json.Marshal(regression)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(encoded, &decoded); err != nil {
		t.Fatalf("decode: %v", err)
	}
	list, ok := decoded["changes"].([]any)
	if !ok || len(list) != 0 {
		t.Fatalf("changes is %v, want an empty array", decoded["changes"])
	}
	if regression.EmptyMeans == "" {
		t.Fatalf("empty comparison carries no emptyMeans")
	}
}

// The vocabulary is closed and every emitted kind is a member.
func TestRegressionChangeKindsAreClosedAndEmitted(t *testing.T) {
	published := map[string]bool{}
	for _, kind := range ObligationChangeKinds() {
		published[kind] = true
	}
	if len(published) != 3 {
		t.Fatalf("ObligationChangeKinds has %d values, want 3", len(published))
	}

	// A model that exercises all three: the before model declares a customer key
	// that the after model drops (removed), the after model declares an order key
	// the before model did not (added), and the relation dangles before and
	// resolves after (status change).
	before := NewThreeElementModel("probe", "Probe")
	before.DataElements = []DataElement{
		{ID: "customer", Name: "Customer", CompositeKey: []string{"customerId"},
			Attributes: []DataAttribute{{ID: "customerId", Name: "Customer ID", Type: "text", Key: true}}},
		{ID: "order", Name: "Order", Relations: []DataRelation{
			{ID: "r", TargetID: "ledger", Kind: "many-to-one"},
		}},
	}
	after := NewThreeElementModel("probe", "Probe")
	after.DataElements = []DataElement{
		{ID: "customer", Name: "Customer"},
		{ID: "ledger", Name: "Ledger"},
		{ID: "order", Name: "Order", CompositeKey: []string{"orderId"},
			Attributes: []DataAttribute{{ID: "orderId", Name: "Order ID", Type: "text", Key: true}},
			Relations: []DataRelation{
				{ID: "r", TargetID: "ledger", Kind: "many-to-one"},
			}},
	}

	regression := CompareObligations(before, after)
	seen := map[string]bool{}
	for _, change := range regression.Changes {
		if !published[change.Kind] {
			t.Errorf("emitted kind %q is not in ObligationChangeKinds()", change.Kind)
		}
		if change.SubjectKind == "" || change.SubjectID == "" || change.ObligationKind == "" {
			t.Errorf("change does not name its subject or obligation: %+v", change)
		}
		seen[change.Kind] = true
	}
	for _, kind := range ObligationChangeKinds() {
		if !seen[kind] {
			t.Errorf("published kind %q is never emitted: %v", kind, changeRows(regression))
		}
	}
}

// The summary is derived from the change list, so the two cannot disagree.
func TestRegressionSummaryIsDerivedFromTheList(t *testing.T) {
	before := NewThreeElementModel("probe", "Probe")
	before.DataElements = []DataElement{{
		ID: "order", Name: "Order", CompositeKey: []string{"orderId"},
		Attributes: []DataAttribute{{ID: "orderId", Name: "Order ID", Type: "text", Key: true}},
	}}
	after := NewThreeElementModel("probe", "Probe")
	after.DataElements = []DataElement{{ID: "order", Name: "Order"}}

	regression := CompareObligations(before, after)
	if regression.Summary.Total != len(regression.Changes) {
		t.Fatalf("summary total %d, list %d", regression.Summary.Total, len(regression.Changes))
	}
	sum := 0
	for _, n := range regression.Summary.ByKind {
		sum += n
	}
	if sum != regression.Summary.Total {
		t.Fatalf("summary does not add up: total=%d byKind=%d", regression.Summary.Total, sum)
	}
}

// The projection's own document version is what a stored report names, so it is
// pinned here by its literal; the CLI envelope carries a different version.
func TestRegressionDocumentVersionIsPinned(t *testing.T) {
	regression := CompareObligations(NewThreeElementModel("a", "A"), NewThreeElementModel("b", "B"))
	if regression.SchemaVersion != "tei.three-element.obligation-regression/v0" {
		t.Fatalf("schemaVersion = %q, want tei.three-element.obligation-regression/v0", regression.SchemaVersion)
	}
}

// The comparison states what it does not judge.
func TestRegressionStatesItsLimits(t *testing.T) {
	regression := CompareObligations(NewThreeElementModel("a", "A"), NewThreeElementModel("b", "B"))
	want := map[string]bool{
		ObligationRegressionNotCoveredEquivalence:   false,
		ObligationRegressionNotCoveredSufficiency:   false,
		ObligationRegressionNotCoveredTestExecution: false,
		ObligationRegressionNotCoveredRuntime:       false,
	}
	for _, value := range regression.NotCovered {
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
	if len(regression.AuthorityLimits) == 0 {
		t.Fatalf("the comparison states no authority limit")
	}
}

// A comparison and its reverse name the same changes with the opposite kind, so
// a caller can read the report in either direction.
func TestRegressionReverseSwapsAddAndRemove(t *testing.T) {
	before := NewThreeElementModel("probe", "Probe")
	before.DataElements = []DataElement{{
		ID: "order", Name: "Order", CompositeKey: []string{"orderId"},
		Attributes: []DataAttribute{{ID: "orderId", Name: "Order ID", Type: "text", Key: true}},
	}}
	after := NewThreeElementModel("probe", "Probe")
	after.DataElements = []DataElement{{ID: "order", Name: "Order"}}

	reverse := CompareObligations(after, before)
	if !hasChange(reverse, ObligationChangeAdded, ObligationKeyUnique, "data", "order", "orderId") {
		t.Errorf("the reverse comparison does not report the removed check as added: %v",
			changeRows(reverse))
	}
	if reverse.Summary.ByKind[ObligationChangeRemoved] != 0 {
		t.Errorf("the reverse comparison reported removals: %v", changeRows(reverse))
	}
}

// The comparison does not modify either model it reads.
func TestRegressionLeavesBothModelsUnchanged(t *testing.T) {
	before := NewThreeElementModel("probe", "Probe")
	before.DataElements = []DataElement{{
		ID: "order", Name: "Order", CompositeKey: []string{"orderId"},
		Attributes: []DataAttribute{{ID: "orderId", Name: "Order ID", Type: "text", Key: true}},
	}}
	after := NewThreeElementModel("probe", "Probe")
	after.DataElements = []DataElement{{ID: "order", Name: "Order"}}

	beforeFingerprint := ModelFingerprint(before)
	afterFingerprint := ModelFingerprint(after)
	CompareObligations(before, after)
	if got := ModelFingerprint(before); got != beforeFingerprint {
		t.Fatalf("the before model changed: %s -> %s", beforeFingerprint, got)
	}
	if got := ModelFingerprint(after); got != afterFingerprint {
		t.Fatalf("the after model changed: %s -> %s", afterFingerprint, got)
	}
}
