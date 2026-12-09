package operations

import (
	"os"
	"testing"
)

// TestEveryPublishedGapCarriesSubjectReasonAndDetail pins a property the whole
// projection family promises and no single test covered: a published gap must
// name what it is about, say why in a stable code, and explain in prose.
//
// A gap with a subject and a reason but no detail tells a reader that something
// is missing without saying what to do about it; a gap with no subject makes the
// reason unusable because the reader cannot find the declaration it refers to.
// Each projection grew its own gap assertions, so a projection that emitted an
// empty field would only be noticed by whoever happened to check that one field.
func TestEveryPublishedGapCarriesSubjectReasonAndDetail(t *testing.T) {
	check := func(t *testing.T, projection string, gaps []ProjectionGap) {
		t.Helper()
		for _, gap := range gaps {
			if gap.Subject == "" {
				t.Errorf("%s: a gap has reason %q but no subject, so a reader cannot find "+
					"the declaration it refers to", projection, gap.Reason)
			}
			if gap.Reason == "" {
				t.Errorf("%s: gap %q has no reason code", projection, gap.Subject)
			}
			if gap.Detail == "" {
				t.Errorf("%s: gap %q (reason %q) has no detail, so the reader is told "+
					"something is wrong without being told what",
					projection, gap.Subject, gap.Reason)
			}
		}
	}

	t.Run("integration-surface", func(t *testing.T) {
		for name, root := range map[string]string{
			"first-integration": firstIntegrationRoot,
			"stock-ledger":      stockLedgerRoot,
		} {
			surface, err := IntegrationSurfaceWorkspace(root, "")
			if err != nil {
				t.Fatalf("%s: %v", name, err)
			}
			check(t, "integration-surface/"+name, surface.UnattributedRules)
		}
		// The shipped examples declare every capability their rules name, so they
		// never produce an unknown-trigger, unknown-effect-data or
		// unknown-via-capability gap. The synthetic world does, and it is the only
		// input that exercises those reasons — checking only the examples would
		// leave the reasons that matter most untested.
		synthetic := DeriveIntegrationSurface(integrationWorld(), "")
		if len(synthetic.UnattributedRules) == 0 {
			t.Fatal("the synthetic world declares a rule with an unknown trigger, so it " +
				"must produce at least one unattributed gap; without one this subtest " +
				"would check nothing")
		}
		check(t, "integration-surface/synthetic", synthetic.UnattributedRules)
		// A connection that reached a declared capability can still carry gaps
		// (unknown via-capability, unknown effect Data), so check those too.
		for _, connection := range synthetic.Connections {
			check(t, "integration-surface/synthetic/"+string(connection.RuleID), connection.Unresolved)
		}
	})

	t.Run("event-envelope", func(t *testing.T) {
		surface, err := EventEnvelopeWorkspace(lowcodeRoot, "order_entry")
		if err != nil {
			t.Fatalf("%v", err)
		}
		// event-envelope publishes hookless patterns and outputless hooks as facts
		// (application, pattern, hook), not as gaps with a reason code: there is
		// nothing wrong with a pattern that declares no hook, only something the
		// reader should see. Each entry must still identify a declaration.
		for _, hookless := range surface.PatternsWithoutHook {
			if hookless.Application == "" {
				t.Errorf("event-envelope: a hookless pattern has no application, so a reader "+
					"cannot find which application declares pattern %q", hookless.Pattern)
			}
			if hookless.Pattern == "" {
				t.Errorf("event-envelope: a hookless entry names application %q but no pattern",
					hookless.Application)
			}
		}
		for _, outputless := range surface.HooksWithoutOutput {
			if outputless.Pattern == "" {
				t.Errorf("event-envelope: a hook without output (%q) names no pattern",
					outputless.Hook)
			}
			if outputless.Hook == "" {
				t.Errorf("event-envelope: a hook without output names no hook, so a reader "+
					"cannot find the declaration it refers to (pattern %q)", outputless.Pattern)
			}
		}
	})

	t.Run("data-linkage", func(t *testing.T) {
		for name, root := range map[string]string{
			"reference":    referenceRoot,
			"stock-ledger": stockLedgerRoot,
		} {
			surface, err := DataLinkageWorkspace(root, "")
			if err != nil {
				t.Fatalf("%s: %v", name, err)
			}
			check(t, "data-linkage/"+name, surface.UnlinkedAliases)
		}
	})

	t.Run("external-contract", func(t *testing.T) {
		body, err := os.ReadFile(ekiSnapshotPath)
		if err != nil {
			t.Fatalf("read fixture: %v", err)
		}
		contract, err := ReadExternalContract(body)
		if err != nil {
			t.Fatalf("%v", err)
		}
		check(t, "external-contract", contract.Unresolved)
		// An imported operation's own Unresolved is a list of reason strings, not
		// gaps: the operation object carries codes only, and the prose lives in the
		// document-level list. A code is useless if it names nothing to look up, so
		// each one must be non-empty.
		for _, operation := range contract.Operations {
			for _, reason := range operation.Unresolved {
				if reason == "" {
					t.Errorf("external-contract: %s %s lists an empty unresolved reason",
						operation.Method, operation.Path)
				}
			}
		}
	})

	t.Run("operation-api", func(t *testing.T) {
		document, err := OperationAPIWorkspace(referenceRoot, "order_entry", "order_entry.update.sales.order")
		if err != nil {
			t.Fatalf("%v", err)
		}
		check(t, "operation-api", document.Unresolved)
	})

	t.Run("application-api", func(t *testing.T) {
		document, err := ApplicationAPIWorkspace(referenceRoot, "order_entry")
		if err != nil {
			t.Fatalf("%v", err)
		}
		check(t, "application-api", document.Unresolved)
	})

	t.Run("external-utilization", func(t *testing.T) {
		body, err := os.ReadFile(ekiSnapshotPath)
		if err != nil {
			t.Fatalf("read fixture: %v", err)
		}
		contract, err := ReadExternalContract(body)
		if err != nil {
			t.Fatalf("%v", err)
		}
		surface := DeriveExternalUtilizationSurface(contract)
		for _, operation := range surface.Operations {
			for _, requirement := range operation.Requirements {
				if requirement.Detail == "" {
					t.Errorf("external-utilization: %s %s requirement %q has no detail",
						operation.Method, operation.Path, requirement.Kind)
				}
			}
		}
	})
}
