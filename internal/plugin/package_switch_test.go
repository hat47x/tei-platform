package plugin_test

import (
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/environment"
	"tei/internal/permission"
	"tei/internal/plugin"
)

// switchPair materializes and verifies two packages under the same plugin id so
// a switch comparison has two trustworthy byte sequences to compare. The
// versions differ, and the second takes the capability/permission tweak the
// caller supplies.
func switchPair(t *testing.T, mutate func(*plugin.Definition)) (plugin.PackageVerification, plugin.PackageVerification) {
	t.Helper()
	current := artifactFreePackageSource()
	current.Version = "1.0.0"
	target := artifactFreePackageSource()
	target.Version = "1.1.0"
	if mutate != nil {
		mutate(&target)
	}
	return mustVerifyDefinition(t, current), mustVerifyDefinition(t, target)
}

func switchBlockerCodes(s plugin.PackageSwitch) []string {
	codes := make([]string, 0, len(s.Findings))
	for _, f := range s.Findings {
		if f.Blocking {
			codes = append(codes, f.Code)
		}
	}
	return codes
}

func hasSwitchFinding(s plugin.PackageSwitch, code string) bool {
	for _, f := range s.Findings {
		if f.Code == code {
			return true
		}
	}
	return false
}

func switchEnv(t *testing.T, id string, selected ...string) environment.Environment {
	t.Helper()
	env := environment.Environment{ID: core.MustCanonicalID(id)}
	for _, name := range selected {
		env.Plugins = append(env.Plugins, environment.ExtensionRequirement{
			ID:              core.MustCanonicalID(name),
			CompatibleMajor: 1,
		})
	}
	return env
}

// A newer version that keeps the same identity, capabilities and permissions is
// switchable, and the restart requirement is still reported because an in-process
// plugin is never live without one.
func TestPackageSwitchAcceptsCompatibleUpgrade(t *testing.T) {
	current, target := switchPair(t, nil)
	env := switchEnv(t, "development", "tei.runtime.reference")
	got := plugin.CheckPackageSwitch(current, target, plugin.Catalog{}, env)
	if !got.Switchable {
		t.Fatalf("compatible upgrade refused: %v", switchBlockerCodes(got))
	}
	if !hasSwitchFinding(got, plugin.SwitchRestartRequired) {
		t.Fatalf("a builtin plugin switch must report the restart requirement: %+v", got.Findings)
	}
	if len(got.CapabilitiesLost) != 0 || len(got.PermissionsAdded) != 0 {
		t.Fatalf("unexpected diffs: lost=%v added=%v", got.CapabilitiesLost, got.PermissionsAdded)
	}
	if got.Current != "tei.runtime.reference@1.0.0" || got.Target != "tei.runtime.reference@1.1.0" {
		t.Fatalf("identities = %q -> %q", got.Current, got.Target)
	}
	if len(got.NotEstablished) == 0 || len(got.NotChecked) == 0 {
		t.Fatalf("a clean comparison must still name what it did not check: %+v", got)
	}
}

// Identical bytes are not a switch.
func TestPackageSwitchRefusesIdenticalBytes(t *testing.T) {
	current, _ := switchPair(t, nil)
	env := switchEnv(t, "development", "tei.runtime.reference")
	got := plugin.CheckPackageSwitch(current, current, plugin.Catalog{}, env)
	if got.Switchable || !hasSwitchFinding(got, plugin.SwitchSameBytes) {
		t.Fatalf("identical bytes: %+v", got.Findings)
	}
}

// Different plugin ids are not a version switch.
func TestPackageSwitchRefusesDifferentIdentity(t *testing.T) {
	current, _ := switchPair(t, nil)
	other := artifactFreePackageSource()
	other.ID = core.MustCanonicalID("tei.runtime.other")
	target := mustVerifyDefinition(t, other)
	env := switchEnv(t, "development", "tei.runtime.reference", "tei.runtime.other")
	got := plugin.CheckPackageSwitch(current, target, plugin.Catalog{}, env)
	if got.Switchable || !hasSwitchFinding(got, plugin.SwitchIdentityChanged) {
		t.Fatalf("different identity: %+v", got.Findings)
	}
}

// A target that drops a capability is blocking: a caller of that capability
// would stop resolving.
func TestPackageSwitchRefusesLostCapability(t *testing.T) {
	current, target := switchPair(t, func(d *plugin.Definition) {
		d.Provides = []plugin.Capability{{
			Kind: plugin.CapabilityObservationProvider,
			ID:   core.MustCanonicalID("runtime.reference.observer"),
		}}
	})
	env := switchEnv(t, "development", "tei.runtime.reference")
	got := plugin.CheckPackageSwitch(current, target, plugin.Catalog{}, env)
	if got.Switchable {
		t.Fatal("losing a capability must block the switch")
	}
	if !hasSwitchFinding(got, plugin.SwitchCapabilityLost) {
		t.Fatalf("want %s, got %+v", plugin.SwitchCapabilityLost, got.Findings)
	}
	if len(got.CapabilitiesLost) != 1 {
		t.Fatalf("capabilitiesLost = %v", got.CapabilitiesLost)
	}
	// What the target adds is what a rollback would remove again.
	if len(got.Rollback.CapabilitiesLostOnRollback) != 1 {
		t.Fatalf("rollbackCapabilitiesLost = %v", got.Rollback.CapabilitiesLostOnRollback)
	}
}

// A target that newly requires a permission is reported but not blocking on its
// own: the adoption check decides whether the environment actually grants it.
func TestPackageSwitchReportsAddedPermission(t *testing.T) {
	current, target := switchPair(t, func(d *plugin.Definition) {
		d.Provides[0].Permissions = []permission.Spec{{
			Kind:   permission.KindFilesystem,
			Access: permission.AccessRead,
			Scope:  "/var/tei",
		}}
	})
	env := switchEnv(t, "development", "tei.runtime.reference")
	got := plugin.CheckPackageSwitch(current, target, plugin.Catalog{}, env)
	// The environment grants nothing, so the adoption check blocks the target.
	if got.Switchable {
		t.Fatal("a target whose permission is not granted must not be switchable")
	}
	if !hasSwitchFinding(got, plugin.SwitchPermissionAdded) {
		t.Fatalf("want %s, got %+v", plugin.SwitchPermissionAdded, got.Findings)
	}
	if len(got.PermissionsAdded) != 1 {
		t.Fatalf("permissionsAdded = %v", got.PermissionsAdded)
	}
	if !hasSwitchFinding(got, plugin.SwitchTargetNotAdoptable) {
		t.Fatalf("want %s beside the permission diff, got %+v", plugin.SwitchTargetNotAdoptable, got.Findings)
	}

	// Granting it makes the target adoptable while the permission diff stays a
	// reported, non-blocking fact.
	env.PermissionGrants = []permission.Grant{{
		CapabilityKind: string(target.Definition.Provides[0].Kind),
		CapabilityID:   target.Definition.Provides[0].ID,
		Permission:     target.Definition.Provides[0].Permissions[0],
	}}
	granted := plugin.CheckPackageSwitch(current, target, plugin.Catalog{}, env)
	if !granted.Switchable {
		t.Fatalf("granted target still refused: %v", switchBlockerCodes(granted))
	}
	if !hasSwitchFinding(granted, plugin.SwitchPermissionAdded) {
		t.Fatalf("the permission diff must stay reported: %+v", granted.Findings)
	}
}

// A target that failed its byte verification is never compared on the strength
// of its decoded definition.
func TestPackageSwitchRefusesUnverifiedTarget(t *testing.T) {
	current, target := switchPair(t, nil)
	target.Verified = false
	env := switchEnv(t, "development", "tei.runtime.reference")
	got := plugin.CheckPackageSwitch(current, target, plugin.Catalog{}, env)
	if got.Switchable || !hasSwitchFinding(got, plugin.SwitchTargetRefused) {
		t.Fatalf("unverified target: %+v", got.Findings)
	}
}

// A downgrade is named as a fact, not silently treated as an upgrade.
func TestPackageSwitchNamesDowngrade(t *testing.T) {
	current, target := switchPair(t, nil)
	// Swap so the "target" is the older version.
	env := switchEnv(t, "development", "tei.runtime.reference")
	got := plugin.CheckPackageSwitch(target, current, plugin.Catalog{}, env)
	if !hasSwitchFinding(got, plugin.SwitchDowngrade) {
		t.Fatalf("want %s, got %+v", plugin.SwitchDowngrade, got.Findings)
	}
}

// The comparison mutates neither verification nor catalog, and the same inputs
// yield the same answer.
func TestPackageSwitchIsDeterministicAndDoesNotMutateInputs(t *testing.T) {
	current, target := switchPair(t, nil)
	existing := plugin.Definition{
		ID:      core.MustCanonicalID("tei.runtime.existing"),
		Version: "1.0.0",
		Runtime: plugin.Runtime{Kind: plugin.RuntimeBuiltin},
	}
	catalog := plugin.Catalog{Plugins: []plugin.Definition{existing}}
	env := switchEnv(t, "development", "tei.runtime.reference", "tei.runtime.existing")

	first := plugin.CheckPackageSwitch(current, target, catalog, env)
	second := plugin.CheckPackageSwitch(current, target, catalog, env)
	if len(catalog.Plugins) != 1 {
		t.Fatalf("catalog grew to %d entries", len(catalog.Plugins))
	}
	if strings.Join(switchBlockerCodes(first), ",") != strings.Join(switchBlockerCodes(second), ",") {
		t.Fatalf("unstable blockers: %v vs %v", switchBlockerCodes(first), switchBlockerCodes(second))
	}
	if current.Definition == nil || target.Definition == nil {
		t.Fatal("the verifications lost their definitions")
	}
}

// Every finding code must be reachable and the vocabulary must stay closed.
func TestEverySwitchFindingHasAProducer(t *testing.T) {
	current, target := switchPair(t, nil)
	env := switchEnv(t, "development", "tei.runtime.reference")

	lost := target
	lost.Definition = &plugin.Definition{}
	*lost.Definition = *target.Definition
	lost.Definition.Provides = nil

	unverified := target
	unverified.Verified = false

	other := artifactFreePackageSource()
	other.ID = core.MustCanonicalID("tei.runtime.other")
	otherVerified := mustVerifyDefinition(t, other)

	withPermission := artifactFreePackageSource()
	withPermission.Version = "1.1.0"
	withPermission.Provides[0].Permissions = []permission.Spec{{
		Kind:   permission.KindFilesystem,
		Access: permission.AccessRead,
		Scope:  "/var/tei",
	}}
	permissionVerified := mustVerifyDefinition(t, withPermission)

	withDependency := artifactFreePackageSource()
	withDependency.Version = "1.1.0"
	withDependency.Requires = []plugin.Requirement{{
		Plugin:          core.MustCanonicalID("tei.runtime.seed"),
		CompatibleMajor: 1,
	}}
	dependencyVerified := mustVerifyDefinition(t, withDependency)

	produced := map[string]bool{}
	record := func(s plugin.PackageSwitch) {
		for _, f := range s.Findings {
			produced[f.Code] = true
		}
	}
	record(plugin.CheckPackageSwitch(current, target, plugin.Catalog{}, env))
	record(plugin.CheckPackageSwitch(current, current, plugin.Catalog{}, env))
	record(plugin.CheckPackageSwitch(current, otherVerified, plugin.Catalog{},
		switchEnv(t, "development", "tei.runtime.reference", "tei.runtime.other")))
	record(plugin.CheckPackageSwitch(current, unverified, plugin.Catalog{}, env))
	record(plugin.CheckPackageSwitch(unverified, target, plugin.Catalog{}, env))
	record(plugin.CheckPackageSwitch(current, lost, plugin.Catalog{}, env))
	record(plugin.CheckPackageSwitch(current, permissionVerified, plugin.Catalog{}, env))
	record(plugin.CheckPackageSwitch(current, dependencyVerified, plugin.Catalog{}, env))
	record(plugin.CheckPackageSwitch(target, current, plugin.Catalog{}, env))

	var missing []string
	for _, code := range plugin.SwitchFindings {
		if !produced[code] {
			missing = append(missing, code)
		}
	}
	if len(missing) != 0 {
		t.Fatalf("switch finding codes with no producer: %v", missing)
	}
}

func TestSwitchVocabularyIsStable(t *testing.T) {
	seen := map[string]bool{}
	for _, code := range plugin.SwitchFindings {
		if seen[code] {
			t.Fatalf("duplicate switch code %q", code)
		}
		seen[code] = true
		if !strings.HasPrefix(code, "SWITCH_") {
			t.Fatalf("switch code %q does not carry the SWITCH_ prefix", code)
		}
	}
	if plugin.PackageSwitchSchemaVersion != "tei.plugin-package.switch/v0" {
		t.Fatalf("PackageSwitchSchemaVersion = %q; changing it changes the external contract", plugin.PackageSwitchSchemaVersion)
	}
	want := []string{
		"SWITCH_TARGET_REFUSED",
		"SWITCH_CURRENT_REFUSED",
		"SWITCH_IDENTITY_CHANGED",
		"SWITCH_SAME_BYTES",
		"SWITCH_TARGET_NOT_ADOPTABLE",
		"SWITCH_CAPABILITY_LOST",
		"SWITCH_PERMISSION_ADDED",
		"SWITCH_DEPENDENCY_CHANGED",
		"SWITCH_PROVIDER_CHANGED",
		"SWITCH_RESTART_REQUIRED",
		"SWITCH_REGENERATION_REQUIRED",
		"SWITCH_DOWNGRADE",
	}
	if strings.Join(plugin.SwitchFindings, ",") != strings.Join(want, ",") {
		t.Fatalf("SwitchFindings = %v, want %v", plugin.SwitchFindings, want)
	}
}
