package main

import (
	"regexp"
	"strings"
	"testing"
)

// `notCovered` tells a consumer what a projection does not judge. `notCoveredReasons`
// says WHICH KIND of limit each value is — the implementation separates it precisely
// so a reader cannot flatten four different kinds into one weak claim (#6228).
//
// Only `validate` carries the reasons: crud-gaps / obligations / impact emit
// `notCovered` with no companion. The CLI contract mentioned notCoveredReasons only
// inside validate's field list and never said the others lack it, so a consumer could
// assume every notCovered list explains itself.
//
// §34.9 is the table; this file pins it to the runtime.

// notCoveredReasonsCarriers is §34.9's table, encoded so it can be checked.
var notCoveredReasonsCarriers = map[string]bool{
	"validate":    true,
	"crud-gaps":   false,
	"obligations": false,
	"impact":      false,
}

// The design doc must state the split in so many words.
func TestDesignDocStatesNotCoveredReasonsSplit(t *testing.T) {
	section := thirtyFourNine(t)

	for _, need := range []struct {
		text string
		why  string
	}{
		{"`notCoveredReasons` を持つのは `validate` だけ", "the carrier must be named as validate-only"},
		{"`crud-gaps`", "the projections lacking reasons must be named"},
		{"`obligations`", "the projections lacking reasons must be named"},
		{"`impact`", "the projections lacking reasons must be named"},
		{"3投影では、値は分かるが「なぜ判定しないか」の種類は分からない", "the consequence must be stated"},
	} {
		if !strings.Contains(section, need.text) {
			t.Errorf("§34.9 does not contain %q (%s)", need.text, need.why)
		}
	}

	// The TABLE is the per-projection statement; the prose alone let a row say the
	// opposite and still pass (found by mutation). Each projection's row must carry
	// the right "no reasons" cell.
	for name, carries := range notCoveredReasonsCarriers {
		row := regexp.MustCompile("\\| \\`" + regexp.QuoteMeta(name) + "\\` \\| [^\\n]*").FindString(section)
		if row == "" {
			t.Errorf("§34.9 has no table row for %q", name)
			continue
		}
		if carries {
			continue // validate's row says あり; the runtime check covers it
		}
		if !strings.Contains(row, "**なし**") {
			t.Errorf("§34.9's row for %q does not say it lacks notCoveredReasons; row reads: %s", name, row)
		}
	}
}

// And the split matches the runtime, in both directions.
func TestNotCoveredReasonsAreCarriedByValidateOnly(t *testing.T) {
	fp := modelFingerprintOf(t, selfModelPath)

	runs := map[string][]string{
		"validate":    {"validate", "-model", selfModelPath},
		"crud-gaps":   {"crud-gaps", "-model", selfModelPath},
		"obligations": {"obligations", "-model", selfModelPath},
		"impact":      {"impact", "-model", selfModelPath, "-subject-kind", "data", "-subject-id", "validationReport"},
	}
	_ = fp

	for name, args := range runs {
		result := decodeAuthorityResult(t, args...)

		// Every one of these four carries notCovered — that is the premise.
		nc, hasNotCovered := result["notCovered"].([]any)
		if !hasNotCovered || len(nc) == 0 {
			t.Errorf("%q no longer emits notCovered; §34.9's premise changed", name)
			continue
		}

		_, hasReasons := result["notCoveredReasons"]
		if want := notCoveredReasonsCarriers[name]; want != hasReasons {
			t.Errorf("%q: §34.9 says notCoveredReasons=%v; the response has it=%v (update §34.9)", name, want, hasReasons)
		}
	}
}

// When reasons ARE present, each reason's `value` names a member of notCovered and
// its `reason` is one of the three closed kinds.
func TestValidateNotCoveredReasonsMatchTheirValues(t *testing.T) {
	result := decodeAuthorityResult(t, "validate", "-model", selfModelPath)

	values, _ := result["notCovered"].([]any)
	if len(values) == 0 {
		t.Fatalf("validate emitted no notCovered")
	}
	inNotCovered := map[string]bool{}
	for _, raw := range values {
		if v, ok := raw.(string); ok {
			inNotCovered[v] = true
		}
	}

	reasons, ok := result["notCoveredReasons"].([]any)
	if !ok || len(reasons) == 0 {
		t.Fatalf("validate emitted no notCoveredReasons")
	}
	closed := map[string]bool{"not-representable": true, "not-judged": true, "partially-judged": true}

	for _, raw := range reasons {
		entry, ok := raw.(map[string]any)
		if !ok {
			t.Fatalf("notCoveredReasons entry is not an object: %v", raw)
		}
		value, _ := entry["value"].(string)
		reason, _ := entry["reason"].(string)
		if !inNotCovered[value] {
			t.Errorf("notCoveredReasons names %q, which is not in notCovered", value)
		}
		if !closed[reason] {
			t.Errorf("notCoveredReasons reason %q is not one of the three closed kinds", reason)
		}
	}
}

// thirtyFourNine returns §34.9.
func thirtyFourNine(t *testing.T) string {
	t.Helper()
	text := readFileOrFail(t, designDocPath)
	start := strings.Index(text, "### 34.9 ")
	if start < 0 {
		t.Fatalf("the design doc has no §34.9")
	}
	end := strings.Index(text[start:], "### 34.8 ")
	if end < 0 {
		t.Fatalf("§34.9 has no end marker")
	}
	return text[start : start+end]
}
