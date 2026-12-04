package operations_test

import (
	"strings"
	"testing"

	"tei/internal/operations"
)

// Tests in this file pin the declared-element integration (#1130). A period,
// calendar, effect rule and run plan are parsed, anchored and validated, but
// none of them reached the Source Index or the inspection surface: `tei inspect`
// answered UNSUPPORTED_SUBJECT_KIND for declarations validation had just
// accepted, and `model catalog` counted zero periods and zero run plans.

// TestDeclaredElementsAreInspectableKinds checks the closed set the CLI
// advertises against what the resolver accepts, so the two cannot drift.
func TestDeclaredElementsAreInspectableKinds(t *testing.T) {
	for _, kind := range []string{
		"semantic-period", "semantic-calendar", "semantic-effect-rule", "semantic-run-plan",
	} {
		if !operations.SupportedInspectionKind(kind) {
			t.Errorf("%s is a declared element but inspect refuses it", kind)
		}
		listed := false
		for _, advertised := range operations.InspectionSubjectKinds {
			if advertised == kind {
				listed = true
			}
		}
		if !listed {
			t.Errorf("%s is not advertised in InspectionSubjectKinds", kind)
		}
	}
}

// TestTheOlderSemanticKindsStayInspectable is the negative control: widening the
// set must not have removed the kinds that already worked.
func TestTheOlderSemanticKindsStayInspectable(t *testing.T) {
	for _, kind := range []string{
		"semantic", "semantic-type", "semantic-data", "semantic-attribute",
		"semantic-relation", "semantic-capability", "semantic-validation",
		"application", "database", "persistence-mapping",
	} {
		if !operations.SupportedInspectionKind(kind) {
			t.Errorf("%s was dropped from the inspection surface", kind)
		}
	}
}

// TestAnUndeclaredKindIsStillRefused keeps the set closed: widening it is not
// the same as accepting anything.
func TestAnUndeclaredKindIsStillRefused(t *testing.T) {
	for _, kind := range []string{"semantic-scheduler", "semantic-job", "run-plan", "period"} {
		if operations.SupportedInspectionKind(kind) {
			t.Errorf("%q is not a declared element kind but inspect accepts it", kind)
		}
	}
}

// TestUnsupportedKindMessageNamesTheDeclaredElements keeps the error useful: a
// caller told "unsupported" needs the list, and it must include the new kinds.
// The message is built from InspectionSubjectKinds, so reading the advertised
// list is reading what the message will say; calling the unexported formatter
// would widen the API for a test.
func TestUnsupportedKindMessageNamesTheDeclaredElements(t *testing.T) {
	joined := strings.Join(operations.InspectionSubjectKinds, ", ")
	for _, kind := range []string{"semantic-period", "semantic-run-plan"} {
		if !strings.Contains(joined, kind) {
			t.Fatalf("the advertised kinds do not include %q: %s", kind, joined)
		}
	}
}
