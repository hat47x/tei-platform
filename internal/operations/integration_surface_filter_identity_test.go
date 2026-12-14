package operations

import "testing"

// TestIntegrationSurfaceCountersReconcileUnderAnyApplicationFilter pins the case
// that was broken: EffectRules was counted before the application filter, so it
// kept the unfiltered total while connections and unattributedRules covered only
// the filtered rules.
//
// Concretely, `tei integration-surface -workspace examples/stock-ledger
// -application nonexistent_app` reported effectRules=2 with connections=0 and
// unattributedRules=0. A reader who added the parts got 0 against a stated total
// of 2 and had no way to tell which number was wrong — the exact defect the
// counters were added to prevent, reintroduced by counting on the wrong side of
// the filter.
//
// The identity must hold for every filter value, including one that matches no
// application: a total must always equal the sum of its parts.
func TestIntegrationSurfaceCountersReconcileUnderAnyApplicationFilter(t *testing.T) {
	workspaces := map[string]string{
		"first-integration": firstIntegrationRoot,
		"stock-ledger":      stockLedgerRoot,
		"reference":         referenceRoot,
	}
	// An empty filter reports everything; a bogus one matches nothing; the
	// declared ones exercise a narrow but non-empty selection.
	filters := []string{"", "nonexistent_application", "stock_ledger", "order_entry"}

	for name, root := range workspaces {
		for _, filter := range filters {
			surface, err := IntegrationSurfaceWorkspace(root, filter)
			if err != nil {
				t.Fatalf("%s (filter=%q): %v", name, filter, err)
			}
			conns := surface.Declarations.Connections
			unattributed := surface.Declarations.UnattributedRules
			total := surface.Declarations.EffectRules
			if conns+unattributed != total {
				t.Fatalf("%s (filter=%q): connections(%d) + unattributedRules(%d) = %d, "+
					"but effectRules=%d", name, filter, conns, unattributed, conns+unattributed, total)
			}
			// The counters must also agree with the lists they summarize.
			if conns != len(surface.Connections) {
				t.Fatalf("%s (filter=%q): connections=%d but the list holds %d",
					name, filter, conns, len(surface.Connections))
			}
			subjects := map[string]bool{}
			for _, gap := range surface.UnattributedRules {
				subjects[gap.Subject] = true
			}
			if unattributed != len(subjects) {
				t.Fatalf("%s (filter=%q): unattributedRules=%d but the list names %d distinct rules",
					name, filter, unattributed, len(subjects))
			}
		}
	}
}

// TestIntegrationSurfaceFilterThatMatchesNothingReportsNoRules pins that a filter
// matching no application does not report rules. An earlier version reported the
// workspace total, which read as "2 effects concern this application" while
// listing none.
func TestIntegrationSurfaceFilterThatMatchesNothingReportsNoRules(t *testing.T) {
	surface, err := IntegrationSurfaceWorkspace(stockLedgerRoot, "nonexistent_application")
	if err != nil {
		t.Fatalf("%v", err)
	}
	if surface.Declarations.EffectRules != 0 {
		t.Fatalf("a filter matching no application reported effectRules=%d; "+
			"no rule concerns it, so the total must be 0",
			surface.Declarations.EffectRules)
	}
	if len(surface.Connections) != 0 || len(surface.UnattributedRules) != 0 {
		t.Fatalf("a filter matching no application reported %d connections and %d gaps",
			len(surface.Connections), len(surface.UnattributedRules))
	}
}
