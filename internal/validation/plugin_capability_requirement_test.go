package validation_test

import (
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/ir"
	"tei/internal/plugin"
	"tei/internal/validation"
)

// capabilityRequirementWorld returns a reference Workspace whose first plugin
// requires a capability, so a caller can vary the requirement and read the
// diagnostics.
func capabilityRequirementWorld(requirement plugin.CapabilityRequirement) ir.World {
	w := referenceWorld()
	w.Plugins[0].RequiresCapabilities = []plugin.CapabilityRequirement{requirement}
	return w
}

func hasDiagnostic(t *testing.T, w ir.World, code string) bool {
	t.Helper()
	for _, d := range validation.Validate(w) {
		if d.Code == code && d.Severity == validation.Error {
			return true
		}
	}
	return false
}

// A capability requirement whose kind the host does not model cannot be filled,
// and the diagnostic names the accepted kinds.
func TestWorldRejectsCapabilityRequirementWithUnknownKind(t *testing.T) {
	w := capabilityRequirementWorld(plugin.CapabilityRequirement{
		Kind: plugin.CapabilityKind("no-such-kind"),
		ID:   core.MustCanonicalID("capability.any"),
	})
	if !hasDiagnostic(t, w, "INVALID_PLUGIN_CAPABILITY_REQUIREMENT_KIND") {
		t.Fatal("an unknown capability kind must be refused")
	}
}

// A capability requirement with a malformed id cannot name a need.
func TestWorldRejectsCapabilityRequirementWithInvalidID(t *testing.T) {
	w := capabilityRequirementWorld(plugin.CapabilityRequirement{
		Kind: plugin.CapabilityDatabaseProvider,
		ID:   core.CanonicalID("Not An Id"),
	})
	if !hasDiagnostic(t, w, "INVALID_PLUGIN_CAPABILITY_REQUIREMENT_ID") {
		t.Fatal("an invalid capability id must be refused")
	}
}

// A well-formed capability requirement is accepted, and an optional one is too:
// the flag changes what the resolver does, not what the parser reads.
func TestWorldAcceptsWellFormedCapabilityRequirements(t *testing.T) {
	w := referenceWorld()
	w.Plugins[0].RequiresCapabilities = []plugin.CapabilityRequirement{
		{
			Kind: plugin.CapabilityDatabaseProvider,
			ID:   core.MustCanonicalID("capability.any"),
		},
		{
			Kind:     plugin.CapabilityObservationProvider,
			ID:       core.MustCanonicalID("capability.optional"),
			Optional: true,
		},
	}
	for _, d := range validation.Validate(w) {
		if strings.HasPrefix(d.Code, "INVALID_PLUGIN_CAPABILITY_REQUIREMENT") {
			t.Fatalf("well-formed requirements were refused: %s %s", d.Code, d.Message)
		}
	}
}

// An optional capability requirement with a malformed id is still a declaration
// defect: the resolver's tolerance is about the environment, not about the
// author's spelling.
func TestWorldRejectsOptionalCapabilityRequirementWithInvalidID(t *testing.T) {
	w := capabilityRequirementWorld(plugin.CapabilityRequirement{
		Kind:     plugin.CapabilityDatabaseProvider,
		ID:       core.CanonicalID("Not An Id"),
		Optional: true,
	})
	if !hasDiagnostic(t, w, "INVALID_PLUGIN_CAPABILITY_REQUIREMENT_ID") {
		t.Fatal("an invalid id on an optional requirement must still be refused")
	}
}
