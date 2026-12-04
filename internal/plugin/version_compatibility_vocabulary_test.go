package plugin_test

import (
	"testing"

	"tei/internal/plugin"
)

// The compatibility axis constants are the declared vocabulary a report is keyed
// by. A caller that reads `rows[].axis` branches on these words, so the words
// themselves have to be the ones CheckVersionCompatibility produces; counting the
// rows alone would pass while an axis reported a word no caller knows.

// Every declared axis is produced by the projection, exactly once, and no row
// carries a word that is not declared.
func TestEveryDeclaredAxisIsTheProducedVocabulary(t *testing.T) {
	verification, _ := adoptionFixture(t)
	report := plugin.CheckVersionCompatibility(verification, plugin.HostVersionCapabilities())

	produced := map[string]int{}
	for _, row := range report.Rows {
		produced[row.Axis]++
	}
	declared := map[string]bool{}
	for _, axis := range plugin.CompatibilityAxes {
		if declared[axis] {
			t.Fatalf("axis %q is declared twice", axis)
		}
		declared[axis] = true
		if produced[axis] != 1 {
			t.Fatalf("declared axis %q appears %d times in the report, want 1", axis, produced[axis])
		}
	}
	for axis := range produced {
		if !declared[axis] {
			t.Fatalf("the report carries axis %q, which no constant declares", axis)
		}
	}
	// The payload-definition axis is the one this test exists for: it was
	// declared and listed but no test named the word.
	if _, ok := produced[plugin.AxisPayloadDefinition]; !ok {
		t.Fatalf("the report has no %q row", plugin.AxisPayloadDefinition)
	}
	if plugin.AxisPayloadDefinition != "payload-definition" {
		t.Fatalf("AxisPayloadDefinition = %q, want the wire word payload-definition", plugin.AxisPayloadDefinition)
	}
}

// The verdict constants are the other half of the vocabulary: a caller branches
// on the verdict, so the produced verdict has to be a declared word.
func TestProducedVerdictsAreDeclaredWords(t *testing.T) {
	declared := map[string]bool{
		plugin.CompatibilityCompatible:    true,
		plugin.CompatibilityIncompatible:  true,
		plugin.CompatibilityUnknown:       true,
		plugin.CompatibilityNotApplicable: true,
	}
	verification, _ := adoptionFixture(t)
	report := plugin.CheckVersionCompatibility(verification, plugin.HostVersionCapabilities())
	if len(report.Rows) == 0 {
		t.Fatal("the projection returned no rows")
	}
	for _, row := range report.Rows {
		if !declared[row.Verdict] {
			t.Fatalf("axis %q has verdict %q, which no constant declares", row.Axis, row.Verdict)
		}
	}
	if plugin.VersionCompatibilitySchemaVersion == "" {
		t.Fatal("the projection advertises no schemaVersion")
	}
}
