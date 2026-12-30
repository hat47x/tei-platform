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

// TestAnOperatorContractIsInspectable pins the kind the comprehension surface
// cites but the observation path used to refuse. An operator declares the inputs
// a rule may bind after `is`; the Source Index carries its reference for a
// Markdown authoring source, so before this kind was added a designer could read
// the index and then get UNSUPPORTED_SUBJECT_KIND from `tei inspect` and
// `tei source-index` for the same declaration — the same dead end #1130 closed
// for periods, calendars, effect rules and run plans.
func TestAnOperatorContractIsInspectable(t *testing.T) {
	const kind = "semantic-operator"
	if !operations.SupportedInspectionKind(kind) {
		t.Errorf("%s is declared and indexed but inspect refuses it", kind)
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
