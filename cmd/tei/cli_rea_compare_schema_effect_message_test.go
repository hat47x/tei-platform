package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/reacandidate"
)

// One sentence used to cover two different defects: "unsupported candidate set
// schema or effect". It told a caller neither which of the two was wrong nor what
// the accepted value was, so telling them apart meant reading the source (#6578).
// These two are now separate, and each names the value it read and the value it
// expects.
func TestThreeElementREACompareNamesSchemaAndEffectSeparately(t *testing.T) {
	dir := t.TempDir()
	beforePath := filepath.Join(dir, "before.json")
	afterPath := filepath.Join(dir, "after.json")
	valid := comparisonCLICandidateSet("attempt-old", "edge-1")
	writeComparisonCLICandidateSet(t, beforePath, valid)

	for _, tc := range []struct {
		name  string
		value reacandidate.CandidateSet
		want  []string
	}{
		{
			name: "schema",
			value: func() reacandidate.CandidateSet {
				v := valid
				v.SchemaVersion = "tei.rea.candidate-set/v999"
				v.Fingerprint = reacandidate.SetFingerprint(v)
				return v
			}(),
			// Both the value read and the value expected, and not the effect.
			want: []string{`"tei.rea.candidate-set/v999"`, `"tei.rea.candidate-set/v0"`},
		},
		{
			name: "effect",
			value: func() reacandidate.CandidateSet {
				v := valid
				v.Effect = "write"
				v.Fingerprint = reacandidate.SetFingerprint(v)
				return v
			}(),
			// Both the value read and the value expected, and not the schema.
			want: []string{`"write"`, `"read-only"`},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			writeComparisonCLICandidateSet(t, afterPath, tc.value)
			exit, response := runComparisonCLI(t, beforePath, afterPath)
			if exit != 2 || response.OK || response.Error == nil ||
				response.Error.Code != "AFTER_CANDIDATE_SET_INVALID" {
				t.Fatalf("invalid input accepted: exit=%d response=%+v", exit, response)
			}
			message := response.Error.Message
			for _, want := range tc.want {
				if !strings.Contains(message, want) {
					t.Errorf("the refusal does not name %s: %s", want, message)
				}
			}
			if strings.Contains(message, "unsupported candidate set schema or effect") {
				t.Errorf("the two members are still one sentence: %s", message)
			}
		})
	}
}

// The message must name what the caller actually passed, so a caller who piped
// the CLI stdout instead of the bare set can see the difference.
func TestThreeElementREACompareNamesTheSchemaItReadFromCallerOutput(t *testing.T) {
	dir := t.TempDir()
	beforePath := filepath.Join(dir, "before.json")
	afterPath := filepath.Join(dir, "after.json")
	valid := comparisonCLICandidateSet("attempt-old", "edge-1")
	writeComparisonCLICandidateSet(t, beforePath, valid)

	// The shape `three-element rea-candidates` writes to stdout.
	if err := os.WriteFile(afterPath, []byte(
		`{"schemaVersion":"tei.cli.three-element.rea-candidates/v0","ok":true,"result":{"schemaVersion":"tei.rea.candidate-set/v0"}}`),
		0o600); err != nil {
		t.Fatal(err)
	}
	exit, response := runComparisonCLI(t, beforePath, afterPath)
	if exit != 2 || response.Error == nil ||
		response.Error.Code != "AFTER_CANDIDATE_SET_INVALID" {
		t.Fatalf("CLI stdout accepted as a candidate set: exit=%d response=%+v", exit, response)
	}
	// Naming the outer schema is what distinguishes "you passed my envelope" from
	// "you passed some other document".
	if !strings.Contains(response.Error.Message, "tei.cli.three-element.rea-candidates/v0") {
		t.Errorf("the refusal does not name the schema it read: %s", response.Error.Message)
	}
}
