package main

import (
	"strings"
	"testing"
)

// Every three-element projection's RESULT-level schemaVersion names a version in the
// `tei.three-element.<name>/v0` family (the envelope's versions are
// `tei.cli.three-element.<name>/v0`, a different prefix). One projection spelled it
// `tei.threeelement.` — missing the hyphen — and a test asserted the misspelling as
// correct, so nothing caught it. A consumer grouping versions by prefix would treat
// that one response as belonging to a different product.
//
// This pins the family: every result version starts with `tei.three-element.`.

// resultVersionHarvest runs the projections and returns their result-level versions.
func resultVersionHarvest(t *testing.T) map[string]string {
	t.Helper()
	fp := modelFingerprintOf(t, selfModelPath)

	runs := map[string][]string{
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

	out := map[string]string{}
	for name, args := range runs {
		result := decodeAuthorityResult(t, args...)
		version, _ := result["schemaVersion"].(string)
		out[name] = version
	}
	return out
}

// Every result-level version belongs to the `tei.three-element.` family.
func TestEveryResultVersionSharesTheFamilyPrefix(t *testing.T) {
	for name, version := range resultVersionHarvest(t) {
		if version == "" {
			t.Errorf("%q wrote no result-level schemaVersion", name)
			continue
		}
		if !strings.HasPrefix(version, "tei.three-element.") {
			t.Errorf("%q result schemaVersion = %q; every three-element result version must start with \"tei.three-element.\"", name, version)
		}
		if !strings.HasSuffix(version, "/v0") {
			t.Errorf("%q result schemaVersion = %q; every version must carry a /v0 suffix", name, version)
		}
	}
}

// And the envelope versions use the separate `tei.cli.three-element.` family.
func TestEveryEnvelopeVersionSharesTheCLIPrefix(t *testing.T) {
	fp := modelFingerprintOf(t, selfModelPath)
	runs := map[string][]string{
		"validate":  {"validate", "-model", selfModelPath},
		"crud-gaps": {"crud-gaps", "-model", selfModelPath},
		"history":   {"history", "-model", selfModelPath},
		"crud-cell": {"crud-cell", "-model", selfModelPath, "-expected-fingerprint", fp, "-function", "validate", "-data", "validationReport"},
	}

	for name, args := range runs {
		result := decodeAuthorityResult(t, args...)
		_ = result
		// The envelope version is not in `result`; it is a sibling key. Read it by
		// running the raw command again.
		raw := runThreeElementRaw(t, args...)
		if !strings.Contains(string(raw), `"schemaVersion":"tei.cli.three-element.`) {
			t.Errorf("%q envelope does not carry a tei.cli.three-element. version", name)
		}
	}
}
