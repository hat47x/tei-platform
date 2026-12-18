package management

import (
	"strings"
	"testing"

	"tei/internal/environment"
	"tei/internal/plugin"
)

// TestRoleTableDoesNotInventContractKinds pins the requirement that the
// management view of Language Plugin, Operator, Target Generator, UI extension,
// External integration and test/diagnostic tooling must not introduce a second
// Capability enum. Represented roles name only kinds plugin.CapabilityKinds
// already accepts, and the unrepresented ones say so.
func TestRoleTableDoesNotInventContractKinds(t *testing.T) {
	accepted := map[string]bool{}
	for _, kind := range plugin.CapabilityKinds {
		accepted[string(kind)] = true
	}
	roles := roleStatuses()
	if len(roles) == 0 {
		t.Fatalf("the role table must not be empty")
	}

	seen := map[string]bool{}
	for _, role := range roles {
		seen[role.Target] = true
		if role.Status == RoleRepresented {
			for _, kind := range role.CapabilityKinds {
				if !accepted[kind] {
					t.Fatalf("role %s claims kind %q, which plugin.CapabilityKinds does not accept", role.Target, kind)
				}
			}
		}
	}
	for _, target := range []string{
		"language-plugin", "operator", "data-provider", "target-generator",
		"ui-studio-extension", "external-integration", "test-diagnostic",
		"deployment-runtime",
	} {
		if !seen[target] {
			t.Errorf("the role table must name the management target %q", target)
		}
	}

	// A kind accepted by the contract must appear in the table, even if only as
	// "not in the management classification", so a new kind never silently
	// disappears.
	listed := map[string]bool{}
	for _, role := range roles {
		for _, kind := range role.CapabilityKinds {
			listed[kind] = true
		}
	}
	for kind := range accepted {
		if !listed[kind] {
			t.Errorf("kind %q is accepted by the contract but missing from the role table", kind)
		}
	}
}

func TestRoleTableKeepsUnrepresentedTargetsOut(t *testing.T) {
	for _, role := range roleStatuses() {
		switch role.Target {
		case "language-plugin", "operator", "test-diagnostic":
			if role.Status != RoleNotAdopted {
				t.Fatalf("%s must be %s, got %s", role.Target, RoleNotAdopted, role.Status)
			}
			if len(role.CapabilityKinds) != 0 {
				t.Fatalf("%s must not name a kind: %+v", role.Target, role.CapabilityKinds)
			}
		case "target-generator":
			if role.Status != RoleBuildInput {
				t.Fatalf("%s must be %s, got %s", role.Target, RoleBuildInput, role.Status)
			}
		}
	}
}

// TestUnadoptedRolesNameWhereTheChoiceActuallyHappens keeps the report from
// reading as "TEI cannot do this" (P0-3, #951).
//
// Language and Operator ARE supported; each is selected by its own mechanism
// outside this contract. A row that only says "role-contract-not-adopted"
// invites a reader to stop looking, which is the misreading this record itself
// made before checking the imports. The note must name the mechanism, and the
// status must stay unadopted: naming a mechanism is not adopting a contract.
func TestUnadoptedRolesNameWhereTheChoiceActuallyHappens(t *testing.T) {
	// The mechanism each target actually uses, written out independently of the
	// note text so a reworded note cannot silently drop the pointer.
	mechanism := map[string]string{
		"language-plugin": "resolveAuthoringLanguages",
		"operator":        "ResolveImplementations",
	}
	byTarget := map[string]RoleStatus{}
	for _, role := range roleStatuses() {
		byTarget[role.Target] = role
	}
	for target, want := range mechanism {
		role, ok := byTarget[target]
		if !ok {
			t.Fatalf("the role table lost %s", target)
		}
		if role.Status != RoleNotAdopted {
			t.Errorf("%s status=%q; naming a mechanism must not adopt the contract", target, role.Status)
		}
		if len(role.CapabilityKinds) != 0 {
			t.Errorf("%s must still name no capability kind: %+v", target, role.CapabilityKinds)
		}
		if !strings.Contains(role.Note, want) {
			t.Errorf("%s note must name the selecting mechanism %q so a reader does not conclude it is unsupported: %s",
				target, want, role.Note)
		}
	}

	// The target generator differs from those two: it is a build-input axis, and
	// its executable pin IS already looked up from this Lock — but the connection
	// lives in the CLI layer, not in internal/targetgen. The note must carry all
	// three halves, so the axis is not read as a plugin row, not read as
	// disconnected, and not read as connected inside the generator package.
	generator, ok := byTarget["target-generator"]
	if !ok {
		t.Fatal("the role table lost target-generator")
	}
	if generator.Status != RoleBuildInput {
		t.Errorf("target-generator status=%q want %s", generator.Status, RoleBuildInput)
	}
	for _, want := range []string{"targetgen.Resolve", "generationInputs", "cli_target_shared_lock"} {
		if !strings.Contains(generator.Note, want) {
			t.Errorf("target-generator note must name %q (its mechanism, its pin, and the layer that reads it): %s",
				want, generator.Note)
		}
	}
}

func TestReportCarriesRoleTableAndAuthorityLimits(t *testing.T) {
	env := environment.Environment{ID: cid(t, "development")}
	report, err := Derive(Input{World: world(nil, env), Environment: env.ID})
	if err != nil {
		t.Fatalf("Derive: %v", err)
	}
	if len(report.Roles) == 0 {
		t.Fatalf("the report must carry the role table")
	}
	if len(report.AuthorityLimits) == 0 {
		t.Fatalf("the report must name what it does not guarantee")
	}
	found := false
	for _, limit := range report.AuthorityLimits {
		if limit == "" {
			continue
		}
		if containsWord(limit, "no permission") || containsWord(limit, "grants no permission") {
			found = true
		}
	}
	if !found {
		// The limit list must state that diagnosis grants no permission.
		for _, limit := range report.AuthorityLimits {
			t.Logf("authority limit: %s", limit)
		}
		t.Fatalf("the report must state that diagnosis grants no permission")
	}
}

func containsWord(haystack, needle string) bool {
	return len(haystack) >= len(needle) && (haystack == needle ||
		indexOf(haystack, needle) >= 0)
}

func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}
