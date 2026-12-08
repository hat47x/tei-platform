package execution_test

import (
	"testing"

	"tei/internal/environment"
	"tei/internal/execution"
	"tei/internal/ir"
	"tei/internal/permission"
	"tei/internal/plugin"
)

// The unattended run carries no credential of its own: its authorization is
// the grants one environment declares, checked against what each capability
// declares it needs. These tests fix both sides of that comparison and the
// fail-closed direction — an environment that names no grant grants nothing,
// and a capability that declares nothing is refused rather than let through.

func grantWorld() ir.World {
	return ir.World{
		Plugins: []plugin.Definition{{
			ID: "sales_plugin",
			Provides: []plugin.Capability{{
				Kind:        plugin.CapabilityDatabaseProvider,
				ID:          "sales.submit",
				Permissions: []permission.Spec{{Kind: permission.KindFilesystem, Access: permission.AccessRead, Scope: "sales"}},
			}},
		}},
	}
}

// TestGrantsFromEnvironmentReadsTheDeclaredGrants is the happy path: the
// environment's grants come back as permission specs.
func TestGrantsFromEnvironmentReadsTheDeclaredGrants(t *testing.T) {
	world := grantWorld()
	world.Environments = []environment.Environment{{
		ID: "production",
		PermissionGrants: []environment.PermissionGrant{{
			CapabilityKind: "database-provider",
			CapabilityID:   "sales.submit",
			Permission:     permission.Spec{Kind: permission.KindFilesystem, Access: permission.AccessRead, Scope: "sales"},
		}},
	}}
	granted := execution.GrantsFromEnvironment(world, "production")
	if len(granted) != 1 {
		t.Fatalf("granted=%d", len(granted))
	}
	if granted[0].Scope != "sales" {
		t.Fatalf("scope=%q", granted[0].Scope)
	}
}

// TestGrantsFromEnvironmentOfAnUnknownNameIsEmpty keeps a mistyped environment
// name from granting anything: the answer is "no grants", which the run
// refuses, not an error that hides which name was wrong.
func TestGrantsFromEnvironmentOfAnUnknownNameIsEmpty(t *testing.T) {
	granted := execution.GrantsFromEnvironment(grantWorld(), "no_such_env")
	if len(granted) != 0 {
		t.Fatalf("an unknown environment granted %d permissions", len(granted))
	}
}

// TestRequirementsFromWorldReadsThePluginDeclarations is the requirement side:
// the plugin's declared permissions come back keyed by capability identity.
func TestRequirementsFromWorldReadsThePluginDeclarations(t *testing.T) {
	required := execution.RequirementsFromWorld(grantWorld())
	specs := required("sales.submit")
	if len(specs) != 1 || specs[0].Scope != "sales" {
		t.Fatalf("specs=%+v", specs)
	}
	if got := required("sales.unknown"); len(got) != 0 {
		t.Fatalf("an undeclared capability requires %v", got)
	}
}

// TestThePermissionHelpersAgreeWithTheCapabilityIdentity keeps the two maps
// aligned: a requirement the grants do not cover is missing, by the same
// permission comparison the authorizer uses.
func TestThePermissionHelpersAgreeWithTheCapabilityIdentity(t *testing.T) {
	world := grantWorld()
	world.Environments = []environment.Environment{{
		ID: "production",
		PermissionGrants: []environment.PermissionGrant{{
			CapabilityKind: "database-provider",
			CapabilityID:   "sales.submit",
			Permission:     permission.Spec{Kind: permission.KindFilesystem, Access: permission.AccessRead, Scope: "warehouse"},
		}},
	}}
	required := execution.RequirementsFromWorld(world)("sales.submit")
	granted := execution.GrantsFromEnvironment(world, "production")
	if missing := permission.Missing(granted, required); len(missing) == 0 {
		t.Fatal("a grant for a different scope covered the requirement")
	}
}
