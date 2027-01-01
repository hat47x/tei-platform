//go:build !tei_repair_only

// This guard lives outside the validationeval package so it can read the
// postgres workflow and the test tree as well as the registry.
package shippedcoverage_test

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"tei/internal/semantic/validationeval"
)

// implementationEvidence names the test whose PASS the workflow requires as
// the evidence for each shipped implementation. It is package level so the
// type × form inventory can read the same list.
var implementationEvidence = map[string]string{
	"tei.number.non-negative":       "TestAnEveryNonNegativeRowRuleIsAnsweredFromPostgres",
	"tei.number.non-zero":           "TestAnEveryNonZeroRowRuleIsAnsweredFromPostgres",
	"tei.number.at-most":            "TestThreeOneRecordNumberImplementationsDecideRealPostgresRows",
	"tei.number.at-least":           "TestTheAtLeastImplementationsDecideRealPostgresRows",
	"tei.number.every-at-least":     "TestTheAtLeastImplementationsDecideRealPostgresRows",
	"tei.number.within":             "TestACrossSourceAssignmentIsReadByTheEvaluator",
	"tei.number.every-within":       "TestAnEveryWithinRowRuleIsAnsweredFromPostgres",
	"tei.number.every-non-negative": "TestAnEveryNonNegativeRowRuleIsAnsweredFromPostgres",
	"tei.number.some-negative":      "TestAnEveryNonNegativeRowRuleIsAnsweredFromPostgres",
	"tei.number.every-non-zero":     "TestAnEveryNonZeroRowRuleIsAnsweredFromPostgres",
	"tei.number.every-at-most":      "TestAbsentPriceIsReadAsZeroOnTheProductPath",
	"tei.number.some-zero":          "TestNumberExistentialDualsDecideRealPostgresRows",
	"tei.number.some-below":         "TestNumberExistentialDualsDecideRealPostgresRows",
	"tei.number.some-above":         "TestNumberExistentialDualsDecideRealPostgresRows",
	"tei.number.some-outside":       "TestNumberExistentialDualsDecideRealPostgresRows",
	"tei.day.not-before":            "TestATypedCrossSourceAssignmentIsReadByTheEvaluator",
	"tei.day.every-not-before":      "TestTheReferenceCalendarDayColumnIsDecidedInRowSetForm",
	"tei.day.not-after":             "TestTheDayNotAfterImplementationsDecideRealPostgresRows",
	"tei.day.before":                "TestTheDayNotAfterImplementationsDecideRealPostgresRows",
	"tei.day.every-not-after":       "TestTheDayNotAfterImplementationsDecideRealPostgresRows",
	"tei.day.some-after":            "TestTheDayNotAfterImplementationsDecideRealPostgresRows",
	"tei.day.some-before":           "TestTheDayNotAfterImplementationsDecideRealPostgresRows",
	"tei.text.blank":                "TestATextBlankRuleIsAnsweredFromRealPostgresRows",
	"tei.text.non-empty":            "TestTypedValuePredicatesReadRealPostgres",
	"tei.text.at-most-length":       "TestATextAtMostLengthRuleIsAnsweredFromRealPostgresRows",
	"tei.text.every-non-empty":      "TestTypedValuePredicatesReadRealPostgres",
	"tei.text.same-as":              "TestATypedCrossSourceAssignmentIsReadByTheEvaluator",
	"tei.text.every-same-as":        "TestATextAndTruthRowScopedAbsentMappingDecidesRealPostgresRows",
	"tei.text.some-empty":           "TestTextExistentialDualsDecideRealPostgresRows",
	"tei.text.some-different-from":  "TestTextExistentialDualsDecideRealPostgresRows",
	"tei.truth.is-true":             "TestATruthAndAnyCrossSourceInputIsReadFromRealPostgresRows",
	"tei.truth.is-false":            "TestTypedValuePredicatesReadRealPostgres",
	"tei.truth.every-is-true":       "TestATextAndTruthRowScopedAbsentMappingDecidesRealPostgresRows",
	"tei.truth.every-is-false":      "TestTypedValuePredicatesReadRealPostgres",
	"tei.truth.some-is-true":        "TestTruthExistentialDualsDecideRealPostgresRows",
	"tei.truth.some-is-false":       "TestTruthExistentialDualsDecideRealPostgresRows",
	"tei.any.same-as":               "TestATruthAndAnyCrossSourceInputIsReadFromRealPostgresRows",
	"tei.any.different-from":        "TestTypedValuePredicatesReadRealPostgres",
	"tei.any.every-same-as":         "TestARowScopedTypedTextRuleDecidesRealPostgresRows",
	"tei.any.every-different-from":  "TestTypedValuePredicatesReadRealPostgres",
	"tei.any.some-same-as":          "TestAnyExistentialDualsDecideRealPostgresRows",
	"tei.any.some-different-from":   "TestAnyExistentialDualsDecideRealPostgresRows",
	"tei.presence.is-present":       "TestARowScopedPresenceRuleDecidesRealPostgresRows",
	"tei.presence.is-absent":        "TestPresenceAbsencePredicatesReadRealPostgres",
	"tei.presence.every-present":    "TestARowScopedPresenceRuleDecidesRealPostgresRows",
	"tei.presence.some-present":     "TestARowScopedExistentialPresenceRuleDecidesRealPostgresRows",
	"tei.presence.some-absent":      "TestARowScopedExistentialPresenceRuleDecidesRealPostgresRows",
	"tei.presence.every-absent":     "TestPresenceAbsencePredicatesReadRealPostgres",
}

// Every operator implementation that ships must be evidence-backed: a test that
// reads real PostgreSQL rows must exist for it, and the postgres workflow must
// require that test's PASS by name.
//
// plan/NOW.md road item 5 states this as a standing claim ("all shipped
// implementations have a real-DB test, and CI checks them"). A claim kept only
// in prose is exactly what a later change breaks silently: an implementation
// can be added to the registry and nothing fails. This test makes the claim
// mechanical, so adding an implementation forces a decision.
//
// Two kinds of evidence exist because the tests are written two ways: some name
// the implementation id literally, and some drive it through an operator the
// reference Workspace selects (for example `sales.line_is_absent` ->
// `tei.presence.is-absent`). The second kind is the reason a naive grep for ids
// under-reports. This test resolves both.
func TestEveryShippedOperatorImplementationHasARequiredRealDBTest(t *testing.T) {
	required := requiredTestNames(t)
	if len(required) == 0 {
		t.Fatal("the workflow names no required tests; the guard would be vacuous")
	}
	realDB := realDatabaseTestNames(t)
	if len(realDB) == 0 {
		t.Fatal("no real-database test found; the guard would be vacuous")
	}

	implementations := validationeval.BuiltinImplementations()
	if len(implementations) == 0 {
		t.Fatal("the registry lists no implementations")
	}

	// Evidence per implementation: the test whose PASS the workflow requires.
	// Written from the tests on main, not from a guess: the right-hand names
	// were read out of each test's body, and the presence ones are reached
	// through the reference Workspace's operator selections.

	byID := map[string]bool{}
	for _, implementation := range implementations {
		byID[implementation.ID] = true
	}

	for id := range byID {
		test := implementationEvidence[id]
		if test == "" {
			t.Errorf("shipped implementation %s has no real-DB evidence named here; "+
				"add the test that reads a real row for it and register it, or say why it needs none", id)
			continue
		}
		if !realDB[test] {
			t.Errorf("implementation %s names %s as its evidence, but that test does not read a real database",
				id, test)
		}
		if !required[test] {
			t.Errorf("implementation %s names %s as its evidence, but the postgres workflow does not require its PASS",
				id, test)
		}
	}

	// An entry for an implementation the registry no longer ships would pin a
	// test for something that is gone.
	for id := range implementationEvidence {
		if !byID[id] {
			t.Errorf("the evidence list names %s, which the registry no longer ships", id)
		}
	}
}

var requiredNameLine = regexp.MustCompile(`^[ \t]+'([^'$]+)'$`)

func requiredTestNames(t *testing.T) map[string]bool {
	t.Helper()
	raw, err := os.ReadFile(repoPath(t, ".github", "workflows",
		"tei-postgres-unrun-suites-ci.yml"))
	if err != nil {
		t.Fatalf("cannot read the postgres workflow: %v", err)
	}
	out := map[string]bool{}
	inList := false
	for _, line := range strings.Split(string(raw), "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "required=(") {
			inList = true
			continue
		}
		if inList && trimmed == ")" {
			break
		}
		if !inList {
			continue
		}
		if m := requiredNameLine.FindStringSubmatch(line); m != nil {
			out[m[1]] = true
		}
	}
	return out
}

var (
	funcDecl      = regexp.MustCompile(`(?m)^func (Test[A-Za-z0-9_]+)\(`)
	realDBMarkers = []string{
		"TEI_VIEW_PG_DSN",
		"referenceDayRowSetFixture(",
		"orderSubmitTestDSN(",
		"openOrderFixtureDB(",
		"referenceDayRowSet(",
	}
)

// realDatabaseTestNames reports which tests read a real database. A test
// declares that by setting the DSN the shipped CLI reads, or by calling one of
// the shared fixture helpers that open a PostgreSQL connection.
func realDatabaseTestNames(t *testing.T) map[string]bool {
	t.Helper()
	out := map[string]bool{}
	for _, root := range []string{repoPath(t, "cmd"), repoPath(t, "internal")} {
		err := filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
			if err != nil || info.IsDir() || !strings.HasSuffix(path, "_test.go") {
				return nil
			}
			body, readErr := os.ReadFile(path)
			if readErr != nil {
				return nil
			}
			text := string(body)
			for _, marker := range realDBMarkers {
				if strings.Contains(text, marker) {
					for _, m := range funcDecl.FindAllStringSubmatch(text, -1) {
						out[m[1]] = true
					}
					return nil
				}
			}
			return nil
		})
		if err != nil {
			t.Fatalf("cannot walk %s: %v", root, err)
		}
	}
	return out
}

// repoPath resolves a path from the repository root. This package lives at
// internal/semantic/validationeval/shippedcoverage, which is four levels below
// the root, so the test process runs with that directory as its working
// directory and needs four ".." steps.
func repoPath(t *testing.T, parts ...string) string {
	t.Helper()
	base := filepath.Join("..", "..", "..", "..")
	return filepath.Join(append([]string{base}, parts...)...)
}
