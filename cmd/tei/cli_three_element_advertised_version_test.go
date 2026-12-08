package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"tei/internal/threeelement"
)

// The discovery record advertises each subcommand's `output` schema version, and
// TestAdvertisedSubcommandOutputsAreTheDocumentedVersions pins it to a hand-written
// table. That test compares the table to a second table. This one compares the
// ADVERTISED version to the version the subcommand actually writes, so a subcommand
// whose response version changes cannot leave a stale advertisement behind.

// advertisedEnvelopeVersion returns the `output` the discovery record advertises.
func advertisedEnvelopeVersion(t *testing.T, subcommand string) string {
	t.Helper()
	for _, sub := range advertisedSubcommands(t) {
		if sub.Name == subcommand {
			return sub.Output
		}
	}
	t.Fatalf("the discovery record has no subcommand %q", subcommand)
	return ""
}

// runThreeElementEnvelopeVersion runs a subcommand and returns the schemaVersion it
// wrote in its envelope.
func runThreeElementEnvelopeVersion(t *testing.T, args ...string) string {
	t.Helper()
	var out bytes.Buffer
	exit, err := runThreeElementCommand(args, &out)
	if err != nil {
		t.Fatalf("%v: %v", args, err)
	}
	if exit != 0 {
		t.Fatalf("%v exited %d: %s", args, exit, out.String())
	}
	var envelope struct {
		SchemaVersion string `json:"schemaVersion"`
	}
	if err := json.Unmarshal(out.Bytes(), &envelope); err != nil {
		t.Fatalf("%v produced invalid JSON: %v", args, err)
	}
	if envelope.SchemaVersion == "" {
		t.Fatalf("%v wrote no schemaVersion", args)
	}
	return envelope.SchemaVersion
}

// reaEvidencePath already exists for the ok-scope tests; reuse it. The rea commands
// need evidence, so a fixture is written once per subtest.
func TestAdvertisedVersionsAreTheWrittenOnes(t *testing.T) {
	fixture := selfModelPath

	for _, tc := range []struct {
		subcommand string
		args       []string
	}{
		{"dev-check", []string{"dev-check", "-model", fixture}},
		{"check-rows", []string{"check-rows", "-model", fixture}},
		{"test-data", []string{"test-data", "-model", fixture}},
		{"diagnose-progress", []string{"diagnose-progress", "-before", fixture, "-after", fixture}},
		{"diagnose", []string{"diagnose", "-model", fixture}},
		{"validate", []string{"validate", "-model", fixture}},
		{"crud", []string{"crud", "-model", fixture}},
		{"crud-snapshot", []string{"crud-snapshot", "-model", fixture}},
		{"cross-reference", []string{"cross-reference", "-model", fixture}},
		{"diff", []string{"diff", "-before", fixture, "-after", fixture}},
		{"obligation-regression", []string{"obligation-regression", "-before", fixture, "-after", fixture}},
		{"obligations", []string{"obligations", "-model", fixture}},
		{"impact", []string{
			"impact", "-model", fixture,
			"-subject-id", "validationReport",
			"-subject-kind", threeelement.ImpactSubjectKindData,
		}},
		{"merge", []string{"merge", "-base", fixture, "-ours", fixture, "-theirs", fixture}},
		{"review-aggregate", []string{"review-aggregate", "-merge", mergeResponsePath(t)}},
		{"claims", []string{"claims", "-scope", claimScopePath(t)}},
		{"crud-cell", []string{
			"crud-cell", "-model", fixture,
			"-expected-fingerprint", modelFingerprintOf(t, fixture),
			"-function", "validate",
			"-data", "validationReport",
		}},
		{"rea-intake", []string{"rea-intake", "-evidence", reaEvidencePath(t)}},
		{"rea-candidates", []string{"rea-candidates", "-evidence", reaEvidencePath(t)}},
	} {
		t.Run(tc.subcommand, func(t *testing.T) {
			written := runThreeElementEnvelopeVersion(t, tc.args...)
			advertised := advertisedEnvelopeVersion(t, tc.subcommand)
			if advertised != written {
				t.Fatalf("%s advertises %q but writes %q", tc.subcommand, advertised, written)
			}
		})
	}

	// rea-compare needs two candidate sets; build them from the same evidence.
	t.Run("rea-compare", func(t *testing.T) {
		dir := t.TempDir()
		before := buildCandidateSet(t, dir, "before")
		after := buildCandidateSet(t, dir, "after")
		written := runThreeElementEnvelopeVersion(t, "rea-compare", "-before", before, "-after", after)
		advertised := advertisedEnvelopeVersion(t, "rea-compare")
		if advertised != written {
			t.Fatalf("rea-compare advertises %q but writes %q", advertised, written)
		}
	})
}

// modelFingerprintOf returns the model fingerprint validate computes for a fixture.
func modelFingerprintOf(t *testing.T, fixture string) string {
	t.Helper()
	var out bytes.Buffer
	exit, err := runThreeElementCommand([]string{"validate", "-model", fixture}, &out)
	if err != nil || exit != 0 {
		t.Fatalf("validate %s: exit=%d err=%v", fixture, exit, err)
	}
	var envelope struct {
		Result struct {
			ModelFingerprint string `json:"modelFingerprint"`
		} `json:"result"`
	}
	if err := json.Unmarshal(out.Bytes(), &envelope); err != nil {
		t.Fatalf("decode validate: %v", err)
	}
	if envelope.Result.ModelFingerprint == "" {
		t.Fatalf("validate produced no fingerprint")
	}
	return envelope.Result.ModelFingerprint
}

// buildCandidateSet writes a typed candidate set from the shared evidence fixture
// and returns its path.
func buildCandidateSet(t *testing.T, dir, name string) string {
	t.Helper()
	evidence := reaEvidencePath(t)
	output := dir + "/" + name + ".json"
	var out bytes.Buffer
	exit, err := runThreeElementCommand([]string{
		"rea-candidates", "-evidence", evidence, "-output", output,
	}, &out)
	if err != nil || exit != 0 {
		t.Fatalf("rea-candidates for %s: exit=%d err=%v body=%s", name, exit, err, out.String())
	}
	if !strings.Contains(out.String(), `"candidateOutputWritten":true`) {
		t.Fatalf("rea-candidates for %s did not write the set: %s", name, out.String())
	}
	return output
}
