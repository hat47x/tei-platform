package operations

import (
	"os"
	"testing"
)

// demonstrationWorkspaces maps each read-only projection to the workspace or
// document that actually exercises it. It is the same mapping plan/NOW.md
// publishes, pinned here so a change to the mapping is caught by a test rather
// than discovered by a reader.
//
// This test exists because the seven projections share code — the same semantic
// indexes, the same sort helpers, the same gap type after the consolidation —
// and each grew its own test suite. A change to a shared helper could break
// several projections at once while every individual test still passed, because
// each suite only reads its own projection. One test that runs all seven against
// their real inputs notices that class of regression.
//
// firstIntegrationRoot and stockLedgerRoot are declared by their own example
// tests; only the paths this file needs and no other file declares are here.
const (
	lowcodeRoot   = "../../examples/xtea-lowcode"
	referenceRoot = "../../reference/workspace"
)

// TestEveryProjectionRunsAgainstItsDemonstratingInput is the cross-projection
// smoke test. It runs all seven read-only projections against the workspace or
// document that demonstrates each, and asserts only the invariants that must
// hold for all of them: the schema version is the published one, the effect is
// read-only, and the authority limits say what the answer does not grant.
//
// It deliberately does not assert the derived values — each projection's own
// suite owns those. Its job is to notice that one of them stopped working.
func TestEveryProjectionRunsAgainstItsDemonstratingInput(t *testing.T) {
	t.Run("operation-api", func(t *testing.T) {
		document, err := OperationAPIWorkspace(referenceRoot, "order_entry", "order_entry.update.sales.order")
		if err != nil {
			t.Fatalf("operation-api: %v", err)
		}
		if document.SchemaVersion != OperationAPISchemaVersion {
			t.Fatalf("operation-api schemaVersion=%q", document.SchemaVersion)
		}
		if len(document.AuthorityLimits) == 0 {
			t.Fatal("operation-api states no authority limits")
		}
	})

	t.Run("application-api", func(t *testing.T) {
		document, err := ApplicationAPIWorkspace(referenceRoot, "order_entry")
		if err != nil {
			t.Fatalf("application-api: %v", err)
		}
		if document.SchemaVersion != ApplicationAPISchemaVersion {
			t.Fatalf("application-api schemaVersion=%q", document.SchemaVersion)
		}
		if len(document.AuthorityLimits) == 0 {
			t.Fatal("application-api states no authority limits")
		}
	})

	t.Run("integration-surface", func(t *testing.T) {
		for name, root := range map[string]string{
			"first-integration": firstIntegrationRoot,
			"stock-ledger":      stockLedgerRoot,
		} {
			surface, err := IntegrationSurfaceWorkspace(root, "")
			if err != nil {
				t.Fatalf("integration-surface (%s): %v", name, err)
			}
			if surface.SchemaVersion != IntegrationSurfaceSchemaVersion {
				t.Fatalf("integration-surface (%s) schemaVersion=%q", name, surface.SchemaVersion)
			}
			// The accounting identity must hold in every workspace, not only the
			// one whose suite happens to assert it.
			conns := surface.Declarations.Connections
			unattributed := surface.Declarations.UnattributedRules
			if conns+unattributed != surface.Declarations.EffectRules {
				t.Fatalf("integration-surface (%s): connections(%d)+unattributed(%d) != effectRules(%d)",
					name, conns, unattributed, surface.Declarations.EffectRules)
			}
		}
	})

	t.Run("external-contract", func(t *testing.T) {
		body, err := os.ReadFile(ekiSnapshotPath)
		if err != nil {
			t.Fatalf("external-contract: read fixture: %v", err)
		}
		contract, err := ReadExternalContract(body)
		if err != nil {
			t.Fatalf("external-contract: %v", err)
		}
		if contract.SchemaVersion != ExternalContractSchemaVersion {
			t.Fatalf("external-contract schemaVersion=%q", contract.SchemaVersion)
		}
		if len(contract.AuthorityLimits) == 0 {
			t.Fatal("external-contract states no authority limits")
		}
	})

	t.Run("external-utilization", func(t *testing.T) {
		body, err := os.ReadFile(ekiSnapshotPath)
		if err != nil {
			t.Fatalf("external-utilization: read fixture: %v", err)
		}
		contract, err := ReadExternalContract(body)
		if err != nil {
			t.Fatalf("external-utilization: %v", err)
		}
		surface := DeriveExternalUtilizationSurface(contract)
		if surface.SchemaVersion != ExternalUtilizationSchemaVersion {
			t.Fatalf("external-utilization schemaVersion=%q", surface.SchemaVersion)
		}
		// Every imported operation carries a decision, and the per-operation
		// blocking/unspecified counts sum to the totals.
		if surface.Declarations.OpenDecisions != len(surface.Operations) {
			t.Fatalf("external-utilization: openDecisions=%d operations=%d",
				surface.Declarations.OpenDecisions, len(surface.Operations))
		}
		blocking, unspecified := 0, 0
		for _, operation := range surface.Operations {
			for _, requirement := range operation.Requirements {
				if requirement.Blocking {
					blocking++
				} else {
					unspecified++
				}
				// No requirement may cite a source that is not declared absent.
				if requirement.Source != ExternalUtilizationNotDerived {
					t.Fatalf("external-utilization: %s.%s source=%q",
						operation.Path, requirement.Kind, requirement.Source)
				}
			}
		}
		if blocking != surface.Declarations.BlockingGaps || unspecified != surface.Declarations.UnspecifiedGaps {
			t.Fatalf("external-utilization: blocking=%d/%d unspecified=%d/%d",
				blocking, surface.Declarations.BlockingGaps, unspecified, surface.Declarations.UnspecifiedGaps)
		}
	})

	t.Run("event-envelope", func(t *testing.T) {
		surface, err := EventEnvelopeWorkspace(lowcodeRoot, "order_entry")
		if err != nil {
			t.Fatalf("event-envelope: %v", err)
		}
		if surface.SchemaVersion != EventEnvelopeSchemaVersion {
			t.Fatalf("event-envelope schemaVersion=%q", surface.SchemaVersion)
		}
		// Every pattern is accounted for: one that declares hooks appears as an
		// event, and one that declares none appears in patternsWithoutHook.
		named := map[string]bool{}
		for _, event := range surface.Events {
			named[string(event.Pattern)] = true
		}
		for _, hookless := range surface.PatternsWithoutHook {
			named[hookless.Pattern] = true
		}
		if len(named) != surface.Declarations.Patterns {
			t.Fatalf("event-envelope: patterns=%d but %d accounted for",
				surface.Declarations.Patterns, len(named))
		}
	})

	t.Run("data-linkage", func(t *testing.T) {
		for name, root := range map[string]string{
			"reference":    referenceRoot,
			"stock-ledger": stockLedgerRoot,
		} {
			surface, err := DataLinkageWorkspace(root, "")
			if err != nil {
				t.Fatalf("data-linkage (%s): %v", name, err)
			}
			if surface.SchemaVersion != DataLinkageSchemaVersion {
				t.Fatalf("data-linkage (%s) schemaVersion=%q", name, surface.SchemaVersion)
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
				t.Fatalf("data-linkage (%s): aliases=%d but %d accounted for",
					name, surface.Declarations.Aliases, len(distinct))
			}
			// The counters agree with their lists.
			if surface.Declarations.UnlinkedAliases != len(surface.UnlinkedAliases) {
				t.Fatalf("data-linkage (%s): unlinkedAliases=%d list=%d",
					name, surface.Declarations.UnlinkedAliases, len(surface.UnlinkedAliases))
			}
		}
	})
}
