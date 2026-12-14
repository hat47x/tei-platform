package main

import (
	"encoding/json"
	"strings"
	"testing"
)

// Four three-element projections share `okScope: projection-produced-only` with the
// ones that DO carry `authorityLimits`, but they carry neither `authorityLimits` nor
// `notCovered`. Their limits exist only in Go doc comments (`CRUDSnapshotProjection`
// says "not a Source locator or an authorization to edit"), so a consumer reading only
// the JSON cannot see them.
//
// §34.7 lists the nine projections that DO emit limits. Nothing said which ones emit
// none, so a reader of the inventory could assume every projection carries them.
//
// This test pins the split: it fails if a projection silently STARTS or STOPS emitting
// `authorityLimits`, forcing whoever changes it to update §34.7 and the contract.

// projectionsWithoutAuthorityLimits is documented in §34.7's companion note.
var projectionsWithoutAuthorityLimits = map[string]bool{
	"crud":            true,
	"crud-snapshot":   true,
	"crud-cell":       true,
	"cross-reference": true,
}

// The §34.7 section must SAY which projections emit none, so a reader cannot assume
// the inventory is complete.
func TestAuthorityInventoryNamesTheProjectionsWithoutLimits(t *testing.T) {
	section := authorityInventorySection(t)

	// The section must say, in so many words, that some projections emit none.
	if !strings.Contains(section, "返さない投影") &&
		!strings.Contains(section, "`authorityLimits`を持たない") {
		t.Errorf("§34.7 does not state which projections emit no authorityLimits")
	}
	for name := range projectionsWithoutAuthorityLimits {
		if !strings.Contains(section, "`"+name+"`") {
			t.Errorf("§34.7 does not name the limit-free projection %q", name)
		}
	}
}

// And the split matches the runtime: each named projection really emits none, and
// `validate` (which does emit them) is not among them.
func TestProjectionsWithoutAuthorityLimitsMatchTheRuntime(t *testing.T) {
	result := runValidate(t)
	if limits, ok := result["authorityLimits"].([]any); !ok || len(limits) == 0 {
		t.Fatalf("validate stopped emitting authorityLimits; the split is stale")
	}

	for name := range projectionsWithoutAuthorityLimits {
		args := []string{name}
		switch name {
		case "crud-cell":
			fp := modelFingerprintOf(t, selfModelPath)
			args = append(args, "-model", selfModelPath,
				"-expected-fingerprint", fp,
				"-function", "validate", "-data", "validationReport")
		default:
			args = append(args, "-model", selfModelPath)
		}

		out := decodeAuthorityResult(t, args...)
		if limits, present := out["authorityLimits"]; present {
			t.Errorf("%q now emits authorityLimits (%d values); %s must be updated and this split re-measured",
				name, len(limits.([]any)), "§34.7")
		}
		// And nothing else describes the limits either.
		if nc, present := out["notCovered"]; present {
			t.Errorf("%q now emits notCovered (%v); the split is stale", name, nc)
		}
	}
}

var _ = json.Marshal
