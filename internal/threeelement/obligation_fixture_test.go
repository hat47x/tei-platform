package threeelement

import (
	"encoding/json"
	"os"
	"sort"
	"testing"
)

// #4134 P0-B asks that a small fixed dataset establish the obligations a model
// states, with positive rows and rows that violate exactly one declaration, and
// with expectations independent of the generator.
//
// The expectations live in testdata/three-element/obligation-fixture/expected.json
// and were written by hand from the method contract's meaning of an obligation.
// They are not produced by DiscoverObligations: the test reads them and compares
// both directions, so a model edit that adds or drops an obligation is reported as
// an expectation mismatch rather than silently followed.

const obligationFixtureDir = "../../testdata/three-element/obligation-fixture"

// fixtureExpected is the hand-written expectation document.
type fixtureExpected struct {
	About       string                      `json:"about"`
	Obligations []Obligation                `json:"obligations"`
	Positive    map[string][]map[string]any `json:"positiveCases"`
	Violations  []struct {
		ID       string `json:"id"`
		About    string `json:"about"`
		Violates struct {
			Kind      string `json:"kind"`
			SubjectID string `json:"subjectId"`
		} `json:"violates"`
		Rows []map[string]any `json:"rows"`
	} `json:"violations"`
}

func loadObligationFixture(t *testing.T) (ThreeElementModel, fixtureExpected) {
	t.Helper()
	raw, err := os.ReadFile(obligationFixtureDir + "/model.json")
	if err != nil {
		t.Fatalf("read fixture model: %v", err)
	}
	model, err := DecodeModel(raw)
	if err != nil {
		t.Fatalf("the fixture model is not admissible: %v", err)
	}
	raw, err = os.ReadFile(obligationFixtureDir + "/expected.json")
	if err != nil {
		t.Fatalf("read expectation: %v", err)
	}
	var expected fixtureExpected
	if err := json.Unmarshal(raw, &expected); err != nil {
		t.Fatalf("decode expectation: %v", err)
	}
	return model, expected
}

// obligationRow renders one obligation as a comparable string. The claim text is
// not part of the key: it is prose, and the two sides are allowed to word it
// differently as long as the declaration and the detail agree.
func obligationRow(o Obligation) string {
	return o.Kind + "|" + o.Status + "|" + o.SubjectKind + "|" + o.SubjectID + "|" + o.Detail
}

// The fixture states exactly the obligations written down in expected.json. The
// comparison is both ways: a stated obligation the expectation does not name is as
// much a mismatch as an expected one the model does not state.
func TestObligationFixtureMatchesTheHandWrittenExpectation(t *testing.T) {
	model, expected := loadObligationFixture(t)
	if len(expected.Obligations) == 0 {
		t.Fatalf("the expectation names no obligation")
	}

	report := DiscoverObligations(model)
	if diff := obligationDiff(report.Obligations, expected.Obligations); len(diff) > 0 {
		t.Errorf("the projection and the hand-written expectation disagree: %v", diff)
	}
}

// obligationDiff renders the differences between a projection and the hand-written
// expectation in both directions. It is the single comparison both the positive
// case and the mutation controls use, so a mutant is only claimed detected when it
// fails the same check the real implementation passes.
func obligationDiff(got, want []Obligation) []string {
	gotRows := map[string]bool{}
	for _, obligation := range got {
		gotRows[obligationRow(obligation)] = true
	}
	wantRows := map[string]bool{}
	for _, obligation := range want {
		wantRows[obligationRow(obligation)] = true
	}

	var diff []string
	for row := range gotRows {
		if !wantRows[row] {
			diff = append(diff, "only-stated:"+row)
		}
	}
	for row := range wantRows {
		if !gotRows[row] {
			diff = append(diff, "only-expected:"+row)
		}
	}
	sort.Strings(diff)
	return diff
}

// A Data element with no declared key obliges nothing. The fixture's `orphan`
// element exists for this: it must not appear in any obligation.
func TestObligationFixtureOrphanObligesNothing(t *testing.T) {
	model, _ := loadObligationFixture(t)
	report := DiscoverObligations(model)
	// The loop must have something to iterate. The shipped fixture states ten
	// obligations; if an edit took them all away, the absence of an `orphan`
	// obligation below would prove nothing.
	if len(report.Obligations) == 0 {
		t.Fatalf("the fixture states no obligation, so this test cannot show anything is absent")
	}
	for _, obligation := range report.Obligations {
		if obligation.SubjectID == "orphan" {
			t.Fatalf("an element with no declared key produced %q", obligation.Kind)
		}
	}
	// And the fixture still has other keyed elements, so `orphan` is genuinely the
	// unkeyed one rather than the only element.
	keyed := false
	for _, obligation := range report.Obligations {
		if obligation.SubjectID == "customer" || obligation.SubjectID == "order" {
			keyed = true
		}
	}
	if !keyed {
		t.Fatalf("the fixture states no obligation on a keyed element, so `orphan` is not " +
			"distinguishable from everything else being empty")
	}
}

// A manual activity obliges nothing: the contract keeps it as a legitimate
// element that names no Function.
func TestObligationFixtureManualActivityObligesNothing(t *testing.T) {
	model, _ := loadObligationFixture(t)
	report := DiscoverObligations(model)
	// Same guard: the loop below must have something to reject.
	if len(report.Obligations) == 0 {
		t.Fatalf("the fixture states no obligation, so this test cannot show anything is absent")
	}
	for _, obligation := range report.Obligations {
		if obligation.Kind == ObligationActivityResolves && obligation.Detail == "" {
			t.Fatalf("an activity obligation has no Function: %+v", obligation)
		}
	}
	// The linked activity must still be reported: the exclusion above is about the
	// manual one, not about activities in general.
	if !hasObligation(report, ObligationActivityResolves, ObligationStated, "business", "desk", "placeOrder") {
		t.Errorf("the linked activity is not reported: %v", obligationKeys(report))
	}
}

// Every positive case satisfies the declarations it is about: key rows are unique
// and present. This is checked here rather than against the generator, so the
// fixture is a fact about the data, not about the code.
func TestObligationFixturePositiveCasesSatisfyTheDeclarations(t *testing.T) {
	_, expected := loadObligationFixture(t)
	if len(expected.Positive) == 0 {
		t.Fatalf("the expectation has no positive cases")
	}

	for dataID, rows := range expected.Positive {
		seen := map[string]bool{}
		for _, row := range rows {
			// A positive case must carry every declared key value.
			for _, obligation := range expected.Obligations {
				if obligation.Kind != ObligationKeyPresent || obligation.SubjectID != dataID {
					continue
				}
				value, ok := row[obligation.Detail]
				if !ok || value == nil {
					t.Errorf("%s: a positive row omits key %q", dataID, obligation.Detail)
				}
			}
			// Uniqueness: the key tuple must not repeat.
			key := ""
			for _, obligation := range expected.Obligations {
				if obligation.Kind != ObligationKeyUnique || obligation.SubjectID != dataID {
					continue
				}
				for _, attr := range splitComma(obligation.Detail) {
					key += "|" + toComparable(row[attr])
				}
			}
			if key != "" {
				if seen[key] {
					t.Errorf("%s: two positive rows share the key %s", dataID, key)
				}
				seen[key] = true
			}
		}
	}
}

// Each violation breaks exactly one declaration. A case that broke two would not
// discriminate: a mutant that only loses one check would still be caught by the
// other, and the case would not say which obligation it refutes.
func TestObligationFixtureViolationsBreakOneDeclarationEach(t *testing.T) {
	_, expected := loadObligationFixture(t)
	if len(expected.Violations) == 0 {
		t.Fatalf("the expectation has no violation cases")
	}
	for _, violation := range expected.Violations {
		if violation.ID == "" || violation.About == "" {
			t.Errorf("a violation case has no id or explanation: %+v", violation)
		}
		if violation.Violates.Kind == "" || violation.Violates.SubjectID == "" {
			t.Errorf("%s: does not name the obligation it violates", violation.ID)
		}
		if len(violation.Rows) == 0 {
			t.Errorf("%s: has no rows", violation.ID)
		}
		// The named obligation must be one the fixture actually states.
		found := false
		for _, obligation := range expected.Obligations {
			if obligation.Kind == violation.Violates.Kind &&
				obligation.SubjectID == violation.Violates.SubjectID {
				found = true
			}
		}
		if !found {
			t.Errorf("%s: names %q on %q, which the fixture does not state",
				violation.ID, violation.Violates.Kind, violation.Violates.SubjectID)
		}
	}
}

// splitComma splits a composite-key detail.
func splitComma(value string) []string {
	var out []string
	start := 0
	for i := 0; i <= len(value); i++ {
		if i == len(value) || value[i] == ',' {
			if i > start {
				out = append(out, value[start:i])
			}
			start = i + 1
		}
	}
	return out
}

// toComparable renders a JSON value so two rows can be compared on one key.
func toComparable(value any) string {
	if value == nil {
		return "<absent>"
	}
	if text, ok := value.(string); ok {
		return text
	}
	encoded, err := json.Marshal(value)
	if err != nil {
		return "<unencodable>"
	}
	return string(encoded)
}
