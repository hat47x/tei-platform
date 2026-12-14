package operations

import "testing"

// TestIntegrationSurfaceCountersMatchTheirLists pins that every counter in
// `declarations` agrees with the list it summarizes.
//
// Before this change the struct counted EffectRules, WithViaCapability and
// PerConnection, but not Connections or UnattributedRules — so a reader could
// not check that connections + unattributedRules == effectRules without counting
// the arrays by hand. A rules total that cannot be reconciled with its parts is
// a number a reader has to trust rather than verify.
func TestIntegrationSurfaceCountersMatchTheirLists(t *testing.T) {
	for name, root := range map[string]string{
		"first-integration": "../../examples/first-integration",
		"stock-ledger":      "../../examples/stock-ledger",
	} {
		surface, err := IntegrationSurfaceWorkspace(root, "")
		if err != nil {
			t.Fatalf("%s: derive: %v", name, err)
		}

		// Connections pairs with its list exactly: one connection entry per rule.
		if surface.Declarations.Connections != len(surface.Connections) {
			t.Fatalf("%s: connections=%d but the list holds %d entries",
				name, surface.Declarations.Connections, len(surface.Connections))
		}
		// UnattributedRules counts rules, and its list holds gap entries, so it
		// pairs with the distinct subjects rather than the length. In the shipped
		// examples every unattributed rule contributes exactly one entry, so the
		// two happen to agree; the check uses the weaker identity that holds in
		// general.
		subjects := map[string]bool{}
		for _, gap := range surface.UnattributedRules {
			subjects[gap.Subject] = true
		}
		if surface.Declarations.UnattributedRules != len(subjects) {
			t.Fatalf("%s: unattributedRules=%d but the list names %d distinct rules",
				name, surface.Declarations.UnattributedRules, len(subjects))
		}

		// The parts add up to the total. Every rule is either attributed to a
		// declared capability (a connection) or named as unattributed; there is
		// no third outcome, so this identity must hold.
		if surface.Declarations.Connections+surface.Declarations.UnattributedRules != surface.Declarations.EffectRules {
			t.Fatalf("%s: connections(%d) + unattributedRules(%d) = %d, but effectRules=%d",
				name, surface.Declarations.Connections, surface.Declarations.UnattributedRules,
				surface.Declarations.Connections+surface.Declarations.UnattributedRules,
				surface.Declarations.EffectRules)
		}
	}
}

// TestIntegrationSurfaceCountersReconcileWithUnattributedRules pins the harder
// case: a rule whose trigger capability nobody declares must be counted as
// unattributed, not silently dropped from the total.
//
// The counter counts RULES while the list holds gap ENTRIES, and one such rule
// can add two entries (an unknown trigger and an unknown effect target). The
// identity is therefore over distinct subjects, which is what this checks — a
// change that made the counter count entries would break it.
func TestIntegrationSurfaceCountersReconcileWithUnattributedRules(t *testing.T) {
	surface := DeriveIntegrationSurface(integrationWorld(), "")
	if len(surface.UnattributedRules) == 0 {
		t.Fatal("the fixture declares a rule with an unknown trigger, so unattributedRules must be non-zero")
	}
	// The counter counts distinct rules named in the list.
	subjects := map[string]bool{}
	for _, gap := range surface.UnattributedRules {
		subjects[gap.Subject] = true
	}
	if surface.Declarations.UnattributedRules != len(subjects) {
		t.Fatalf("unattributedRules=%d but the list names %d distinct rules",
			surface.Declarations.UnattributedRules, len(subjects))
	}
	if surface.Declarations.Connections+surface.Declarations.UnattributedRules != surface.Declarations.EffectRules {
		t.Fatalf("connections(%d) + unattributedRules(%d) = %d, but effectRules=%d",
			surface.Declarations.Connections, surface.Declarations.UnattributedRules,
			surface.Declarations.Connections+surface.Declarations.UnattributedRules,
			surface.Declarations.EffectRules)
	}
}
