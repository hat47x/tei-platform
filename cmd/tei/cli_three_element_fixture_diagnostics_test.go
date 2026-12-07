package main

import (
	"bytes"
	"encoding/json"
	"testing"
)

// Both shipped fixtures must stay free of diagnostics. The self-model has a test for
// that; order-system — the fixture every example in the getting-started guide runs —
// has none. New warnings are exactly the way a shipped fixture goes from clean to
// noisy without anyone noticing: PR #6505 and #6548 each added a cross-reference
// warning, and neither fixture noticed because nothing checked.
//
// This expectation pins both fixtures at zero diagnostics, so a new warning that fires
// on a shipped model is a test failure with the code named.

// validateEnvelope returns the decoded validate result for a fixture.
type validateEnvelope struct {
	OK          bool `json:"ok"`
	ErrorCount  int  `json:"errorCount"`
	WarnCount   int  `json:"warningCount"`
	InfoCount   int  `json:"infoCount"`
	Diagnostics []struct {
		Code     string `json:"code"`
		Severity string `json:"severity"`
	} `json:"diagnostics"`
}

// runValidateOn returns the validate result for a fixture.
func runValidateOn(t *testing.T, fixture string) validateEnvelope {
	t.Helper()
	var out bytes.Buffer
	exit, err := runThreeElementCommand([]string{"validate", "-model", fixture}, &out)
	if err != nil {
		t.Fatalf("validate %s: %v", fixture, err)
	}
	if exit != 0 {
		t.Fatalf("validate %s exited %d: %s", fixture, exit, out.String())
	}
	var envelope struct {
		Result validateEnvelope `json:"result"`
	}
	if err := json.Unmarshal(out.Bytes(), &envelope); err != nil {
		t.Fatalf("decode validate %s: %v", fixture, err)
	}
	return envelope.Result
}

// Both shipped fixtures are structurally clean: no errors and no warnings.
func TestShippedFixturesValidateWithoutDiagnostics(t *testing.T) {
	for _, fixture := range []struct {
		name string
		path string
	}{
		{"order-system", "../../testdata/three-element/order-system/model.json"},
		{"tei-self-model", "../../testdata/three-element/tei-self-model/model.json"},
	} {
		t.Run(fixture.name, func(t *testing.T) {
			report := runValidateOn(t, fixture.path)

			if !report.OK {
				t.Errorf("%s: validate reports ok=false", fixture.name)
			}
			if report.ErrorCount != 0 {
				t.Errorf("%s: %d error(s)", fixture.name, report.ErrorCount)
			}
			if report.WarnCount != 0 {
				var codes []string
				for _, diagnostic := range report.Diagnostics {
					if diagnostic.Severity == "warning" {
						codes = append(codes, diagnostic.Code)
					}
				}
				t.Errorf("%s: %d warning(s) %v; a shipped fixture must stay clean, so either the fixture or the check that warns is wrong",
					fixture.name, report.WarnCount, codes)
			}
		})
	}
}

// The fixtures' own fingerprints are stable, so a change to either model is a
// deliberate edit rather than an accident while editing a neighbour.
func TestShippedFixturesHaveStableFingerprints(t *testing.T) {
	want := map[string]string{
		"order-system":   "sha256:d790bf3f67343cc5866d05dbe31e288e9755d04b4fb516aa3f5f5d4fe0ac9f2e",
		"tei-self-model": "sha256:27a84a2ca9c49a2fed38b58910d6c02c354ff13b7b1828482d947c740ad74cb1",
	}
	for name, path := range map[string]string{
		"order-system":   "../../testdata/three-element/order-system/model.json",
		"tei-self-model": "../../testdata/three-element/tei-self-model/model.json",
	} {
		var out bytes.Buffer
		exit, err := runThreeElementCommand([]string{"validate", "-model", path}, &out)
		if err != nil || exit != 0 {
			t.Fatalf("validate %s: exit=%d err=%v", name, exit, err)
		}
		var envelope struct {
			Result struct {
				ModelFingerprint string `json:"modelFingerprint"`
			} `json:"result"`
		}
		if err := json.Unmarshal(out.Bytes(), &envelope); err != nil {
			t.Fatalf("decode %s: %v", name, err)
		}
		if envelope.Result.ModelFingerprint != want[name] {
			t.Errorf("%s fingerprint = %s, want %s; if the model was edited deliberately, update this expectation",
				name, envelope.Result.ModelFingerprint, want[name])
		}
	}
}
