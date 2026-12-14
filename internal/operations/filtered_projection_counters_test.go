package operations

import "testing"

// TestEveryFilteredProjectionReconcilesCountersUnderAnyFilter generalises the bug
// fixed for integration-surface: a counter must be counted on the same side of
// the application filter as the list it summarises.
//
// integration-surface counted EffectRules before the filter while its parts were
// counted after, so a filter matching nothing reported a non-zero total against
// zero parts. The same shape is possible in the other two projections that accept
// a filter, so this test walks all of them across no filter, a valid filter and a
// filter that matches nothing, and asserts in each case that the counters equal
// the lengths of the lists they summarise.
//
// A list that is empty may be omitted from the JSON (omitempty), which is why this
// checks the Go values rather than the serialised form: a shell that counts a
// missing field as one element would report a defect that is not there.
func TestEveryFilteredProjectionReconcilesCountersUnderAnyFilter(t *testing.T) {
	filters := []string{"", "order_entry", "stock_ledger", "nonexistent_application"}

	t.Run("event-envelope", func(t *testing.T) {
		for _, filter := range filters {
			surface, err := EventEnvelopeWorkspace(lowcodeRoot, filter)
			if err != nil {
				t.Fatalf("filter=%q: %v", filter, err)
			}
			// Every counter equals its list.
			if surface.Declarations.Hooks != len(surface.Events) {
				t.Fatalf("filter=%q: hooks=%d but events=%d",
					filter, surface.Declarations.Hooks, len(surface.Events))
			}
			if surface.Declarations.PatternsWithoutHook != len(surface.PatternsWithoutHook) {
				t.Fatalf("filter=%q: patternsWithoutHook=%d but the list holds %d",
					filter, surface.Declarations.PatternsWithoutHook, len(surface.PatternsWithoutHook))
			}
			// The parts add up to the total.
			if surface.Declarations.Hooks+surface.Declarations.PatternsWithoutHook != surface.Declarations.Patterns {
				t.Fatalf("filter=%q: hooks(%d) + patternsWithoutHook(%d) = %d, but patterns=%d",
					filter, surface.Declarations.Hooks, surface.Declarations.PatternsWithoutHook,
					surface.Declarations.Hooks+surface.Declarations.PatternsWithoutHook,
					surface.Declarations.Patterns)
			}
		}
	})

	t.Run("data-linkage", func(t *testing.T) {
		roots := map[string]string{
			"reference":    referenceRoot,
			"stock-ledger": stockLedgerRoot,
		}
		for name, root := range roots {
			for _, filter := range filters {
				surface, err := DataLinkageWorkspace(root, filter)
				if err != nil {
					t.Fatalf("%s filter=%q: %v", name, filter, err)
				}
				if surface.Declarations.Links != len(surface.Links) {
					t.Fatalf("%s filter=%q: links=%d but the list holds %d",
						name, filter, surface.Declarations.Links, len(surface.Links))
				}
				if surface.Declarations.UnlinkedAliases != len(surface.UnlinkedAliases) {
					t.Fatalf("%s filter=%q: unlinkedAliases=%d but the list holds %d",
						name, filter, surface.Declarations.UnlinkedAliases, len(surface.UnlinkedAliases))
				}
				// Every declared alias is accounted for by a link or a named gap.
				distinct := map[string]bool{}
				for _, link := range surface.Links {
					distinct[string(link.Application)+"/"+string(link.Alias)] = true
				}
				for _, gap := range surface.UnlinkedAliases {
					distinct[gap.Subject] = true
				}
				if len(distinct) != surface.Declarations.Aliases {
					t.Fatalf("%s filter=%q: aliases=%d but %d distinct aliases are accounted for",
						name, filter, surface.Declarations.Aliases, len(distinct))
				}
			}
		}
	})

	t.Run("integration-surface", func(t *testing.T) {
		for _, filter := range filters {
			surface, err := IntegrationSurfaceWorkspace(firstIntegrationRoot, filter)
			if err != nil {
				t.Fatalf("filter=%q: %v", filter, err)
			}
			conns := surface.Declarations.Connections
			unattributed := surface.Declarations.UnattributedRules
			if conns+unattributed != surface.Declarations.EffectRules {
				t.Fatalf("filter=%q: connections(%d) + unattributedRules(%d) = %d, but effectRules=%d",
					filter, conns, unattributed, conns+unattributed, surface.Declarations.EffectRules)
			}
			if conns != len(surface.Connections) {
				t.Fatalf("filter=%q: connections=%d but the list holds %d",
					filter, conns, len(surface.Connections))
			}
			subjects := map[string]bool{}
			for _, gap := range surface.UnattributedRules {
				subjects[gap.Subject] = true
			}
			if unattributed != len(subjects) {
				t.Fatalf("filter=%q: unattributedRules=%d but the list names %d distinct rules",
					filter, unattributed, len(subjects))
			}
		}
	})
}
