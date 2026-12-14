package studiohost

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"tei/internal/operations"
)

// The documented first-user journey (docs/first-change.md) edits the reference
// Workspace. The Studio host path must read the journey's Workspace the same way
// the CLI does, one Application at a time (the host asks for an application ID;
// a screen shows one Application), and the rank-1 proposal the report names must
// be the one the host also names.
//
// The expectations are written from the Workspace's declarations: order_entry
// declares a reference through sales.order.customer to customer.customer, and
// master_data declares no persistence mapping for it; the capability behind
// submit_order names no effect.
func TestViewRecipesReadsTheJourneyWorkspacePerApplication(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", "..", "reference", "workspace"))
	if err != nil {
		t.Fatal(err)
	}
	host, err := NewReadOnly([]string{root})
	if err != nil {
		t.Fatal(err)
	}
	response := host.ViewRecipes("workspace-1", "order_entry")
	if !response.OK || response.Failure != nil || response.Value == nil {
		t.Fatalf("recipes=%+v failure=%+v", response, response.Failure)
	}
	report := response.Value
	if report.Application != "order_entry" {
		t.Fatalf("application = %q", report.Application)
	}
	if len(report.Compositions) != 2 {
		t.Fatalf("compositions = %d, want the two mapped Data", len(report.Compositions))
	}

	// The reference that reaches no Data is named with its reason and the one
	// declaration kind that would let it reach a Data.
	var customerReason string
	for _, entry := range report.Unreached {
		if entry.Pattern == "order_entry.customer_reference" {
			customerReason = entry.Reason
		}
	}
	if customerReason != operations.UnreachedNoPersistence {
		t.Fatalf("order_entry.customer_reference reason = %q, want %q",
			customerReason, operations.UnreachedNoPersistence)
	}

	// The host's report is filtered to one Application, so the same missing
	// mapping is one entry here and its basis states the filter's scope. The
	// effect proposal for submit_order is in this Application too, so the
	// filtered report names two proposals; the persistence one is looked up by
	// its own identity, not by position.
	var persistence *operations.RecipeProposal
	for i := range report.Proposals {
		if report.Proposals[i].Kind == "persistence" {
			persistence = &report.Proposals[i]
		}
	}
	if persistence == nil {
		t.Fatalf("proposals = %+v, want the customer.customer persistence among them", report.Proposals)
	}
	if persistence.Subject != "customer.customer" || persistence.Where != "master_data" {
		t.Fatalf("proposal = %+v, want the customer.customer persistence in master_data", *persistence)
	}
	proposal := *persistence
	if !reflect.DeepEqual(proposal.Clears, []string{"order_entry/order_entry.customer_reference"}) {
		t.Fatalf("clears = %v, want the one filtered entry", proposal.Clears)
	}
	if !strings.Contains(proposal.Basis, "cover application order_entry only") {
		t.Fatalf("basis = %q, want the filtered scope", proposal.Basis)
	}
	// The capability-without-effect entry is the other one the filter keeps.
	var submitReason string
	for _, entry := range report.Unreached {
		if entry.Pattern == "order_entry.submit_order" {
			submitReason = entry.Reason
		}
	}
	if submitReason != operations.UnreachedCapabilityNoEffect {
		t.Fatalf("order_entry.submit_order reason = %q, want %q", submitReason, operations.UnreachedCapabilityNoEffect)
	}
}

// The proposal is followable through the Studio path too: one declaration added
// to a copy of the journey's Workspace turns the unreached reference into a
// usable composition in the Application the screen asked for.
func TestViewRecipesTheJourneyProposalBuysTheNextFunction(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", "..", "reference", "workspace"))
	if err != nil {
		t.Fatal(err)
	}
	copied := t.TempDir()
	if err := os.CopyFS(copied, os.DirFS(root)); err != nil {
		t.Fatal(err)
	}
	mapping := filepath.Join(copied, "databases", "master-data", "persistence")
	if err := os.MkdirAll(mapping, 0o755); err != nil {
		t.Fatal(err)
	}
	// The declaration the rank-1 proposal names, on the database it names.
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

	host, err := NewReadOnly([]string{copied})
	if err != nil {
		t.Fatal(err)
	}
	response := host.ViewRecipes("workspace-1", "order_entry")
	if !response.OK || response.Failure != nil || response.Value == nil {
		t.Fatalf("recipes=%+v failure=%+v", response, response.Failure)
	}
	report := response.Value
	if len(report.Compositions) != 3 {
		t.Fatalf("compositions = %d, want the two mapped Data plus customer.customer", len(report.Compositions))
	}

	var customer *operations.DataComposition
	for i := range report.Compositions {
		if report.Compositions[i].Data == "customer.customer" {
			customer = &report.Compositions[i]
		}
	}
	if customer == nil {
		t.Fatalf("customer.customer is missing from %+v", report.Compositions)
	}
	if customer.State != operations.CompositionUsable {
		t.Fatalf("customer.customer state = %q, want usable", customer.State)
	}
	if got, want := strings.Join(customer.Operations, ","), "list,read"; got != want {
		t.Fatalf("customer.customer operations = %q, want %q", got, want)
	}
	wantIDs := []string{"order_entry.list.customer.customer", "order_entry.read.customer.customer"}
	if !reflect.DeepEqual(customer.OperationIDs, wantIDs) {
		t.Fatalf("customer.customer operationIds = %v, want %v", customer.OperationIDs, wantIDs)
	}

	// The proposal the report named is spent; the other one is what remains.
	if len(report.Proposals) != 1 || report.Proposals[0].Kind != "effect" ||
		report.Proposals[0].Subject != "sales.order.submit" {
		t.Fatalf("proposals = %+v, want the submit_order effect alone", report.Proposals)
	}
	if len(report.Unreached) != 1 || report.Unreached[0].Pattern != "order_entry.submit_order" {
		t.Fatalf("unreached = %+v, want the submit_order entry alone", report.Unreached)
	}
}
