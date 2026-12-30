package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	reggov "tei/tools/reference-regulation-governance"
)

// TestSharedChangePacketCarriesTheAssuranceFacet checks the assurance side of the
// shared change packet (#8019).
//
// The same file the regulation governance tool reads must also carry what a
// change-assurance case needs: every change names a subject and at least one
// aspect. This test does not assess claims or receipts; it proves the packet is
// one artifact both tools read, instead of two vocabularies describing the same
// change.
func TestSharedChangePacketCarriesTheAssuranceFacet(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "testdata", "regulation-governance", "shared-change-packet.json"))
	if err != nil {
		t.Fatalf("cannot read the shared change packet: %v", err)
	}
	var carrier struct {
		ChangeID string   `json:"changeId"`
		Changes  []Change `json:"changes"`
	}
	if err := json.Unmarshal(data, &carrier); err != nil {
		t.Fatalf("the shared change packet is not decodable: %v", err)
	}
	if carrier.ChangeID != "CHG-2026-1209" || len(carrier.Changes) != 3 {
		t.Fatalf("shared change = %+v, want CHG-2026-1209 with three changes", carrier)
	}
	for _, change := range carrier.Changes {
		if change.Subject == "" {
			t.Fatalf("change %+v states no subject", change)
		}
		if len(change.Aspects) == 0 {
			t.Fatalf("change %+v states no aspect", change)
		}
	}
}

// The four classes #8019 compares the two answers with, plus the case it hands
// back to the Owner. They belong to this comparison and are not a third impact
// vocabulary: neither tool reports them.
const (
	bothAffected     = "a: both affected"
	unknownKept      = "b: unknown kept"
	bindingMissing   = "c: assurance only, binding not declared"
	notCompared      = "d: not compared"
	ownerDecides     = "owner: the two answers differ"
	governanceBase   = "../reference-regulation-governance/testdata/packet.json"
	sharedPacketPath = "../../testdata/regulation-governance/shared-change-packet.json"
)

func readJSON(t *testing.T, path string, into any) {
	t.Helper()
	data, err := os.ReadFile(filepath.FromSlash(path))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, into); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
}

// compareItem puts the governance answer for one change item next to the
// assurance answer for one claim. Keys are the binding ids, "no binding" and
// "temporal flips". The assurance side counts as affected only when its answer
// names the item: a recheck for a missing receipt says nothing about the change.
func compareItem(report reggov.ImpactReport, decision Decision) map[string]string {
	out := map[string]string{}
	item := report.Items[0]
	unknownClause := strings.Contains(strings.Join(report.Warnings, "\n"), "no binding is followed for it")
	governanceUnknown := item.Action == "" || unknownClause
	affected := decision.Action == "recheck" && contains(decision.ChangeIDs, item.ChangeID)
	for _, binding := range report.Bindings {
		switch {
		case decision.Action == "unresolved":
			out[binding.BindingID] = unknownKept
		case !affected:
			out[binding.BindingID] = ownerDecides
		case governanceUnknown || !binding.TargetResolved || !binding.ConsumerResolved:
			out[binding.BindingID] = unknownKept
		default:
			out[binding.BindingID] = bothAffected
		}
	}
	if len(report.Bindings) == 0 {
		// No declared binding is not evidence of no impact.
		out["no binding"] = unknownKept
		if affected && !governanceUnknown {
			out["no binding"] = bindingMissing
		}
	}
	// The assurance input has neither a period nor an as-of date, so a flip has
	// no counterpart there.
	if report.Counts.TemporalFlips > 0 {
		out["temporal flips"] = notCompared
	}
	return out
}

// TestBothToolsAnswerTheSharedChangeItemByItem gives the same packet to both
// tools and compares their answers item by item with hand-written expectations
// (#8019). The answers are not required to be equal: each difference has to be
// the expected one.
func TestBothToolsAnswerTheSharedChangeItemByItem(t *testing.T) {
	model, err := reggov.LoadModel(filepath.FromSlash("../../examples/regulation-governance"))
	if err != nil {
		t.Fatal(err)
	}
	var governanceChange reggov.Change
	var assuranceChange struct {
		Changes []Change `json:"changes"`
	}
	readJSON(t, sharedPacketPath, &governanceChange)
	readJSON(t, sharedPacketPath, &assuranceChange)

	context := map[string]string{"revision": "r1"}
	claim := func(id, coverage string, dependencies ...string) Claim {
		return Claim{
			ID: id, Coverage: coverage, Dependencies: dependencies,
			CoveredAspects: []string{"meaning", "binding"}, ImpactAspects: []string{"meaning", "binding"},
			CurrentContext: context,
			Receipts:       []Receipt{{ID: "R1", Outcome: "pass", OracleOrigin: "independent", Context: context}},
		}
	}
	noReceipt := claim("no-receipt", "complete", "sales.order_entry")
	noReceipt.Receipts = nil
	meaningOnly := claim("meaning-only", "complete", "rule:approval.threshold", "data:governance.exception")
	meaningOnly.CoveredAspects, meaningOnly.ImpactAspects = []string{"meaning"}, []string{"meaning"}
	bindingHarmless := claim("binding-harmless", "complete", "rule:approval.threshold", "data:governance.exception")
	bindingHarmless.ImpactAspects = []string{"meaning"}
	report, err := evaluate(Fixture{Cases: []Case{{
		ID: governanceChange.ChangeID, Purpose: "compare", Changes: assuranceChange.Changes,
		Claims: []Claim{
			claim("order-approval", "complete", "action:order.approve"),
			claim("approval-threshold", "complete", "rule:approval.threshold"),
			claim("exception-data", "complete", "data:governance.exception"),
			claim("opaque", "opaque", "data:governance.exception"),
			claim("undeclared-dependency", "complete", "sales.order_entry"),
			claim("two-items", "complete", "action:order.approve", "rule:approval.threshold"),
			noReceipt,
			meaningOnly,
			bindingHarmless,
		},
	}}})
	if err != nil {
		t.Fatal(err)
	}
	decisions := map[string]Decision{}
	for _, decision := range report.Decisions {
		decisions[decision.ClaimID] = decision
	}

	noBindings := func(packet *reggov.Packet, _ *reggov.ChangeItem) { packet.Bindings = nil }
	for _, test := range []struct {
		name, item, claim string
		edit              func(*reggov.Packet, *reggov.ChangeItem)
		action            string
		changeIDs         []string
		want              map[string]string
	}{
		{name: "clause text", item: "CHG-ITEM-1", claim: "order-approval", action: "recheck", changeIDs: []string{"CHG-ITEM-1"},
			want: map[string]string{"BIND-01": bothAffected, "BIND-02": unknownKept, "BIND-03": unknownKept}},
		{name: "effective period", item: "CHG-ITEM-2", claim: "approval-threshold", action: "recheck", changeIDs: []string{"CHG-ITEM-2"},
			want: map[string]string{"BIND-01": bothAffected, "BIND-02": unknownKept, "BIND-03": unknownKept, "temporal flips": notCompared}},
		{name: "clause scope", item: "CHG-ITEM-3", claim: "exception-data", action: "recheck", changeIDs: []string{"CHG-ITEM-3"},
			want: map[string]string{"BIND-04": bothAffected}},
		{name: "one claim, two items", item: "CHG-ITEM-1", claim: "two-items", action: "recheck", changeIDs: []string{"CHG-ITEM-1", "CHG-ITEM-2"},
			want: map[string]string{"BIND-01": bothAffected, "BIND-02": unknownKept, "BIND-03": unknownKept}},
		{name: "the binding is not declared", item: "CHG-ITEM-3", claim: "exception-data", edit: noBindings, action: "recheck", changeIDs: []string{"CHG-ITEM-3"},
			want: map[string]string{"no binding": bindingMissing}},
		{name: "the clause is not known", item: "CHG-ITEM-3", claim: "exception-data", action: "recheck", changeIDs: []string{"CHG-ITEM-3"},
			edit: func(_ *reggov.Packet, item *reggov.ChangeItem) { item.ClauseID = "CLAUSE-NOT-THERE" },
			want: map[string]string{"no binding": unknownKept}},
		{name: "the change kind has no answer", item: "CHG-ITEM-3", claim: "exception-data", action: "recheck", changeIDs: []string{"CHG-ITEM-3"},
			edit: func(_ *reggov.Packet, item *reggov.ChangeItem) { item.ChangeKind = "kind-the-model-does-not-state" },
			want: map[string]string{"BIND-04": unknownKept}},
		{name: "the assurance closure is opaque", item: "CHG-ITEM-3", claim: "opaque", action: "unresolved",
			want: map[string]string{"BIND-04": unknownKept}},
		{name: "an aspect the claim does not cover, next to one it does", item: "CHG-ITEM-3", claim: "meaning-only", action: "unresolved", changeIDs: []string{"CHG-ITEM-2", "CHG-ITEM-3"},
			want: map[string]string{"BIND-04": unknownKept}},
		{name: "neither side can tell", item: "CHG-ITEM-3", claim: "opaque", edit: noBindings, action: "unresolved",
			want: map[string]string{"no binding": unknownKept}},
		{name: "the claim does not declare the dependency", item: "CHG-ITEM-1", claim: "undeclared-dependency", action: "reuse-candidate",
			want: map[string]string{"BIND-01": ownerDecides, "BIND-02": ownerDecides, "BIND-03": ownerDecides}},
		{name: "a recheck another item caused", item: "CHG-ITEM-3", claim: "binding-harmless", action: "recheck", changeIDs: []string{"CHG-ITEM-2"},
			want: map[string]string{"BIND-04": ownerDecides}},
		{name: "a recheck for a missing receipt is not an impact", item: "CHG-ITEM-3", claim: "no-receipt", action: "recheck",
			want: map[string]string{"BIND-04": ownerDecides}},
		{name: "a missing receipt does not show a missing binding", item: "CHG-ITEM-3", claim: "no-receipt", edit: noBindings, action: "recheck",
			want: map[string]string{"no binding": unknownKept}},
	} {
		t.Run(test.name, func(t *testing.T) {
			var packet reggov.Packet
			readJSON(t, governanceBase, &packet)
			one := governanceChange
			one.Changes = nil
			for _, item := range governanceChange.Changes {
				if item.ChangeID == test.item {
					one.Changes = append(one.Changes, item)
				}
			}
			if test.edit != nil {
				test.edit(&packet, &one.Changes[0])
			}
			impact, err := reggov.Impact(model, packet, one)
			if err != nil {
				t.Fatal(err)
			}
			decision := decisions[test.claim]
			if decision.Action != test.action || !reflect.DeepEqual(decision.ChangeIDs, test.changeIDs) {
				t.Errorf("assurance = %s from %v, want %s from %v", decision.Action, decision.ChangeIDs, test.action, test.changeIDs)
			}
			if got := compareItem(impact, decision); !reflect.DeepEqual(got, test.want) {
				t.Errorf("comparison = %v, want %v", got, test.want)
			}
		})
	}
}

// TestNoTemporalFlipIsNotNoImpact extends the end of a period; one row
// moves its start. Whether a flip shows depends on the as-of date, and an
// unreadable period shows only as a warning, so a zero count alone never means
// "not affected" (#8019).
func TestNoTemporalFlipIsNotNoImpact(t *testing.T) {
	model, err := reggov.LoadModel(filepath.FromSlash("../../examples/regulation-governance"))
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name, asOf, toPeriod string
		flips                int
		unknown              bool
	}{
		{"inside both periods", "2026-12-09", "2026-04-01..2028-03-31", 0, false},
		{"last day of the old period", "2027-03-31", "2026-04-01..2028-03-31", 0, false},
		{"first day of the old period, before a later new start", "2026-04-01", "2026-04-02..2028-03-31", 9, false},
		{"first day only the new period holds", "2027-04-01", "2026-04-01..2028-03-31", 9, false},
		{"last day of the new period", "2028-03-31", "2026-04-01..2028-03-31", 9, false},
		{"the day after both periods", "2028-04-01", "2026-04-01..2028-03-31", 0, false},
		{"the new start cannot be read", "2026-12-09", "..2028-03-31", 0, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			var packet reggov.Packet
			readJSON(t, governanceBase, &packet)
			packet.AsOf = test.asOf
			impact, err := reggov.Impact(model, packet, reggov.Change{
				ChangeID: "CHG-END", RegulationID: "REG-SALES-01", FromVersion: "2", ToVersion: "3",
				Changes: []reggov.ChangeItem{{
					ChangeID: "CHG-END-1", ChangeKind: "effective-period", ClauseID: "CLAUSE-SALES-3.2",
					FromPeriod: "2026-04-01..2027-03-31", ToPeriod: test.toPeriod,
				}},
			})
			if err != nil {
				t.Fatal(err)
			}
			unknown := strings.Contains(strings.Join(impact.Warnings, "\n"), "TEMPORAL_PERIOD_UNKNOWN")
			if impact.Counts.TemporalFlips != test.flips || unknown != test.unknown {
				t.Errorf("flips=%d unknown=%v, want %d and %v", impact.Counts.TemporalFlips, unknown, test.flips, test.unknown)
			}
			if !strings.Contains(strings.Join(impact.Actions, " "), "reverify-temporal-cases") {
				t.Errorf("actions = %v, want reverify-temporal-cases whatever the count is", impact.Actions)
			}
		})
	}
}

// Two items with one id could not be told apart in an answer, so the fixture is
// refused; fixtures without ids keep working (#8019).
func TestADuplicateChangeIDIsRefused(t *testing.T) {
	context := map[string]string{"revision": "r1"}
	fixture := func(ids ...string) Fixture {
		c := Case{ID: "case", Purpose: "compare", Claims: []Claim{{
			ID: "claim", Coverage: "complete", Dependencies: []string{"rule:x"},
			CoveredAspects: []string{"meaning"}, CurrentContext: context,
		}}}
		for _, id := range ids {
			c.Changes = append(c.Changes, Change{ChangeID: id, Subject: "rule:x", Aspects: []string{"meaning"}})
		}
		return Fixture{Cases: []Case{c}}
	}
	if _, err := evaluate(fixture("ITEM-1", "ITEM-1")); err == nil || !strings.Contains(err.Error(), "ITEM-1") {
		t.Errorf("duplicate id: err=%v, want a refusal naming ITEM-1", err)
	}
	for _, ids := range [][]string{{"ITEM-1", "ITEM-2"}, {"", ""}} {
		if _, err := evaluate(fixture(ids...)); err != nil {
			t.Errorf("ids %q: %v", ids, err)
		}
	}
}
