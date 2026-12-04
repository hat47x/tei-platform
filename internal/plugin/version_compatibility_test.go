package plugin_test

import (
	"strings"
	"testing"

	"tei/internal/plugin"
)

func compatRow(report plugin.VersionCompatibility, axis string) (plugin.CompatibilityRow, bool) {
	for _, row := range report.Rows {
		if row.Axis == axis {
			return row, true
		}
	}
	return plugin.CompatibilityRow{}, false
}

func compatRowAxes(report plugin.VersionCompatibility) []string {
	axes := make([]string, 0, len(report.Rows))
	for _, row := range report.Rows {
		axes = append(axes, row.Axis)
	}
	return axes
}

// CompatibilityAxes is the declared vocabulary: a reader branches on an axis
// name, so every name it lists must be one a report can actually carry. The
// test above checks the verdicts of four axes; this one pins the closed set
// itself, including the axes whose verdicts that test does not name.
func TestCompatibilityAxesAreTheDeclaredClosedSet(t *testing.T) {
	want := []string{
		plugin.AxisPackageFormat,
		plugin.AxisPayloadDefinition,
		plugin.AxisBuilderContract,
		plugin.AxisBuildPlanFormat,
		plugin.AxisRuntimeKind,
		plugin.AxisEnvironmentMajor,
	}
	if strings.Join(plugin.CompatibilityAxes, ",") != strings.Join(want, ",") {
		t.Fatalf("CompatibilityAxes = %v, want %v", plugin.CompatibilityAxes, want)
	}
	// A projection and its declared vocabulary must agree: checking a package
	// reports exactly the axes listed, and each row's Axis is one of them.
	verification, _ := adoptionFixture(t)
	report := plugin.CheckVersionCompatibility(verification, plugin.HostVersionCapabilities())
	declared := map[string]bool{}
	for _, axis := range plugin.CompatibilityAxes {
		declared[axis] = true
	}
	for _, row := range report.Rows {
		if !declared[row.Axis] {
			t.Fatalf("report carried axis %q, which the declared set does not list", row.Axis)
		}
	}
}

// A package that agrees with the host on every axis it reports is compatible, and
// the rows still name what was not compared.
func TestVersionCompatibilityAcceptsAMatchingPackage(t *testing.T) {
	verification, _ := adoptionFixture(t)
	report := plugin.CheckVersionCompatibility(verification, plugin.HostVersionCapabilities())
	if !report.Compatible {
		t.Fatalf("a matching package was refused: incompatible=%v unknown=%v", report.Incompatible, report.Unknown)
	}
	if len(report.Rows) != len(plugin.CompatibilityAxes) {
		t.Fatalf("rows=%d, want one per axis", len(report.Rows))
	}
	if got := compatRowAxes(report); strings.Join(got, ",") != strings.Join(plugin.CompatibilityAxes, ",") {
		t.Fatalf("row order = %v, want the declared axis order", got)
	}
	// The format and runtime axes were compared; the builder and plan-format axes
	// were not, because the SB-1 manifest does not carry them.
	for _, axis := range []string{plugin.AxisPackageFormat, plugin.AxisRuntimeKind} {
		row, ok := compatRow(report, axis)
		if !ok {
			t.Fatalf("missing axis %s", axis)
		}
		if row.Verdict != plugin.CompatibilityCompatible {
			t.Fatalf("axis %s verdict=%s: %s", axis, row.Verdict, row.Message)
		}
	}
	// The payload-definition axis is the plugin's own version, which has no
	// host-side counterpart: the host compares the format, not the plugin
	// version. It is reported as not-applicable rather than dropped, so a
	// reader sees the axis was considered.
	{
		row, ok := compatRow(report, plugin.AxisPayloadDefinition)
		if !ok {
			t.Fatal("missing axis " + plugin.AxisPayloadDefinition)
		}
		if row.Verdict != plugin.CompatibilityNotApplicable {
			t.Fatalf("axis %s must be not-applicable, not %s: %s",
				plugin.AxisPayloadDefinition, row.Verdict, row.Message)
		}
		if row.Rule == "" || row.Message == "" {
			t.Fatalf("axis %s must say what it compares and why: %+v",
				plugin.AxisPayloadDefinition, row)
		}
		if row.PackageSide == "" {
			t.Fatalf("axis %s lost the plugin's own version: %+v", plugin.AxisPayloadDefinition, row)
		}
	}
	for _, axis := range []string{plugin.AxisBuilderContract, plugin.AxisBuildPlanFormat} {
		row, _ := compatRow(report, axis)
		// These axes are `not-applicable`, not `unknown`: the SB-1 manifest has no
		// field for them at all, so there is nothing to be uncertain about. An
		// `unknown` verdict is reserved for a value that was present but
		// unreadable.
		if row.Verdict != plugin.CompatibilityNotApplicable {
			t.Fatalf("axis %s must be not-applicable, not %s", axis, row.Verdict)
		}
		if row.Message == "" {
			t.Fatalf("axis %s must say why it was not compared", axis)
		}
		if !containsString(report.NotChecked, axis) {
			t.Fatalf("notChecked lost %s: %v", axis, report.NotChecked)
		}
	}
	if len(report.NotEstablished) == 0 {
		t.Fatal("a clean report must still name what it does not claim")
	}
}

// A format mismatch is a refusal, and it is the format axis that says so.
func TestVersionCompatibilityRefusesAnotherPackageFormat(t *testing.T) {
	verification, _ := adoptionFixture(t)
	in := plugin.HostVersionCapabilities()
	in.HostPackageFormat = 99
	report := plugin.CheckVersionCompatibility(verification, in)
	if report.Compatible {
		t.Fatal("a different package format must not be compatible")
	}
	row, _ := compatRow(report, plugin.AxisPackageFormat)
	if row.Verdict != plugin.CompatibilityIncompatible {
		t.Fatalf("format verdict=%s", row.Verdict)
	}
	if !containsString(report.Incompatible, plugin.AxisPackageFormat) {
		t.Fatalf("incompatible lost the format axis: %v", report.Incompatible)
	}
	// The other axes are still reported independently: one mismatch does not
	// collapse the report into a single verdict.
	runtime, _ := compatRow(report, plugin.AxisRuntimeKind)
	if runtime.Verdict != plugin.CompatibilityCompatible {
		t.Fatalf("the runtime axis should be unaffected: %s", runtime.Verdict)
	}
}

// A host that does not model the declared runtime kind refuses on that axis.
func TestVersionCompatibilityRefusesUnmodelledRuntime(t *testing.T) {
	verification, _ := adoptionFixture(t)
	in := plugin.HostVersionCapabilities()
	in.HostRuntimeKinds = []plugin.RuntimeKind{plugin.RuntimeProcess}
	report := plugin.CheckVersionCompatibility(verification, in)
	if report.Compatible {
		t.Fatal("a host without the runtime kind must not be compatible")
	}
	row, _ := compatRow(report, plugin.AxisRuntimeKind)
	if row.Verdict != plugin.CompatibilityIncompatible {
		t.Fatalf("runtime verdict=%s", row.Verdict)
	}
	if !strings.Contains(row.Message, string(plugin.RuntimeBuiltin)) {
		t.Fatalf("the message must name the kind: %q", row.Message)
	}
}

// Refused bytes leave the version axes unknown: nothing is compared against a
// definition that failed its own check.
func TestVersionCompatibilityReportsUnknownForRefusedPackage(t *testing.T) {
	verification, _ := adoptionFixture(t)
	verification.Verified = false
	verification.Definition = nil
	report := plugin.CheckVersionCompatibility(verification, plugin.HostVersionCapabilities())
	if report.Compatible {
		t.Fatal("a refused package must not be compatible")
	}
	if len(report.Unknown) == 0 {
		t.Fatalf("a refused package must report unknown axes: %+v", report.Rows)
	}
}

// The payload-definition axis is not comparable on the host side: a plugin
// version is what an environment selects, not a host compatibility fact. The row
// still names the package's own version so a reader sees what it refers to.
func TestVersionCompatibilityNamesThePayloadAxisAsNotApplicable(t *testing.T) {
	verification, _ := adoptionFixture(t)
	report := plugin.CheckVersionCompatibility(verification, plugin.HostVersionCapabilities())
	row, ok := compatRow(report, plugin.AxisPayloadDefinition)
	if !ok {
		t.Fatal("the payload axis is missing from the report")
	}
	if row.Verdict != plugin.CompatibilityNotApplicable {
		t.Fatalf("payload verdict=%s, want not-applicable", row.Verdict)
	}
	if row.PackageSide == "" {
		t.Fatal("the payload axis must name the package's own version")
	}
	if row.Rule == "" || row.Message == "" {
		t.Fatalf("the payload axis must explain why it is not comparable: %+v", row)
	}
}

// The environment-major axis is never evaluated here: it is a selection fact, and
// silently passing it would claim a check that did not happen.
func TestVersionCompatibilityNamesTheEnvironmentAxisAsNotChecked(t *testing.T) {
	verification, _ := adoptionFixture(t)
	report := plugin.CheckVersionCompatibility(verification, plugin.HostVersionCapabilities())
	row, ok := compatRow(report, plugin.AxisEnvironmentMajor)
	if !ok {
		t.Fatal("the environment axis is missing from the report")
	}
	if row.Verdict != plugin.CompatibilityNotApplicable {
		t.Fatalf("environment verdict=%s, want not-applicable", row.Verdict)
	}
	if !containsString(report.NotChecked, plugin.AxisEnvironmentMajor) {
		t.Fatalf("notChecked lost the environment axis: %v", report.NotChecked)
	}
}

// The report is deterministic.
func TestVersionCompatibilityIsDeterministic(t *testing.T) {
	verification, _ := adoptionFixture(t)
	in := plugin.HostVersionCapabilities()
	first := plugin.CheckVersionCompatibility(verification, in)
	second := plugin.CheckVersionCompatibility(verification, in)
	if strings.Join(first.Incompatible, ",") != strings.Join(second.Incompatible, ",") ||
		strings.Join(first.Checked, ",") != strings.Join(second.Checked, ",") {
		t.Fatalf("unstable report")
	}
	for i := range first.Rows {
		if first.Rows[i].Axis != second.Rows[i].Axis || first.Rows[i].Verdict != second.Rows[i].Verdict {
			t.Fatalf("unstable row %d", i)
		}
	}
}

func TestVersionCompatibilityVocabularyIsStable(t *testing.T) {
	if plugin.VersionCompatibilitySchemaVersion != "tei.plugin-version-compatibility/v0" {
		t.Fatalf("VersionCompatibilitySchemaVersion = %q", plugin.VersionCompatibilitySchemaVersion)
	}
	want := []string{
		"package-format", "payload-definition", "builder-contract",
		"build-plan-format", "runtime-kind", "environment-major",
	}
	if strings.Join(plugin.CompatibilityAxes, ",") != strings.Join(want, ",") {
		t.Fatalf("CompatibilityAxes = %v, want %v", plugin.CompatibilityAxes, want)
	}
	verdicts := map[string]bool{
		plugin.CompatibilityCompatible:    true,
		plugin.CompatibilityIncompatible:  true,
		plugin.CompatibilityUnknown:       true,
		plugin.CompatibilityNotApplicable: true,
	}
	for _, value := range []string{
		"compatible", "incompatible", "unknown", "not-applicable",
	} {
		if !verdicts[value] {
			t.Fatalf("verdict %q is not a constant", value)
		}
		delete(verdicts, value)
	}
	if len(verdicts) != 0 {
		t.Fatalf("verdicts missing a name: %v", verdicts)
	}
}
