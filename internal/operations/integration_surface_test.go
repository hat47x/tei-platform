package operations

import (
	"path/filepath"
	"testing"

	"tei/internal/application"
	"tei/internal/core"
	"tei/internal/ir"
	"tei/internal/semantic"
)

// integrationWorld is a small World with two capabilities and three declared
// effect rules: one healthy, one whose delegated capability does not exist, and
// one whose trigger does not exist. It is written here rather than in a
// Workspace so the three cases can be asserted element by element.
func integrationWorld() ir.World {
	return ir.World{
		Semantics: []semantic.Namespace{{
			ID: "sales",
			// The Data the effect rules name. A World with rules on Data has to
			// declare that Data, or the projection cannot tell a resolved target
			// from an unknown one.
			Data: []semantic.Data{
				{
					ID: "sales.order",
					Attributes: []semantic.Attribute{
						{ID: "sales.order.id", TypeRef: "std.identifier"},
					},
				},
				{
					ID: "sales.stock",
					Attributes: []semantic.Attribute{
						{ID: "sales.stock.on_hand", TypeRef: "std.integer"},
					},
				},
			},
			Capabilities: []semantic.Capability{
				{ID: "sales.order.submit", Output: "sales.order"},
				{ID: "sales.stock.decrement", Output: "sales.stock"},
				{
					ID:     "sales.order.notify",
					Inputs: []semantic.Parameter{{Name: "order", Type: "sales.order"}},
				},
			},
			EffectRules: []semantic.EffectRule{
				{
					ID:            "sales.order.stock",
					OnCapability:  "sales.order.submit",
					Stage:         "after-commit",
					EffectKind:    semantic.DataEffectUpdate,
					EffectData:    "sales.stock",
					ViaCapability: "sales.stock.decrement",
					OnFailure:     "compensate",
				},
				{
					ID:            "sales.order.audit",
					OnCapability:  "sales.order.submit",
					Stage:         "after-commit",
					EffectKind:    semantic.DataEffectCreate,
					EffectData:    "sales.audit",
					ViaCapability: "sales.audit.append",
				},
				{
					ID:           "sales.order.ghost",
					OnCapability: "sales.order.nonexistent",
					Stage:        "after-commit",
					EffectKind:   semantic.DataEffectCreate,
					EffectData:   "sales.nowhere",
				},
			},
		}},
		Applications: []application.Application{{
			ID:           "order_entry",
			SemanticUses: []core.CanonicalID{"sales"},
		}},
	}
}

// TestIntegrationSurfaceNamesTheDeclaredConnection pins the derived half: which
// capability raises the effect, at which stage, and through which capability.
func TestIntegrationSurfaceNamesTheDeclaredConnection(t *testing.T) {
	surface := DeriveIntegrationSurface(integrationWorld(), "")
	if surface.SchemaVersion != "tei.operations.integration-surface/v0" {
		t.Fatalf("schemaVersion=%q", surface.SchemaVersion)
	}
	if surface.Effect != "read-only" {
		t.Fatalf("effect=%q", surface.Effect)
	}
	if surface.Declarations.EffectRules != 3 {
		t.Fatalf("declarations=%+v, want 3 rules read", surface.Declarations)
	}

	var stock *IntegrationConnection
	for i := range surface.Connections {
		if surface.Connections[i].RuleID == "sales.order.stock" {
			stock = &surface.Connections[i]
		}
	}
	if stock == nil {
		t.Fatalf("the healthy rule was not projected: %+v", surface.Connections)
	}
	if stock.Trigger != "sales.order.submit" {
		t.Fatalf("trigger=%q, want the capability whose execution raises the effect", stock.Trigger)
	}
	if stock.Stage != "after-commit" {
		t.Fatalf("stage=%q", stock.Stage)
	}
	if stock.EffectKind != "update" || stock.EffectData != "sales.stock" {
		t.Fatalf("effect=%q on %q", stock.EffectKind, stock.EffectData)
	}
	if stock.ViaCapability != "sales.stock.decrement" {
		t.Fatalf("viaCapability=%q", stock.ViaCapability)
	}
	if stock.OnFailure != "compensate" {
		t.Fatalf("onFailure=%q", stock.OnFailure)
	}
	if len(stock.Unresolved) != 0 {
		t.Fatalf("a complete rule reports gaps: %+v", stock.Unresolved)
	}
}

// TestIntegrationSurfaceInventsNoConnectionBehaviour is the central claim. An
// effect rule says what runs; it says nothing about how a third party is
// reached. Every delivery field must be stated as not-derived, because an
// empty or guessed one is read as "no authentication needed" or "safe to retry".
func TestIntegrationSurfaceInventsNoConnectionBehaviour(t *testing.T) {
	surface := DeriveIntegrationSurface(integrationWorld(), "")
	if len(surface.Connections) == 0 {
		t.Fatal("no connection to check")
	}
	for _, connection := range surface.Connections {
		delivery := connection.Delivery
		for name, value := range map[string]string{
			"destination":     delivery.Destination,
			"messageFormat":   delivery.MessageFormat,
			"authentication":  delivery.Authentication,
			"retry":           delivery.Retry,
			"idempotencyKey":  delivery.IdempotencyKey,
			"deliveryReceipt": delivery.DeliveryReceipt,
		} {
			if value != IntegrationBehaviourNotDerived {
				t.Fatalf("%s.%s=%q, want %q", connection.RuleID, name, value, IntegrationBehaviourNotDerived)
			}
		}
		if delivery.Reason == "" {
			t.Fatalf("%s states no reason for the not-derived fields", connection.RuleID)
		}
	}
	for _, limit := range surface.AuthorityLimits {
		if limit == "connection-behaviour-is-not-derived-from-an-effect-rule" {
			return
		}
	}
	t.Fatalf("authorityLimits does not state the not-derived rule: %v", surface.AuthorityLimits)
}

// TestIntegrationSurfaceStatesWhatItCannotPlace pins that a dangling rule is
// reported rather than dropped: a rule nobody can run must not look absent.
func TestIntegrationSurfaceStatesWhatItCannotPlace(t *testing.T) {
	surface := DeriveIntegrationSurface(integrationWorld(), "")

	// The ghost rule has two independent gaps: its trigger does not exist, and
	// the Data it declares an effect on does not exist either. Both are
	// reported, so a reader is not left thinking fixing the trigger would make
	// the rule runnable.
	ghostReasons := map[string]bool{}
	for _, gap := range surface.UnattributedRules {
		if gap.Subject == "sales.order.ghost" {
			ghostReasons[gap.Reason] = true
		}
	}
	if !ghostReasons["unknown-trigger"] {
		t.Fatalf("unattributedRules=%+v, want the ghost trigger", surface.UnattributedRules)
	}
	if !ghostReasons["unknown-effect-data"] {
		t.Fatalf("unattributedRules=%+v, want unknown-effect-data for sales.nowhere", surface.UnattributedRules)
	}
	if surface.UnattributedRules[0].Subject != "sales.order.ghost" ||
		surface.UnattributedRules[0].Reason != "unknown-trigger" {
		t.Fatalf("unattributed rule=%+v", surface.UnattributedRules[0])
	}

	// The rule whose delegated capability is missing is projected but carries
	// the gap, so its trigger is still visible.
	var audit *IntegrationConnection
	for i := range surface.Connections {
		if surface.Connections[i].RuleID == "sales.order.audit" {
			audit = &surface.Connections[i]
		}
	}
	if audit == nil {
		t.Fatalf("the rule with the missing delegate was dropped: %+v", surface.Connections)
	}
	// The rule has two independent gaps: the capability it delegates to does
	// not exist, and the Data it declares an effect on does not exist either.
	// Both are reported, because fixing one does not make the other go away.
	auditReasons := map[string]bool{}
	for _, gap := range audit.Unresolved {
		auditReasons[gap.Reason] = true
	}
	if !auditReasons["unknown-via-capability"] {
		t.Fatalf("unresolved=%+v, want unknown-via-capability", audit.Unresolved)
	}
	if !auditReasons["unknown-effect-data"] {
		t.Fatalf("unresolved=%+v, want unknown-effect-data for sales.audit", audit.Unresolved)
	}
}

// TestIntegrationSurfaceApplicationFilterNarrowsByUsedNamespace pins the filter:
// it selects by the capabilities the application declares, and an unknown
// application answers nothing instead of falling back to everything.
//
// The fixture declares three rules: two trigger on a declared capability and one
// triggers on a capability nobody declares. The unfiltered view reports all three
// — a dangling rule is never dropped. The application-filtered view reports only
// the two that concern that application, because a rule whose trigger belongs to
// no declared capability belongs to no application's view either. EffectRules
// therefore follows the same filter as its parts, so
// connections + unattributedRules == effectRules holds in both views.
func TestIntegrationSurfaceApplicationFilterNarrowsByUsedNamespace(t *testing.T) {
	unfiltered := DeriveIntegrationSurface(integrationWorld(), "")
	if unfiltered.Declarations.EffectRules != 3 {
		t.Fatalf("unfiltered declarations=%+v; every rule must be reported when no filter narrows",
			unfiltered.Declarations)
	}
	if unfiltered.Declarations.UnattributedRules != 1 {
		t.Fatalf("unfiltered declarations=%+v; the dangling rule must be reported as unattributed",
			unfiltered.Declarations)
	}

	filtered := DeriveIntegrationSurface(integrationWorld(), "order_entry")
	if filtered.Declarations.EffectRules != 2 {
		t.Fatalf("filtered declarations=%+v; the application uses two of the three rules, "+
			"and EffectRules must follow the same filter as its parts",
			filtered.Declarations)
	}
	if filtered.Declarations.Connections+filtered.Declarations.UnattributedRules != filtered.Declarations.EffectRules {
		t.Fatalf("filtered declarations=%+v; the total must equal the sum of its parts",
			filtered.Declarations)
	}
	if len(filtered.Connections) == 0 {
		t.Fatal("the application uses the namespace, so its rules must be projected")
	}

	unknown := DeriveIntegrationSurface(integrationWorld(), "no_such_application")
	if len(unknown.Connections) != 0 {
		t.Fatalf("an unknown application projected %d connections; a filter that matches nothing must answer nothing", len(unknown.Connections))
	}
}

// TestIntegrationSurfaceIsDeterministic pins the ordering, so a consumer can
// pin the answer by digest.
func TestIntegrationSurfaceIsDeterministic(t *testing.T) {
	first := DeriveIntegrationSurface(integrationWorld(), "")
	second := DeriveIntegrationSurface(integrationWorld(), "")
	if len(first.Connections) != len(second.Connections) {
		t.Fatalf("connection counts differ: %d vs %d", len(first.Connections), len(second.Connections))
	}
	for i := range first.Connections {
		if first.Connections[i].RuleID != second.Connections[i].RuleID {
			t.Fatalf("order differs at %d: %q vs %q", i, first.Connections[i].RuleID, second.Connections[i].RuleID)
		}
	}
}

// TestIntegrationSurfaceReadsAnEmptyWorkspaceWithoutClaimingNothingExists pins
// the honest empty answer: the reference Workspace declares no effect rule, so
// the surface says so by counting what it read rather than by returning an
// empty list that reads like "this application connects to nothing".
func TestIntegrationSurfaceReadsAnEmptyWorkspaceWithoutClaimingNothingExists(t *testing.T) {
	surface, err := IntegrationSurfaceWorkspace(filepath.Join("..", "..", "reference", "workspace"), "")
	if err != nil {
		t.Fatalf("derive from the reference Workspace: %v", err)
	}
	if surface.WorldFingerprint == "" || surface.ModelRevision == "" {
		t.Fatalf("the reading is not identified: %+v", surface)
	}
	if surface.Declarations.EffectRules != 0 {
		t.Fatalf("the reference Workspace now declares effect rules: %+v", surface.Declarations)
	}
	if len(surface.Connections) != 0 {
		t.Fatalf("connections=%+v, want none", surface.Connections)
	}
}
