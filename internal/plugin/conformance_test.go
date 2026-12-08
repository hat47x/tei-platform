package plugin_test

import (
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/environment"
	"tei/internal/permission"
	"tei/internal/plugin"
)

func conformanceStage(report plugin.PackageConformance, stage string) (plugin.ConformanceCheck, bool) {
	for _, check := range report.Stages {
		if check.Stage == stage {
			return check, true
		}
	}
	return plugin.ConformanceCheck{}, false
}

// A package that passes bytes, declaration and environment is conformant, and the
// report still names the comparison stage as not attempted.
func TestPackageConformancePassesAllAttemptedStages(t *testing.T) {
	verification, source := adoptionFixture(t)
	env := adoptionEnv(t, "development", string(source.ID))
	report := plugin.CheckPackageConformance(verification, nil, plugin.Catalog{}, env)
	if !report.Conformant {
		t.Fatalf("conformant package refused: %+v", report.Stages)
	}
	if report.FirstFailure != "" {
		t.Fatalf("firstFailure=%q on a clean report", report.FirstFailure)
	}
	for _, stage := range []string{
		plugin.ConformanceStageBytes,
		plugin.ConformanceStageDeclaration,
		plugin.ConformanceStageEnvironment,
	} {
		check, ok := conformanceStage(report, stage)
		if !ok {
			t.Fatalf("missing stage %s", stage)
		}
		if check.Verdict != plugin.ConformancePassed {
			t.Fatalf("stage %s verdict=%s codes=%v", stage, check.Verdict, check.Codes)
		}
	}
	// Without a current package the comparison is not applicable, and it is named
	// as not checked rather than passing by default.
	comparison, ok := conformanceStage(report, plugin.ConformanceStageComparison)
	if !ok {
		t.Fatal("missing comparison stage")
	}
	if comparison.Verdict != plugin.ConformanceNotApplicable {
		t.Fatalf("comparison verdict=%s, want %s", comparison.Verdict, plugin.ConformanceNotApplicable)
	}
	if !containsString(report.NotChecked, plugin.ConformanceStageComparison) {
		t.Fatalf("notChecked lost the comparison stage: %v", report.NotChecked)
	}
	if len(report.NotEstablished) == 0 {
		t.Fatal("a clean report must still name what it does not claim")
	}
}

// Refused bytes stop the report at the first stage: nothing below is derived
// from bytes that failed their own check.
func TestPackageConformanceStopsAtRefusedBytes(t *testing.T) {
	verification, source := adoptionFixture(t)
	verification.Verified = false
	verification.Definition = nil
	env := adoptionEnv(t, "development", string(source.ID))
	report := plugin.CheckPackageConformance(verification, nil, plugin.Catalog{}, env)
	if report.Conformant {
		t.Fatal("refused bytes must not be conformant")
	}
	if report.FirstFailure != plugin.ConformanceStageBytes {
		t.Fatalf("firstFailure=%q, want the bytes stage", report.FirstFailure)
	}
	bytesStage, _ := conformanceStage(report, plugin.ConformanceStageBytes)
	if bytesStage.Verdict != plugin.ConformanceFailed {
		t.Fatalf("bytes verdict=%s", bytesStage.Verdict)
	}
	for _, stage := range []string{plugin.ConformanceStageDeclaration, plugin.ConformanceStageEnvironment} {
		check, _ := conformanceStage(report, stage)
		if check.Verdict != plugin.ConformanceNotAttempted {
			t.Fatalf("stage %s verdict=%s, want %s", stage, check.Verdict, plugin.ConformanceNotAttempted)
		}
		if len(check.Codes) != 0 {
			t.Fatalf("stage %s derived codes from refused bytes: %v", stage, check.Codes)
		}
		if !containsString(report.NotChecked, stage) {
			t.Fatalf("notChecked lost %s: %v", stage, report.NotChecked)
		}
	}
}

// An environment that does not select the package fails the environment stage,
// not the declaration stage: the split tells a reader which half to fix.
func TestPackageConformanceSeparatesDeclarationFromEnvironment(t *testing.T) {
	verification, _ := adoptionFixture(t)
	env := adoptionEnv(t, "development")
	report := plugin.CheckPackageConformance(verification, nil, plugin.Catalog{}, env)
	if report.Conformant {
		t.Fatal("an unselecting environment must not be conformant")
	}
	declaration, _ := conformanceStage(report, plugin.ConformanceStageDeclaration)
	if declaration.Verdict != plugin.ConformancePassed {
		t.Fatalf("declaration verdict=%s codes=%v; the declaration itself is fine",
			declaration.Verdict, declaration.Codes)
	}
	environmentStage, _ := conformanceStage(report, plugin.ConformanceStageEnvironment)
	if environmentStage.Verdict != plugin.ConformanceFailed {
		t.Fatalf("environment verdict=%s", environmentStage.Verdict)
	}
	if !containsString(environmentStage.Codes, plugin.AdoptionEnvironmentNotSelecting) {
		t.Fatalf("environment codes=%v, want %s", environmentStage.Codes, plugin.AdoptionEnvironmentNotSelecting)
	}
	if report.FirstFailure != plugin.ConformanceStageEnvironment {
		t.Fatalf("firstFailure=%q, want the environment stage", report.FirstFailure)
	}
}

// A broken dependency fails the declaration stage.
func TestPackageConformanceReportsDeclarationFailureForBadDependency(t *testing.T) {
	definition := artifactFreePackageSource()
	definition.Requires = []plugin.Requirement{{
		Plugin:          core.MustCanonicalID("tei.runtime.absent"),
		CompatibleMajor: 1,
	}}
	verification := mustVerifyDefinition(t, definition)
	env := adoptionEnv(t, "development", string(definition.ID))
	report := plugin.CheckPackageConformance(verification, nil, plugin.Catalog{}, env)
	declaration, _ := conformanceStage(report, plugin.ConformanceStageDeclaration)
	if declaration.Verdict != plugin.ConformanceFailed {
		t.Fatalf("declaration verdict=%s", declaration.Verdict)
	}
	if !containsString(declaration.Codes, plugin.AdoptionDependencyUnresolved) {
		t.Fatalf("declaration codes=%v", declaration.Codes)
	}
	if report.FirstFailure != plugin.ConformanceStageDeclaration {
		t.Fatalf("firstFailure=%q", report.FirstFailure)
	}
}

// With a current package the comparison stage runs, and losing a capability
// blocks it.
func TestPackageConformanceAddsComparisonStageWhenCurrentIsGiven(t *testing.T) {
	current, target := switchPair(t, nil)
	env := switchEnv(t, "development", "tei.runtime.reference")
	report := plugin.CheckPackageConformance(target, &current, plugin.Catalog{}, env)
	comparison, _ := conformanceStage(report, plugin.ConformanceStageComparison)
	if comparison.Verdict != plugin.ConformancePassed {
		t.Fatalf("comparison verdict=%s codes=%v", comparison.Verdict, comparison.Codes)
	}
	if !containsString(report.Checked, plugin.ConformanceStageComparison) {
		t.Fatalf("checked lost the comparison stage: %v", report.Checked)
	}

	losing := artifactFreePackageSource()
	losing.Version = "1.1.0"
	losing.Provides = nil
	losingVerified := mustVerifyDefinition(t, losing)
	blocked := plugin.CheckPackageConformance(losingVerified, &current, plugin.Catalog{}, env)
	blockedComparison, _ := conformanceStage(blocked, plugin.ConformanceStageComparison)
	if blockedComparison.Verdict != plugin.ConformanceFailed {
		t.Fatalf("losing a capability must fail the comparison: %+v", blockedComparison)
	}
	if !containsString(blockedComparison.Codes, plugin.SwitchCapabilityLost) {
		t.Fatalf("comparison codes=%v, want %s", blockedComparison.Codes, plugin.SwitchCapabilityLost)
	}
	if blocked.Conformant {
		t.Fatal("a blocked switch must not be conformant")
	}
}

// The ceiling is the union of the projections this report composes, so a reader
// sees one list rather than three.
func TestPackageConformanceCeilingIsTheUnionOfItsStages(t *testing.T) {
	verification, source := adoptionFixture(t)
	env := adoptionEnv(t, "development", string(source.ID))
	report := plugin.CheckPackageConformance(verification, nil, plugin.Catalog{}, env)
	// Every ceiling entry names a real gap, and the union covers the three
	// projections' own ceilings.
	for _, claim := range []string{
		"build-execution", "publication-or-origin", "publisher-signature",
		"contract-conformance", "consumer-adoption", "runtime-authority",
		"install-or-enable", "provider-binding-coverage",
	} {
		if !containsString(report.NotEstablished, claim) {
			t.Fatalf("ceiling lost %q: %v", claim, report.NotEstablished)
		}
	}
	// No duplicates.
	seen := map[string]bool{}
	for _, claim := range report.NotEstablished {
		if seen[claim] {
			t.Fatalf("duplicate ceiling entry %q", claim)
		}
		seen[claim] = true
	}
}

// The report is deterministic and adds no new refusal vocabulary: every code it
// carries comes from a projection that already owns it.
func TestPackageConformanceReusesExistingVocabularies(t *testing.T) {
	verification, source := adoptionFixture(t)
	env := adoptionEnv(t, "development", string(source.ID))
	first := plugin.CheckPackageConformance(verification, nil, plugin.Catalog{}, env)
	second := plugin.CheckPackageConformance(verification, nil, plugin.Catalog{}, env)
	if len(first.Stages) != len(second.Stages) {
		t.Fatalf("unstable stage count")
	}
	for i := range first.Stages {
		if first.Stages[i].Stage != second.Stages[i].Stage ||
			first.Stages[i].Verdict != second.Stages[i].Verdict {
			t.Fatalf("unstable stage %d", i)
		}
	}
	known := map[string]bool{}
	for _, code := range plugin.PackageFindings {
		known[code] = true
	}
	for _, code := range plugin.AdoptionBlockers {
		known[code] = true
	}
	for _, code := range plugin.SwitchFindings {
		known[code] = true
	}
	for _, stage := range first.Stages {
		for _, code := range stage.Codes {
			if !known[code] {
				t.Fatalf("stage %s carries a code no projection owns: %s", stage.Stage, code)
			}
		}
	}
}

func TestConformanceVocabularyIsStable(t *testing.T) {
	if plugin.PackageConformanceSchemaVersion != "tei.plugin-package.conformance/v0" {
		t.Fatalf("PackageConformanceSchemaVersion = %q; changing it changes the external contract",
			plugin.PackageConformanceSchemaVersion)
	}
	// The verdicts are a closed set; each is named here so a change is explicit.
	want := map[string]bool{
		"passed": true, "failed": true, "not-attempted": true, "not-applicable": true,
	}
	for _, verdict := range []string{
		plugin.ConformancePassed, plugin.ConformanceFailed,
		plugin.ConformanceNotAttempted, plugin.ConformanceNotApplicable,
	} {
		if !want[verdict] {
			t.Fatalf("unexpected verdict %q", verdict)
		}
		delete(want, verdict)
	}
	if len(want) != 0 {
		t.Fatalf("verdicts missing a constant: %v", want)
	}
	// The stage names are a closed set too.
	stages := []string{
		plugin.ConformanceStageBytes, plugin.ConformanceStageDeclaration,
		plugin.ConformanceStageEnvironment, plugin.ConformanceStageComparison,
	}
	if strings.Join(stages, ",") != "bytes,declaration,environment,comparison" {
		t.Fatalf("stage order changed: %v", stages)
	}
}

func containsString(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

var _ = permission.Spec{}
var _ = environment.Environment{}
