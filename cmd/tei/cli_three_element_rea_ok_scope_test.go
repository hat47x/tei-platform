package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"tei/internal/threeelement"
)

// The three rea subcommands share one envelope. Before this expectation none of
// them qualified its ok boolean, so a reader of ok:true could not tell that it
// means "a review packet was produced" and never "the evidence was accepted as
// meaning" or "an Owner decided". diff had the same gap (#6369).

// reaEvidencePath writes the shared intake fixture to a temp file and returns its
// path.
func reaEvidencePath(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "analysis.json")
	if err := os.WriteFile(path, reaIntakeFixture(t), 0o600); err != nil {
		t.Fatalf("write fixture: %v", err)
	}
	return path
}

// runThreeElementEnvelope runs a subcommand and returns the decoded envelope, so
// the test can inspect okScope beside ok.
func runThreeElementEnvelope(t *testing.T, args ...string) map[string]any {
	t.Helper()
	var out bytes.Buffer
	exit, err := runThreeElementCommand(args, &out)
	if err != nil {
		t.Fatalf("%v: %v", args, err)
	}
	if exit != 0 {
		t.Fatalf("%v exited %d: %s", args, exit, out.String())
	}
	var envelope map[string]any
	if err := json.Unmarshal(out.Bytes(), &envelope); err != nil {
		t.Fatalf("%v produced invalid JSON: %v", args, err)
	}
	return envelope
}

// rea-intake qualifies ok as a produced projection.
func TestThreeElementReaIntakeQualifiesItsOK(t *testing.T) {
	envelope := runThreeElementEnvelope(t, "rea-intake", "-evidence", reaEvidencePath(t))
	if envelope["ok"] != true {
		t.Fatalf("rea-intake did not succeed: %+v", envelope)
	}
	if envelope["okScope"] != threeelement.OKScopeProjectionProducedOnly {
		t.Fatalf("rea-intake okScope = %v, want %s: ok is then unbounded",
			envelope["okScope"], threeelement.OKScopeProjectionProducedOnly)
	}
}

// rea-candidates qualifies ok the same way.
func TestThreeElementReaCandidatesQualifiesItsOK(t *testing.T) {
	envelope := runThreeElementEnvelope(t, "rea-candidates", "-evidence", reaEvidencePath(t))
	if envelope["ok"] != true {
		t.Fatalf("rea-candidates did not succeed: %+v", envelope)
	}
	if envelope["okScope"] != threeelement.OKScopeProjectionProducedOnly {
		t.Fatalf("rea-candidates okScope = %v, want %s",
			envelope["okScope"], threeelement.OKScopeProjectionProducedOnly)
	}
}

// rea-compare qualifies ok the same way. It compares two candidate sets, so its
// comparison is evidence-derived rather than meaning-derived.
func TestThreeElementReaCompareQualifiesItsOK(t *testing.T) {
	dir := t.TempDir()
	evidence := filepath.Join(dir, "analysis.json")
	if err := os.WriteFile(evidence, reaIntakeFixture(t), 0o600); err != nil {
		t.Fatalf("write fixture: %v", err)
	}

	// Produce two typed candidate sets from the same evidence with distinct
	// evidence ids, so the comparison has entries.
	beforePath := filepath.Join(dir, "before.json")
	afterPath := filepath.Join(dir, "after.json")
	for path, evidenceID := range map[string]string{beforePath: "ev-before", afterPath: "ev-after"} {
		copied := filepath.Join(dir, evidenceID+".json")
		raw, err := os.ReadFile(evidence)
		if err != nil {
			t.Fatalf("read fixture: %v", err)
		}
		var decoded map[string]any
		if err := json.Unmarshal(raw, &decoded); err != nil {
			t.Fatalf("decode fixture: %v", err)
		}
		decoded["evidence_id"] = evidenceID
		encoded, err := json.Marshal(decoded)
		if err != nil {
			t.Fatalf("encode fixture: %v", err)
		}
		if err := os.WriteFile(copied, encoded, 0o600); err != nil {
			t.Fatalf("write fixture: %v", err)
		}
		envelope := runThreeElementEnvelope(t, "rea-candidates", "-evidence", copied, "-output", path)
		if envelope["okScope"] != threeelement.OKScopeProjectionProducedOnly {
			t.Fatalf("rea-candidates producing %s emitted okScope %v", path, envelope["okScope"])
		}
	}

	envelope := runThreeElementEnvelope(t, "rea-compare", "-before", beforePath, "-after", afterPath)
	if envelope["ok"] != true {
		t.Fatalf("rea-compare did not succeed: %+v", envelope)
	}
	if envelope["okScope"] != threeelement.OKScopeProjectionProducedOnly {
		t.Fatalf("rea-compare okScope = %v, want %s",
			envelope["okScope"], threeelement.OKScopeProjectionProducedOnly)
	}
}
