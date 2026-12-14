package operations

import "testing"

// TestIntegrationSurfaceResolvesTheEffectTarget pins the check this change adds.
// The trigger and the via-capability were already resolved against the World; the
// effect's Data was not, so a rule naming Data nobody declares projected as a
// clean connection. That is the same silent pass the other checks exist to
// prevent.
//
// The fixture's third rule names sales.nowhere, which the World does not declare
// as Data, so this test also proves the check fires on a real gap rather than
// only on a synthetic one.
func TestIntegrationSurfaceResolvesTheEffectTarget(t *testing.T) {
	surface := DeriveIntegrationSurface(integrationWorld(), "")
	if len(surface.Connections) == 0 {
		t.Fatal("no connection to check")
	}

	// A rule whose target exists must report no gap for it.
	for _, connection := range surface.Connections {
		if connection.EffectData != "sales.stock" {
			continue
		}
		for _, gap := range connection.Unresolved {
			if gap.Reason == "unknown-effect-data" {
				t.Fatalf("%s names a declared Data but reports it unknown: %+v", connection.RuleID, gap)
			}
		}
	}

	// The rule whose target does not exist must be named. It is reported under
	// UnattributedRules because its trigger is also unknown, so both gaps are
	// checked there.
	gapCount := 0
	for _, gap := range surface.UnattributedRules {
		if gap.Reason != "unknown-effect-data" {
			continue
		}
		gapCount++
		if gap.Detail == "" || gap.Subject == "" {
			t.Fatalf("the gap is incomplete: %+v", gap)
		}
	}
	if gapCount != 1 {
		t.Fatalf("unknown effect targets reported = %d, want 1 (sales.nowhere): %+v",
			gapCount, surface.UnattributedRules)
	}
}

// TestFirstIntegrationExampleResolvesEveryEffectTarget pins the shipped example.
// Its rules name Data the example declares, so no gap must appear; a gap here
// would mean the projection rejects the example it was built to demonstrate.
func TestFirstIntegrationExampleResolvesEveryEffectTarget(t *testing.T) {
	surface, err := IntegrationSurfaceWorkspace("../../examples/first-integration", "")
	if err != nil {
		t.Fatalf("derive from the example workspace: %v", err)
	}
	for _, connection := range surface.Connections {
		for _, gap := range connection.Unresolved {
			if gap.Reason == "unknown-effect-data" {
				t.Fatalf("%s: the example declares %s, but the projection calls it unknown: %+v",
					connection.RuleID, connection.EffectData, gap)
			}
		}
	}
}
