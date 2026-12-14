package studiohost

import (
	"strings"
	"testing"
)

// ViewRecipes exposes the standard-recipe projection the CLI prints. The
// expectations below are written from the reference Workspace's declarations:
// order_entry declares browse + record on sales.order (with a persistence
// mapping), header-details on sales.order_line, a reference to customer.customer
// (which has NO persistence mapping in this Workspace), and an effectless
// command. Nothing here asserts that any derived operation may run.
func TestViewRecipesReportsTheCompositionOfTheReferenceApplication(t *testing.T) {
	host, err := NewReadOnly([]string{referenceWorkspace(t)})
	if err != nil {
		t.Fatal(err)
	}
	response := host.ViewRecipes("workspace-1", "order_entry")
	if !response.OK || response.Failure != nil || response.Value == nil {
		t.Fatalf("recipes=%+v failure=%+v", response, response.Failure)
	}
	report := response.Value
	if report.SchemaVersion != "tei.operations.standard-recipes/v0" {
		t.Fatalf("schemaVersion=%q", report.SchemaVersion)
	}
	if report.Effect != "read-only" {
		t.Fatalf("effect=%q; the Studio must not present the projection as an execution authority", report.Effect)
	}
	if report.Application != "order_entry" {
		t.Fatalf("application=%q", report.Application)
	}

	// Both mapped Data compose as usable.
	byData := map[string]string{}
	for _, composition := range report.Compositions {
		byData[composition.Data] = composition.State
	}
	if byData["sales.order"] != "usable" || byData["sales.order_line"] != "usable" {
		t.Fatalf("states=%v, want both mapped Data usable", byData)
	}

	// The declared reference reaches no Data in this Workspace, because
	// customer.customer has no persistence mapping here. The report must say so
	// rather than dropping the declaration.
	var referenceReason string
	for _, unreached := range report.Unreached {
		if unreached.Pattern == "order_entry.customer_reference" {
			referenceReason = unreached.Reason
		}
	}
	if referenceReason != "no-persistence" {
		t.Fatalf("customer_reference reason=%q, want no-persistence", referenceReason)
	}

	// The rank is a coverage order. The basis must say so and must not claim a
	// business priority.
	for _, proposal := range report.Proposals {
		if proposal.Basis == "" {
			t.Fatalf("proposal %s/%s carries no basis", proposal.Kind, proposal.Subject)
		}
		if !strings.Contains(proposal.Basis, "not which work matters first") {
			t.Fatalf("basis=%q; the rank must not read as a business priority", proposal.Basis)
		}
	}
	// A filtered report counts within the filter, and the basis says so.
	if len(report.Proposals) > 0 && !strings.Contains(report.Proposals[0].Basis,
		"cover application order_entry only") {
		t.Fatalf("basis=%q; a filtered report must state that its counts cover the filtered application only",
			report.Proposals[0].Basis)
	}
}

// An empty application ID is refused rather than read as "every application":
// a screen that asks for nothing gets an argument failure, not a report it
// cannot place.
func TestViewRecipesRefusesAnEmptyApplication(t *testing.T) {
	host, err := NewReadOnly([]string{referenceWorkspace(t)})
	if err != nil {
		t.Fatal(err)
	}
	for _, application := range []string{"", "   "} {
		response := host.ViewRecipes("workspace-1", application)
		if response.OK || response.Failure == nil || response.Failure.Code != "INVALID_ARGUMENT" {
			t.Fatalf("application=%q: %+v", application, response)
		}
	}
}

// The projection must not promote a filtered rank into a workspace-wide one:
// the same declaration that reaches one entry in the filtered report reaches
// two workspace-wide, so the two reports must disagree on the count and agree
// that the basis states its scope.
// A filtered report counts within the filter. repair_intake names
// customer.customer, whose persistence mapping also serves order_entry
// workspace-wide; the filtered report must show ONE clear (not the
// workspace-wide two) and its basis must say the counts cover the filtered
// application only, so a reader cannot promote the filtered rank into a
// workspace-wide reach.
func TestViewRecipesFilteredReportCountsWithinTheFilter(t *testing.T) {
	host, err := NewReadOnly([]string{referenceWorkspace(t)})
	if err != nil {
		t.Fatal(err)
	}
	filtered := host.ViewRecipes("workspace-1", "repair_intake")
	if !filtered.OK || filtered.Value == nil {
		t.Fatalf("filtered=%+v failure=%+v", filtered, filtered.Failure)
	}
	if len(filtered.Value.Compositions) != 0 {
		t.Fatalf("repair_intake composes nothing, but the report has %+v", filtered.Value.Compositions)
	}
	if len(filtered.Value.Unreached) != 1 || filtered.Value.Unreached[0].Next == nil {
		t.Fatalf("unreached=%+v, want the one reference with a proposal", filtered.Value.Unreached)
	}
	if len(filtered.Value.Proposals) != 1 {
		t.Fatalf("proposals=%+v, want one", filtered.Value.Proposals)
	}
	proposal := filtered.Value.Proposals[0]
	if proposal.Subject != "customer.customer" || proposal.Kind != "persistence" {
		t.Fatalf("proposal=%+v", proposal)
	}
	// ONE clear inside the filter: the workspace-wide report shows the same
	// declaration clearing order_entry's reference too, so this number is the
	// filtered scope, not the declaration's full reach.
	if len(proposal.Clears) != 1 {
		t.Fatalf("clears=%v, want only the filtered application's entry", proposal.Clears)
	}
	if !strings.Contains(proposal.Basis, "cover application repair_intake only") {
		t.Fatalf("basis=%q, want the filtered scope", proposal.Basis)
	}
	if !strings.Contains(proposal.Basis, "may reach more entries in other applications") {
		t.Fatalf("basis=%q, want the pointer to the reach outside the filter", proposal.Basis)
	}
}
