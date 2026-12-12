package studiohost

import (
	"reflect"
	"strings"
	"testing"

	"tei/internal/operations"
)

// The CLI reads two scopes: with `-application` it reads one application, and
// without it it reads the whole Workspace. The host path must offer the same
// two scopes as two contracts, so a screen can choose the question it asks and
// the report states the scope it answered.
//
// The expectations are written from the reference Workspace's declarations:
// order_entry and repair_intake each declare a reference through
// sales.order.customer to customer.customer, master_data declares no persistence
// mapping for it, the capability behind submit_order names no effect, and
// sales.order_line carries two competing header-detail declarations.
func TestViewRecipesWorkspaceReadsEveryApplication(t *testing.T) {
	host, err := NewReadOnly([]string{referenceWorkspace(t)})
	if err != nil {
		t.Fatal(err)
	}
	response := host.ViewRecipesWorkspace("workspace-1")
	if !response.OK || response.Failure != nil || response.Value == nil {
		t.Fatalf("recipes=%+v failure=%+v", response, response.Failure)
	}
	report := response.Value
	if report.Application != "" {
		t.Fatalf("application = %q, want empty: the whole-Workspace read names no application", report.Application)
	}
	if report.Summary.Applications != 2 {
		t.Fatalf("applications = %d, want order_entry and repair_intake", report.Summary.Applications)
	}
	if report.Summary.Compositions != 2 || report.Summary.Usable != 2 {
		t.Fatalf("summary = %+v, want the two mapped Data usable", report.Summary)
	}
	if report.Summary.Unreached != 3 || report.Summary.Proposals != 2 {
		t.Fatalf("summary = %+v, want three unreached declarations and two proposals", report.Summary)
	}

	// ONE declaration clears two applications' references, and the basis states
	// that the counts cover every application. This is the fact a filtered
	// report cannot show.
	if len(report.Proposals) != 2 {
		t.Fatalf("proposals = %+v, want the persistence and the effect", report.Proposals)
	}
	persistence := report.Proposals[0]
	if persistence.Kind != "persistence" || persistence.Subject != "customer.customer" ||
		persistence.Where != "master_data" || persistence.Rank != 1 {
		t.Fatalf("rank 1 = %+v, want the customer.customer persistence in master_data", persistence)
	}
	wantClears := []string{"order_entry/order_entry.customer_reference", "repair_intake/repair_intake.customer_reference"}
	if !reflect.DeepEqual(persistence.Clears, wantClears) {
		t.Fatalf("clears = %v, want both applications' references", persistence.Clears)
	}
	if !reflect.DeepEqual(persistence.Applications, []string{"order_entry", "repair_intake"}) {
		t.Fatalf("applications = %v, want both applications", persistence.Applications)
	}
	if !strings.Contains(persistence.Basis, "cover every application") {
		t.Fatalf("basis = %q, want the whole-Workspace scope", persistence.Basis)
	}

	// The competing declarations are reported and never resolved.
	var lineConflicts int
	for _, composition := range report.Compositions {
		if composition.Data == "sales.order_line" {
			lineConflicts = len(composition.Conflicts)
		}
	}
	if lineConflicts != 2 {
		t.Fatalf("sales.order_line conflicts = %d, want the two competing declarations", lineConflicts)
	}
}

// The two scopes are different contracts, and the reports say so: the filtered
// read counts within its application and the whole-Workspace read counts across
// all of them. A screen that shows only the filtered read cannot show that one
// declaration clears two applications.
func TestViewRecipesWorkspaceAndTheApplicationReadStateTheirScopes(t *testing.T) {
	host, err := NewReadOnly([]string{referenceWorkspace(t)})
	if err != nil {
		t.Fatal(err)
	}
	wide := host.ViewRecipesWorkspace("workspace-1")
	filtered := host.ViewRecipes("workspace-1", "order_entry")
	if !wide.OK || wide.Value == nil || !filtered.OK || filtered.Value == nil {
		t.Fatalf("wide=%+v filtered=%+v", wide, filtered)
	}

	if wide.Value.Application != "" || filtered.Value.Application != "order_entry" {
		t.Fatalf("applications = %q / %q, want the whole read to name none and the filtered read to name order_entry",
			wide.Value.Application, filtered.Value.Application)
	}

	// The same declaration appears in both, with the counts scoped to each read.
	var widePersistence, filteredPersistence *operations.RecipeProposal
	for i := range wide.Value.Proposals {
		if wide.Value.Proposals[i].Kind == "persistence" {
			widePersistence = &wide.Value.Proposals[i]
		}
	}
	for i := range filtered.Value.Proposals {
		if filtered.Value.Proposals[i].Kind == "persistence" {
			filteredPersistence = &filtered.Value.Proposals[i]
		}
	}
	if widePersistence == nil || filteredPersistence == nil {
		t.Fatalf("a scope is missing the persistence proposal: wide=%+v filtered=%+v",
			wide.Value.Proposals, filtered.Value.Proposals)
	}
	if len(widePersistence.Clears) != 2 || len(filteredPersistence.Clears) != 1 {
		t.Fatalf("clears wide=%v filtered=%v, want two and one", widePersistence.Clears, filteredPersistence.Clears)
	}
	if !strings.Contains(filteredPersistence.Basis, "cover application order_entry only") {
		t.Fatalf("filtered basis = %q, want the filtered scope", filteredPersistence.Basis)
	}
	if !strings.Contains(widePersistence.Basis, "cover every application") {
		t.Fatalf("wide basis = %q, want the whole-Workspace scope", widePersistence.Basis)
	}
}

// The whole-Workspace read still refuses a workspace outside the allowlist, and
// it is a read: the refusal is the host's, not the projection's.
func TestViewRecipesWorkspaceRefusesAnUnlistedWorkspace(t *testing.T) {
	host, err := NewReadOnly([]string{referenceWorkspace(t)})
	if err != nil {
		t.Fatal(err)
	}
	response := host.ViewRecipesWorkspace("workspace-2")
	if response.OK || response.Failure == nil {
		t.Fatalf("response = %+v, want a failure for an unlisted workspace", response)
	}
}
