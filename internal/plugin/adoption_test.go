package plugin_test

import (
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/deployment"
	"tei/internal/environment"
	"tei/internal/permission"
	"tei/internal/plugin"
)

// adoptionFixture builds a verified package plus the environment and catalog it
// is checked against. The package is materialized and verified through the real
// path, so the adoption check never starts from a hand-built verification
// result.
func adoptionFixture(t *testing.T) (plugin.PackageVerification, plugin.Definition) {
	t.Helper()
	source := artifactFreePackageSource()
	plan := pluginPackagePlan(source)
	raw, err := plugin.MaterializePluginPackage(source, plan)
	if err != nil {
		t.Fatalf("materialize package: %v", err)
	}
	verification := plugin.VerifyPluginPackage(plugin.PackageVerifyInput{Bytes: raw})
	if !verification.Verified {
		t.Fatalf("fixture package refused: %+v", verification.Findings)
	}
	return verification, source
}

func adoptionEnv(t *testing.T, id string, selected ...string) environment.Environment {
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

func adoptionBlockerCodes(a plugin.PackageAdoption) []string {
	codes := make([]string, 0, len(a.Blockers))
	for _, b := range a.Blockers {
		codes = append(codes, b.Code)
	}
	return codes
}

func hasAdoptionBlocker(a plugin.PackageAdoption, code string) bool {
	for _, b := range a.Blockers {
		if b.Code == code {
			return true
		}
	}
	return false
}

// A package the environment selects, whose dependencies resolve and whose
// permissions are already granted, is adoptable as declared.
func TestPackageAdoptionAcceptsSelectedResolvablePackage(t *testing.T) {
	verification, source := adoptionFixture(t)
	env := adoptionEnv(t, "development", string(source.ID))
	adoption := plugin.CheckPackageAdoption(verification, plugin.Catalog{}, env)
	if !adoption.Adoptable {
		t.Fatalf("package refused: %s", strings.Join(adoptionBlockerCodes(adoption), ","))
	}
	if adoption.Selection.Selected != true || adoption.Selection.MajorCompatible != true {
		t.Fatalf("selection = %+v", adoption.Selection)
	}
	if adoption.Plugin != string(source.ID) || adoption.Version != source.Version {
		t.Fatalf("identity = %s@%s", adoption.Plugin, adoption.Version)
	}
	if len(adoption.ResolvedPlugins) != 1 {
		t.Fatalf("resolvedPlugins = %+v, want the package the resolver selected", adoption.ResolvedPlugins)
	}
	if len(adoption.NotChecked) == 0 || len(adoption.NotEstablished) == 0 {
		t.Fatalf("a clean report must still name what it did not check: %+v", adoption)
	}
}

// An environment that does not name the package id cannot adopt it: adding the
// bytes alone changes nothing.
func TestPackageAdoptionRefusesUnselectedPackage(t *testing.T) {
	verification, _ := adoptionFixture(t)
	env := adoptionEnv(t, "development")
	adoption := plugin.CheckPackageAdoption(verification, plugin.Catalog{}, env)
	if adoption.Adoptable || !hasAdoptionBlocker(adoption, plugin.AdoptionEnvironmentNotSelecting) {
		t.Fatalf("unselected package: %+v", adoption.Blockers)
	}
}

// A selection that demands another major is a version incompatibility, reported
// as such rather than as a missing plugin.
func TestPackageAdoptionRefusesIncompatibleMajor(t *testing.T) {
	verification, source := adoptionFixture(t)
	env := environment.Environment{ID: core.MustCanonicalID("production")}
	env.Plugins = []environment.ExtensionRequirement{{ID: source.ID, CompatibleMajor: 2}}
	adoption := plugin.CheckPackageAdoption(verification, plugin.Catalog{}, env)
	if adoption.Adoptable || !hasAdoptionBlocker(adoption, plugin.AdoptionMajorIncompatible) {
		t.Fatalf("incompatible major: %+v", adoption.Blockers)
	}
	if adoption.Selection.RequiredMajor != 2 || adoption.Selection.PackageMajor != 1 {
		t.Fatalf("selection = %+v", adoption.Selection)
	}
}

// A package whose dependency has no compatible candidate keeps the resolver's
// own code beside the adoption code, so the two vocabularies stay separate.
func TestPackageAdoptionKeepsResolverCodeForUnresolvedDependency(t *testing.T) {
	source := artifactFreePackageSource()
	source.Requires = []plugin.Requirement{{Plugin: core.MustCanonicalID("tei.runtime.absent"), CompatibleMajor: 1}}
	plan := pluginPackagePlan(source)
	raw, err := plugin.MaterializePluginPackage(source, plan)
	if err != nil {
		t.Fatalf("materialize: %v", err)
	}
	verification := plugin.VerifyPluginPackage(plugin.PackageVerifyInput{Bytes: raw})
	if !verification.Verified {
		t.Fatalf("package refused: %+v", verification.Findings)
	}
	env := adoptionEnv(t, "development", string(source.ID))
	adoption := plugin.CheckPackageAdoption(verification, plugin.Catalog{}, env)
	if adoption.Adoptable {
		t.Fatal("a package with an unsatisfiable dependency must not be adoptable")
	}
	found := false
	for _, b := range adoption.Blockers {
		if b.ResolverCode == plugin.DiagnosticNoCompatiblePlugin {
			found = true
		}
	}
	if !found {
		t.Fatalf("resolver code must ride beside the adoption code: %+v", adoption.Blockers)
	}
}

// A catalog that already carries this exact identity does not silently win:
// adding the package again would make resolution ambiguous, so the check reports
// the collision and leaves the choice to the caller.
func TestPackageAdoptionRefusesAlreadyDeclaredIdentity(t *testing.T) {
	verification, source := adoptionFixture(t)
	env := adoptionEnv(t, "development", string(source.ID))

	// Same identity, same definition: the package adds nothing.
	same := *verification.Definition
	sameDef := plugin.CheckPackageAdoption(verification,
		plugin.Catalog{Plugins: []plugin.Definition{same}}, env)
	if sameDef.Adoptable || !hasAdoptionBlocker(sameDef, plugin.AdoptionPackageAlreadyDeclared) {
		t.Fatalf("same definition already declared: %+v", sameDef.Blockers)
	}

	// Same identity, different definition: the check never picks a winner.
	different := same
	different.Provides = nil
	differentDef := plugin.CheckPackageAdoption(verification,
		plugin.Catalog{Plugins: []plugin.Definition{different}}, env)
	if differentDef.Adoptable || !hasAdoptionBlocker(differentDef, plugin.AdoptionPackageAlreadyDeclared) {
		t.Fatalf("different definition already declared: %+v", differentDef.Blockers)
	}
	// The collision answer contains nothing derived from resolution, because it
	// returns before resolution runs.
	if len(differentDef.ResolvedPlugins) != 0 {
		t.Fatalf("resolved plugins reported for a refused identity: %+v", differentDef.ResolvedPlugins)
	}
}

// A permission the environment does not grant blocks adoption, and the missing
// permission is named per capability rather than as a generic refusal.
func TestPackageAdoptionRefusesMissingPermission(t *testing.T) {
	source := artifactFreePackageSource()
	source.Provides[0].Permissions = []permission.Spec{{
		Kind:   permission.KindFilesystem,
		Access: permission.AccessRead,
		Scope:  "/var/tei",
	}}
	plan := pluginPackagePlan(source)
	raw, err := plugin.MaterializePluginPackage(source, plan)
	if err != nil {
		t.Fatalf("materialize: %v", err)
	}
	verification := plugin.VerifyPluginPackage(plugin.PackageVerifyInput{Bytes: raw})
	if !verification.Verified {
		t.Fatalf("package refused: %+v", verification.Findings)
	}
	env := adoptionEnv(t, "development", string(source.ID))

	denied := plugin.CheckPackageAdoption(verification, plugin.Catalog{}, env)
	if denied.Adoptable || !hasAdoptionBlocker(denied, plugin.AdoptionPermissionMissing) {
		t.Fatalf("ungranted permission: %+v", denied.Blockers)
	}
	if len(denied.Permissions) != 1 || denied.Permissions[0].Granted {
		t.Fatalf("permissions = %+v", denied.Permissions)
	}

	// Granting exactly that permission flips the answer.
	env.PermissionGrants = []permission.Grant{{
		CapabilityKind: string(source.Provides[0].Kind),
		CapabilityID:   source.Provides[0].ID,
		Permission:     source.Provides[0].Permissions[0],
	}}
	granted := plugin.CheckPackageAdoption(verification, plugin.Catalog{}, env)
	if !granted.Adoptable {
		t.Fatalf("granted permission still refused: %+v", granted.Blockers)
	}
	if len(granted.Permissions) != 1 || !granted.Permissions[0].Granted {
		t.Fatalf("permissions = %+v", granted.Permissions)
	}
}

// A package that failed its own byte verification is never adopted on the
// strength of its decoded definition.
func TestPackageAdoptionRefusesUnverifiedPackage(t *testing.T) {
	verification, source := adoptionFixture(t)
	verification.Verified = false
	env := adoptionEnv(t, "development", string(source.ID))
	adoption := plugin.CheckPackageAdoption(verification, plugin.Catalog{}, env)
	if adoption.Adoptable || !hasAdoptionBlocker(adoption, plugin.AdoptionPackageRefused) {
		t.Fatalf("unverified package: %+v", adoption.Blockers)
	}
	if len(adoption.Blockers) != 1 {
		t.Fatalf("nothing may be derived from refused bytes: %+v", adoption.Blockers)
	}
}

// Adoption never mutates the catalog it is given, and the same inputs yield the
// same answer.
func TestPackageAdoptionIsDeterministicAndDoesNotMutateTheCatalog(t *testing.T) {
	verification, source := adoptionFixture(t)
	existing := plugin.Definition{
		ID:      core.MustCanonicalID("tei.runtime.existing"),
		Version: "1.0.0",
		Runtime: plugin.Runtime{Kind: plugin.RuntimeBuiltin},
	}
	catalog := plugin.Catalog{Plugins: []plugin.Definition{existing}}
	before := len(catalog.Plugins)
	env := adoptionEnv(t, "development", string(source.ID), "tei.runtime.existing")

	first := plugin.CheckPackageAdoption(verification, catalog, env)
	second := plugin.CheckPackageAdoption(verification, catalog, env)
	if len(catalog.Plugins) != before {
		t.Fatalf("catalog grew from %d to %d entries", before, len(catalog.Plugins))
	}
	if strings.Join(adoptionBlockerCodes(first), ",") != strings.Join(adoptionBlockerCodes(second), ",") {
		t.Fatalf("unstable blockers: %v vs %v", adoptionBlockerCodes(first), adoptionBlockerCodes(second))
	}
}

// Every blocker code must be reachable; a published vocabulary with no producer
// is a contract nobody can test.
func TestEveryAdoptionBlockerHasAProducer(t *testing.T) {
	verification, source := adoptionFixture(t)

	unverified := verification
	unverified.Verified = false

	missingRuntime := verification
	invalidRuntime := plugin.RuntimeKind("not-a-runtime")
	def := *missingRuntime.Definition
	def.Runtime.Kind = invalidRuntime
	missingRuntime.Definition = &def

	produced := map[string]bool{}
	record := func(a plugin.PackageAdoption) {
		for _, b := range a.Blockers {
			produced[b.Code] = true
		}
	}
	record(plugin.CheckPackageAdoption(verification, plugin.Catalog{}, adoptionEnv(t, "development")))
	// The same identity already in the catalog is a distinct blocker.
	already := *verification.Definition
	record(plugin.CheckPackageAdoption(verification,
		plugin.Catalog{Plugins: []plugin.Definition{already}},
		adoptionEnv(t, "development", string(source.ID))))
	record(plugin.CheckPackageAdoption(unverified, plugin.Catalog{}, adoptionEnv(t, "development", string(source.ID))))

	otherMajor := environment.Environment{ID: core.MustCanonicalID("production")}
	otherMajor.Plugins = []environment.ExtensionRequirement{{ID: source.ID, CompatibleMajor: 3}}
	record(plugin.CheckPackageAdoption(verification, plugin.Catalog{}, otherMajor))

	record(plugin.CheckPackageAdoption(missingRuntime, plugin.Catalog{}, adoptionEnv(t, "development", string(source.ID))))

	cyclic := plugin.Definition{
		ID:      core.MustCanonicalID("tei.runtime.cyclic"),
		Version: "1.0.0",
		Runtime: plugin.Runtime{Kind: plugin.RuntimeBuiltin},
		Requires: []plugin.Requirement{
			{Plugin: core.MustCanonicalID("tei.runtime.cyclic"), CompatibleMajor: 1},
		},
	}
	cyclicPlan := pluginPackagePlan(cyclic)
	cyclicRaw, err := plugin.MaterializePluginPackage(cyclic, cyclicPlan)
	if err != nil {
		t.Fatalf("materialize cyclic: %v", err)
	}
	cyclicVerification := plugin.VerifyPluginPackage(plugin.PackageVerifyInput{Bytes: cyclicRaw})
	if !cyclicVerification.Verified {
		t.Fatalf("cyclic package refused by verification: %+v", cyclicVerification.Findings)
	}
	record(plugin.CheckPackageAdoption(cyclicVerification, plugin.Catalog{}, adoptionEnv(t, "development", "tei.runtime.cyclic")))

	// A transitive requirement that demands a major another resolution already
	// fixed: the package needs tei.runtime.shared at major 2 while the
	// environment's other selection already pinned it at major 1.
	sharedA := plugin.Definition{
		ID:      core.MustCanonicalID("tei.runtime.shared"),
		Version: "1.0.0",
		Runtime: plugin.Runtime{Kind: plugin.RuntimeBuiltin},
	}
	sharedB := plugin.Definition{
		ID:      core.MustCanonicalID("tei.runtime.shared"),
		Version: "2.0.0",
		Runtime: plugin.Runtime{Kind: plugin.RuntimeBuiltin},
	}
	needsShared := plugin.Definition{
		ID:      core.MustCanonicalID("tei.runtime.needs.shared"),
		Version: "1.0.0",
		Runtime: plugin.Runtime{Kind: plugin.RuntimeBuiltin},
		Requires: []plugin.Requirement{
			{Plugin: core.MustCanonicalID("tei.runtime.shared"), CompatibleMajor: 2},
		},
	}
	needsSharedRaw, err := plugin.MaterializePluginPackage(needsShared, pluginPackagePlan(needsShared))
	if err != nil {
		t.Fatalf("materialize needs-shared: %v", err)
	}
	needsSharedVerification := plugin.VerifyPluginPackage(plugin.PackageVerifyInput{Bytes: needsSharedRaw})
	if !needsSharedVerification.Verified {
		t.Fatalf("needs-shared package refused: %+v", needsSharedVerification.Findings)
	}
	// The environment selects both the package and a plugin that pulls shared at
	// major 1, so the package's major-2 demand conflicts with the fixed choice.
	pinned := plugin.Definition{
		ID:      core.MustCanonicalID("tei.runtime.pinned"),
		Version: "1.0.0",
		Runtime: plugin.Runtime{Kind: plugin.RuntimeBuiltin},
		Requires: []plugin.Requirement{
			{Plugin: core.MustCanonicalID("tei.runtime.shared"), CompatibleMajor: 1},
		},
	}
	transitiveEnv := environment.Environment{ID: core.MustCanonicalID("development")}
	transitiveEnv.Plugins = []environment.ExtensionRequirement{
		{ID: needsShared.ID, CompatibleMajor: 1},
		{ID: pinned.ID, CompatibleMajor: 1},
	}
	record(plugin.CheckPackageAdoption(needsSharedVerification,
		plugin.Catalog{Plugins: []plugin.Definition{pinned, sharedA, sharedB}}, transitiveEnv))

	// An ungranted permission: the package declares one and the environment
	// grants nothing.
	withPermission := artifactFreePackageSource()
	withPermission.Provides[0].Permissions = []permission.Spec{{
		Kind:   permission.KindFilesystem,
		Access: permission.AccessRead,
		Scope:  "/var/tei",
	}}
	withPermissionRaw, err := plugin.MaterializePluginPackage(withPermission, pluginPackagePlan(withPermission))
	if err != nil {
		t.Fatalf("materialize permission package: %v", err)
	}
	withPermissionVerification := plugin.VerifyPluginPackage(plugin.PackageVerifyInput{Bytes: withPermissionRaw})
	if !withPermissionVerification.Verified {
		t.Fatalf("permission package refused: %+v", withPermissionVerification.Findings)
	}
	record(plugin.CheckPackageAdoption(withPermissionVerification, plugin.Catalog{},
		adoptionEnv(t, "development", string(withPermission.ID))))

	var missing []string
	for _, code := range plugin.AdoptionBlockers {
		if !produced[code] {
			missing = append(missing, code)
		}
	}
	if len(missing) != 0 {
		t.Fatalf("adoption blocker codes with no producer: %v", missing)
	}
}

func TestAdoptionVocabularyIsStable(t *testing.T) {
	seen := map[string]bool{}
	for _, code := range plugin.AdoptionBlockers {
		if seen[code] {
			t.Fatalf("duplicate adoption code %q", code)
		}
		seen[code] = true
		if !strings.HasPrefix(code, "ADOPTION_") {
			t.Fatalf("adoption code %q does not carry the ADOPTION_ prefix", code)
		}
	}
	if plugin.PackageAdoptionSchemaVersion != "tei.plugin-package.adoption/v0" {
		t.Fatalf("PackageAdoptionSchemaVersion = %q; changing it changes the external contract", plugin.PackageAdoptionSchemaVersion)
	}
	// The vocabulary is a closed set. Each value is named here so a change to the
	// set is a deliberate two-place edit, and so the diagnostic-code coverage
	// check sees every code mentioned by a test.
	want := []string{
		"ADOPTION_PACKAGE_REFUSED",
		"ADOPTION_PACKAGE_ALREADY_DECLARED",
		"ADOPTION_ENVIRONMENT_DOES_NOT_SELECT",
		"ADOPTION_MAJOR_INCOMPATIBLE",
		"ADOPTION_DEPENDENCY_UNRESOLVED",
		"ADOPTION_DEPENDENCY_CYCLE",
		"ADOPTION_TRANSITIVE_INCOMPATIBLE",
		"ADOPTION_REQUIREMENT_INVALID",
		"ADOPTION_PERMISSION_NOT_GRANTED",
		"ADOPTION_RUNTIME_UNSUPPORTED",
	}
	if strings.Join(plugin.AdoptionBlockers, ",") != strings.Join(want, ",") {
		t.Fatalf("AdoptionBlockers = %v, want %v", plugin.AdoptionBlockers, want)
	}
}

// Each blocker code must be reachable from one input shape the caller can
// actually produce, and the code the resolver contributed must be reported
// beside it rather than replacing it.
func TestAdoptionBlockerCodesAreNamedByTheirProducer(t *testing.T) {
	verification, source := adoptionFixture(t)
	cases := map[string]func() plugin.PackageAdoption{
		"ADOPTION_PACKAGE_REFUSED": func() plugin.PackageAdoption {
			broken := verification
			broken.Verified = false
			return plugin.CheckPackageAdoption(broken, plugin.Catalog{}, adoptionEnv(t, "development", string(source.ID)))
		},
		"ADOPTION_PACKAGE_ALREADY_DECLARED": func() plugin.PackageAdoption {
			existing := *verification.Definition
			return plugin.CheckPackageAdoption(verification,
				plugin.Catalog{Plugins: []plugin.Definition{existing}},
				adoptionEnv(t, "development", string(source.ID)))
		},
		"ADOPTION_ENVIRONMENT_DOES_NOT_SELECT": func() plugin.PackageAdoption {
			return plugin.CheckPackageAdoption(verification, plugin.Catalog{}, adoptionEnv(t, "development"))
		},
		"ADOPTION_MAJOR_INCOMPATIBLE": func() plugin.PackageAdoption {
			env := environment.Environment{ID: core.MustCanonicalID("production")}
			env.Plugins = []environment.ExtensionRequirement{{ID: source.ID, CompatibleMajor: 7}}
			return plugin.CheckPackageAdoption(verification, plugin.Catalog{}, env)
		},
		"ADOPTION_DEPENDENCY_UNRESOLVED": func() plugin.PackageAdoption {
			return plugin.CheckPackageAdoption(mustPackageWithRequires(t,
				core.MustCanonicalID("tei.runtime.absent"), 1),
				plugin.Catalog{}, adoptionEnv(t, "development", string(source.ID)))
		},
		"ADOPTION_DEPENDENCY_CYCLE": func() plugin.PackageAdoption {
			cyclic := plugin.Definition{
				ID:      core.MustCanonicalID("tei.runtime.cyclic"),
				Version: "1.0.0",
				Runtime: plugin.Runtime{Kind: plugin.RuntimeBuiltin},
				Requires: []plugin.Requirement{
					{Plugin: core.MustCanonicalID("tei.runtime.cyclic"), CompatibleMajor: 1},
				},
			}
			return plugin.CheckPackageAdoption(mustVerifyDefinition(t, cyclic),
				plugin.Catalog{}, adoptionEnv(t, "development", "tei.runtime.cyclic"))
		},
		"ADOPTION_TRANSITIVE_INCOMPATIBLE": func() plugin.PackageAdoption {
			needs := plugin.Definition{
				ID:      core.MustCanonicalID("tei.runtime.needs.shared"),
				Version: "1.0.0",
				Runtime: plugin.Runtime{Kind: plugin.RuntimeBuiltin},
				Requires: []plugin.Requirement{
					{Plugin: core.MustCanonicalID("tei.runtime.shared"), CompatibleMajor: 2},
				},
			}
			sharedA := plugin.Definition{
				ID: core.MustCanonicalID("tei.runtime.shared"), Version: "1.0.0",
				Runtime: plugin.Runtime{Kind: plugin.RuntimeBuiltin},
			}
			sharedB := plugin.Definition{
				ID: core.MustCanonicalID("tei.runtime.shared"), Version: "2.0.0",
				Runtime: plugin.Runtime{Kind: plugin.RuntimeBuiltin},
			}
			pinned := plugin.Definition{
				ID: core.MustCanonicalID("tei.runtime.pinned"), Version: "1.0.0",
				Runtime: plugin.Runtime{Kind: plugin.RuntimeBuiltin},
				Requires: []plugin.Requirement{
					{Plugin: core.MustCanonicalID("tei.runtime.shared"), CompatibleMajor: 1},
				},
			}
			env := environment.Environment{ID: core.MustCanonicalID("development")}
			env.Plugins = []environment.ExtensionRequirement{
				{ID: needs.ID, CompatibleMajor: 1},
				{ID: pinned.ID, CompatibleMajor: 1},
			}
			return plugin.CheckPackageAdoption(mustVerifyDefinition(t, needs),
				plugin.Catalog{Plugins: []plugin.Definition{pinned, sharedA, sharedB}}, env)
		},
		"ADOPTION_REQUIREMENT_INVALID": func() plugin.PackageAdoption {
			// The materializer refuses a nonpositive major, so a package that
			// passes its byte check cannot carry one today. The resolver code is
			// still mapped, because a future package profile could carry a
			// declaration the current build path never saw; the mapping must not
			// silently fall through. This injects the definition directly to
			// exercise the mapping rather than the materializer.
			invalid := *verification.Definition
			invalid.Requires = []plugin.Requirement{{
				Plugin:          core.MustCanonicalID("tei.runtime.seed"),
				CompatibleMajor: 0,
			}}
			injected := verification
			injected.Definition = &invalid
			return plugin.CheckPackageAdoption(injected, plugin.Catalog{},
				adoptionEnv(t, "development", string(source.ID)))
		},
		"ADOPTION_PERMISSION_NOT_GRANTED": func() plugin.PackageAdoption {
			withPermission := artifactFreePackageSource()
			withPermission.Provides[0].Permissions = []permission.Spec{{
				Kind:   permission.KindFilesystem,
				Access: permission.AccessRead,
				Scope:  "/var/tei",
			}}
			return plugin.CheckPackageAdoption(mustVerifyDefinition(t, withPermission),
				plugin.Catalog{}, adoptionEnv(t, "development", string(withPermission.ID)))
		},
		"ADOPTION_RUNTIME_UNSUPPORTED": func() plugin.PackageAdoption {
			bad := *verification.Definition
			bad.Runtime.Kind = plugin.RuntimeKind("not-a-runtime")
			refused := verification
			refused.Definition = &bad
			return plugin.CheckPackageAdoption(refused, plugin.Catalog{},
				adoptionEnv(t, "development", string(source.ID)))
		},
	}
	for code, produce := range cases {
		got := produce()
		if !hasAdoptionBlocker(got, code) {
			t.Fatalf("%s not produced: %v", code, adoptionBlockerCodes(got))
		}
	}
}

// mustVerifyDefinition materializes and verifies one definition, so a case can
// start from a definition it controls without hand-building a verification.
func mustVerifyDefinition(t *testing.T, definition plugin.Definition) plugin.PackageVerification {
	t.Helper()
	raw, err := plugin.MaterializePluginPackage(definition, pluginPackagePlan(definition))
	if err != nil {
		t.Fatalf("materialize %s: %v", definition.ID, err)
	}
	verification := plugin.VerifyPluginPackage(plugin.PackageVerifyInput{Bytes: raw})
	if !verification.Verified {
		t.Fatalf("package %s refused: %+v", definition.ID, verification.Findings)
	}
	return verification
}

// mustPackageWithRequires builds a verified package that declares one
// dependency, using the artifact-free fixture definition as the base.
func mustPackageWithRequires(t *testing.T, dependency core.CanonicalID, major int) plugin.PackageVerification {
	t.Helper()
	definition := artifactFreePackageSource()
	definition.Requires = []plugin.Requirement{{Plugin: dependency, CompatibleMajor: major}}
	return mustVerifyDefinition(t, definition)
}

var _ = deployment.ActionTrafficShift
