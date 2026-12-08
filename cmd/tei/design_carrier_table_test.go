package main

import (
	"encoding/json"
	"regexp"
	"strings"
	"testing"
)

// Projections differ in whether they report `modelFingerprint` (which version was read)
// and `structuralOk` (whether the structure is ok). §34.8 is the table; nothing listed
// these before, so a consumer guessed. This test pins the table to the runtime.

// fingerprintAndStructuralOkCarriers is §34.8's table, encoded so it can be checked.
var fingerprintCarriers = map[string]bool{
	"validate": true, "crud-snapshot": true, "crud-gaps": true,
	"crud-cell": true, "obligations": true,
}

var structuralOkCarriers = map[string]bool{
	"crud": true, "crud-snapshot": true, "crud-gaps": true,
	"crud-cell": true, "obligations": true, "impact": true,
}

// measuredProjectionArgs returns the invocation for each projection in §34.8's table.
func measuredProjectionArgs(t *testing.T) map[string][]string {
	t.Helper()
	fp := modelFingerprintOf(t, selfModelPath)
	return map[string][]string{
		"validate":        {"validate", "-model", selfModelPath},
		"crud":            {"crud", "-model", selfModelPath},
		"crud-snapshot":   {"crud-snapshot", "-model", selfModelPath},
		"crud-gaps":       {"crud-gaps", "-model", selfModelPath},
		"crud-cell":       {"crud-cell", "-model", selfModelPath, "-expected-fingerprint", fp, "-function", "validate", "-data", "validationReport"},
		"cross-reference": {"cross-reference", "-model", selfModelPath},
		"diff":            {"diff", "-before", selfModelPath, "-after", selfModelPath},
		"obligations":     {"obligations", "-model", selfModelPath},
		"impact":          {"impact", "-model", selfModelPath, "-subject-kind", "data", "-subject-id", "validationReport"},
		"merge":           {"merge", "-base", selfModelPath, "-ours", selfModelPath, "-theirs", selfModelPath},
		"history":         {"history", "-model", selfModelPath},
	}
}

// §34.8 states the two carrier counts and names the projections that lack structuralOk.
func TestDesignDocStatesTheCarrierTable(t *testing.T) {
	section := thirtyFourEight(t)

	for _, need := range []struct {
		text string
		why  string
	}{
		{"`modelFingerprint` は5投影", "the fingerprint carrier count must be stated"},
		{"`structuralOk` は6投影", "the structuralOk carrier count must be stated"},
		{"`cross-reference`・`diff`・`merge`・`history`", "the projections lacking structuralOk must be named"},
	} {
		if !strings.Contains(section, need.text) {
			t.Errorf("§34.8 does not contain %q (%s)", need.text, need.why)
		}
	}
}

// And the table matches what each projection actually emits.
func TestFingerprintAndStructuralOkCarriersMatchTheRuntime(t *testing.T) {
	args := measuredProjectionArgs(t)

	for name, cmdArgs := range args {
		result := decodeAuthorityResult(t, cmdArgs...)

		_, hasFP := result["modelFingerprint"]
		if want := fingerprintCarriers[name]; want != hasFP {
			t.Errorf("%q: §34.8 says modelFingerprint=%v; the response has it=%v (update §34.8)", name, want, hasFP)
		}

		_, hasSO := result["structuralOk"]
		if want := structuralOkCarriers[name]; want != hasSO {
			t.Errorf("%q: §34.8 says structuralOk=%v; the response has it=%v (update §34.8)", name, want, hasSO)
		}
	}
}

// thirtyFourEight returns §34.8.
func thirtyFourEight(t *testing.T) string {
	t.Helper()
	text := readFileOrFail(t, designDocPath)
	start := strings.Index(text, "### 34.8 ")
	if start < 0 {
		t.Fatalf("the design doc has no §34.8")
	}
	end := strings.Index(text[start:], "### 34.7 ")
	if end < 0 {
		t.Fatalf("§34.8 has no end marker")
	}
	return text[start : start+end]
}

var _ = json.Marshal
var _ = regexp.MustCompile
