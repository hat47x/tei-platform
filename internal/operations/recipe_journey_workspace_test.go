package operations

import (
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
)

// The documented first-user journey (docs/first-change.md) edits exactly this
// Workspace. The projection must therefore read the journey's own Workspace
// whole, not only one Application of it: one declaration clears declarations in
// TWO Applications, and the report says so before it is written.
//
// The expectations below are written from the Workspace's declarations, not
// from a run:
//   - order_entry declares browse + record on sales.order (both mapped),
//   - order_entry and repair_intake each declare a reference through
//     sales.order.customer to customer.customer, and master_data is
//     external-observed with no persistence mapping for it,
//   - order_entry declares submit_order whose capability names no effect,
//   - sales.order_line carries two competing header-detail declarations, which
//     the rule reports and never resolves.
func TestStandardRecipesReadsTheJourneyWorkspaceWhole(t *testing.T) {
	const reference = "../../reference/workspace"

	report, err := StandardRecipesWorkspace(reference, "")
	if err != nil {
		t.Fatal(err)
	}
	if report.Summary.Applications != 2 {
		t.Fatalf("applications = %d, want order_entry and repair_intake", report.Summary.Applications)
	}
	if report.Summary.Compositions != 2 || report.Summary.Usable != 2 {
		t.Fatalf("summary = %+v, want two usable compositions (sales.order and sales.order_line)",
			report.Summary)
	}
	if report.Summary.Unreached != 3 || report.Summary.Proposals != 2 {
		t.Fatalf("summary = %+v, want three unreached declarations and two proposals",
			report.Summary)
	}

	// Every declaration that reaches no Data is named with its reason, and the
	// reason names the one declaration kind that would let it reach a Data.
	wantUnreached := []UnreachedDeclaration{
		{Application: "order_entry", Pattern: "order_entry.customer_reference",
			Reason: UnreachedNoPersistence, Subject: "customer.customer"},
		{Application: "order_entry", Pattern: "order_entry.submit_order",
			Reason: UnreachedCapabilityNoEffect, Subject: "sales.order.submit"},
		{Application: "repair_intake", Pattern: "repair_intake.customer_reference",
			Reason: UnreachedNoPersistence, Subject: "customer.customer"},
	}
	if len(report.Unreached) != len(wantUnreached) {
		t.Fatalf("unreached = %+v, want %d entries", report.Unreached, len(wantUnreached))
	}
	got := make([]string, 0, len(report.Unreached))
	for _, entry := range report.Unreached {
		got = append(got, entry.Application+"/"+entry.Pattern+"="+entry.Reason+"/"+entry.Subject)
		if entry.Next == nil {
			t.Fatalf("unreached entry %s/%s names no next declaration", entry.Application, entry.Pattern)
		}
	}
	want := make([]string, 0, len(wantUnreached))
	for _, entry := range wantUnreached {
		want = append(want, entry.Application+"/"+entry.Pattern+"="+entry.Reason+"/"+entry.Subject)
	}
	// The report may order entries by its own rule; the claim here is the set.
	sort.Strings(got)
	sort.Strings(want)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("unreached = %v, want %v", got, want)
	}

	// The same missing mapping is named once, and the report says how many
	// entries that one declaration would clear. The effect proposal ranks after
	// it because it reaches fewer entries in this report.
	if len(report.Proposals) != 2 {
		t.Fatalf("proposals = %+v, want the persistence and the effect", report.Proposals)
	}
	persistence := report.Proposals[0]
	if persistence.Kind != "persistence" || persistence.Subject != "customer.customer" || persistence.Where != "master_data" {
		t.Fatalf("rank 1 = %+v, want the customer.customer persistence in master_data", persistence)
	}
	if persistence.Rank != 1 {
		t.Fatalf("persistence rank = %d, want 1", persistence.Rank)
	}
	wantClears := []string{"order_entry/order_entry.customer_reference", "repair_intake/repair_intake.customer_reference"}
	if !reflect.DeepEqual(persistence.Clears, wantClears) {
		t.Fatalf("persistence clears = %v, want %v", persistence.Clears, wantClears)
	}
	if !reflect.DeepEqual(persistence.Applications, []string{"order_entry", "repair_intake"}) {
		t.Fatalf("persistence applications = %v, want both Applications", persistence.Applications)
	}
	if !strings.Contains(persistence.Basis, "cover every application") {
		t.Fatalf("basis = %q, want the workspace-wide scope", persistence.Basis)
	}
	effect := report.Proposals[1]
	if effect.Kind != "effect" || effect.Subject != "sales.order.submit" || effect.Rank != 2 {
		t.Fatalf("rank 2 = %+v, want the sales.order.submit effect", effect)
	}

	// The two competing declarations are reported and never resolved: the
	// composition keeps both derived operations and names both claims.
	lineComposition := compositionByData(t, report, "sales.order_line")
	if len(lineComposition.Conflicts) != 2 {
		t.Fatalf("sales.order_line conflicts = %+v, want the two competing header-detail declarations",
			lineComposition.Conflicts)
	}
	for _, conflict := range lineComposition.Conflicts {
		if !strings.Contains(conflict.Detail, "does not choose one") {
			t.Fatalf("conflict detail = %q, want the rule's refusal to choose", conflict.Detail)
		}
	}

	// The projection is deterministic: the same declarations read twice give the
	// same report.
	again, err := StandardRecipesWorkspace(reference, "")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(report, again) {
		t.Fatalf("the same Workspace read twice differs")
	}
}

// The proposal the journey's Workspace reports is followable: writing exactly
// the one declaration it names changes the reading the way the proposal said.
// This is the claim docs/first-change.md needs in order to point a reader at
// `tei recipes` after the five steps: the report is not a hint, it is a
// prediction that one declaration clears two Applications' references and adds
// a usable composition in each.
func TestStandardRecipesTheJourneyProposalBuysTheNextFunction(t *testing.T) {
	const reference = "../../reference/workspace"

	before, err := StandardRecipesWorkspace(reference, "")
	if err != nil {
		t.Fatal(err)
	}

	// Add exactly one declaration: the persistence mapping the rank-1 proposal
	// names, on the database the proposal names. Nothing else changes.
	copied := t.TempDir()
	if err := os.CopyFS(copied, os.DirFS(reference)); err != nil {
		t.Fatal(err)
	}
	mapping := filepath.Join(copied, "databases", "master-data", "persistence")
	if err := os.MkdirAll(mapping, 0o755); err != nil {
		t.Fatal(err)
	}
	const customerMapping = `persist master_data.customer {
    database master_data
    semantic customer.customer
    table public.customers

    column customer.customer.customer_id -> customer_id storage int64 required
    column customer.customer.name -> customer_name storage varchar optional

    primary-key customer.customer.customer_id
}
`
	if err := os.WriteFile(filepath.Join(mapping, "customer.tei"), []byte(customerMapping), 0o644); err != nil {
		t.Fatal(err)
	}

	after, err := StandardRecipesWorkspace(copied, "")
	if err != nil {
		t.Fatal(err)
	}

	// The counts the proposal predicted: one declaration clears two unreached
	// entries and adds two compositions (one per Application).
	if after.Summary.Compositions != 4 || after.Summary.Usable != 4 {
		t.Fatalf("after: summary = %+v, want four usable compositions", after.Summary)
	}
	if after.Summary.Unreached != 1 || after.Summary.Proposals != 1 {
		t.Fatalf("after: summary = %+v, want the submit_order effect left alone", after.Summary)
	}
	if got, want := after.Summary.Compositions, before.Summary.Compositions+2; got != want {
		t.Fatalf("compositions %d -> %d, want exactly the two the proposal predicted", before.Summary.Compositions, got)
	}

	// customer.customer composes in BOTH Applications, from the same declaration.
	for _, application := range []string{"order_entry", "repair_intake"} {
		composition := compositionByApplicationAndData(t, after, application, "customer.customer")
		if composition.State != CompositionUsable {
			t.Fatalf("%s/customer.customer state = %q, want usable", application, composition.State)
		}
		if got, want := strings.Join(composition.Operations, ","), "list,read"; got != want {
			t.Fatalf("%s/customer.customer operations = %q, want %q", application, got, want)
		}
		wantIDs := []string{
			application + ".list.customer.customer",
			application + ".read.customer.customer",
		}
		if !reflect.DeepEqual(composition.OperationIDs, wantIDs) {
			t.Fatalf("%s/customer.customer operationIds = %v, want %v", application, composition.OperationIDs, wantIDs)
		}
	}

	// The one remaining unreached entry is the other proposal, which the
	// projection re-numbers to rank 1: the report is read again, not edited.
	if len(after.Unreached) != 1 || after.Unreached[0].Pattern != "order_entry.submit_order" ||
		after.Unreached[0].Reason != UnreachedCapabilityNoEffect {
		t.Fatalf("after: unreached = %+v, want the submit_order effect alone", after.Unreached)
	}
	if len(after.Proposals) != 1 || after.Proposals[0].Kind != "effect" ||
		after.Proposals[0].Rank != 1 {
		t.Fatalf("after: proposals = %+v, want the effect proposal alone at rank 1", after.Proposals)
	}

	// The declaration did not resolve the competing declarations: a conflict is
	// reported, never cleared by adding a mapping elsewhere.
	lineComposition := compositionByData(t, after, "sales.order_line")
	if len(lineComposition.Conflicts) != 2 {
		t.Fatalf("after: sales.order_line conflicts = %+v, want the same two claims", lineComposition.Conflicts)
	}

	// Determinism after the declaration too.
	again, err := StandardRecipesWorkspace(copied, "")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(after, again) {
		t.Fatalf("the copied Workspace read twice differs")
	}
}

func compositionByData(t *testing.T, report StandardRecipeReport, data string) DataComposition {
	t.Helper()
	for _, composition := range report.Compositions {
		if composition.Data == data {
			return composition
		}
	}
	t.Fatalf("the report has no composition for %s: %+v", data, report.Compositions)
	return DataComposition{}
}

func compositionByApplicationAndData(t *testing.T, report StandardRecipeReport, application, data string) DataComposition {
	t.Helper()
	for _, composition := range report.Compositions {
		if composition.Application == application && composition.Data == data {
			return composition
		}
	}
	t.Fatalf("the report has no composition for %s/%s: %+v", application, data, report.Compositions)
	return DataComposition{}
}
