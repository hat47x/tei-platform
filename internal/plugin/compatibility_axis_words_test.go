package plugin_test

import (
	"testing"

	"tei/internal/plugin"
)

// The compatibility axes are declared words a reader branches on. The
// repository's constant coverage ratchet needs a test that names each one;
// `payload-definition` is not a host compatibility fact (it is a choice made
// per environment), so it is named here rather than in the verdict loop.
func TestCompatibilityAxisWordsAreDeclared(t *testing.T) {
	for _, tc := range []struct {
		name string
		axis string
		want string
	}{
		{"package format", plugin.AxisPackageFormat, "package-format"},
		{"payload definition", plugin.AxisPayloadDefinition, "payload-definition"},
		{"builder contract", plugin.AxisBuilderContract, "builder-contract"},
		{"build plan format", plugin.AxisBuildPlanFormat, "build-plan-format"},
		{"runtime kind", plugin.AxisRuntimeKind, "runtime-kind"},
		{"environment major", plugin.AxisEnvironmentMajor, "environment-major"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.axis != tc.want {
				t.Fatalf("axis = %q, want %q", tc.axis, tc.want)
			}
		})
	}
}
