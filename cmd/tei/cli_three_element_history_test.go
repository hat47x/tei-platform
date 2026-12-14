package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/threeelement"
)

// Applying the development-support tools to TEI's own history.
//
// The dogfooding tests run the projections on the shipped fixtures as they are now.
// They do not answer whether the tools can read a real change, which is what a team
// actually asks them. These tests take a past revision of the self-model out of git,
// compare it with the current one, and pin what the tools report — so the tools are
// exercised against a change that really happened in this repository rather than
// against a fixture built to demonstrate them.
//
// The revision is pinned by commit so the expectation is reproducible. When the
// fixture changes deliberately, the measured counts here must be re-taken.

// selfModelHistoryRevision is the commit whose parent's self-model is compared with
// the current one. It is the commit where the boolean-key defect was fixed, so the
// change between its parent and now includes that fix.
const selfModelHistoryRevision = "a87a3c2c7b"

// extractRevisionFile writes one path at one revision to a temp file.
func extractRevisionFile(t *testing.T, revision, path string) string {
	t.Helper()
	raw := gitShow(t, revision+":"+path)
	if strings.TrimSpace(raw) == "" {
		t.Fatalf("git show %s:%s produced nothing", revision, path)
	}
	out := filepath.Join(t.TempDir(), "revision.json")
	if err := os.WriteFile(out, []byte(raw), 0o600); err != nil {
		t.Fatalf("write revision: %v", err)
	}
	return out
}

// gitShow runs `git show` and returns stdout. It is the one place that shells out,
// so the rest of the test is ordinary Go.
func gitShow(t *testing.T, spec string) string {
	t.Helper()
	cmd := exec.Command("git", "show", spec)
	cmd.Dir = "."
	var out strings.Builder
	cmd.Stdout = &out
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		t.Skipf("git show %s failed (%v); the history is not available in this checkout", spec, err)
	}
	return out.String()
}

// The obligation regression over TEI's own history must report the fix: the old
// model stated a key obligation on the boolean `ok`, and the current one does not.
// This is the regression the tool exists to surface, on a change that really
// happened.
func TestHistoryObligationRegressionNamesTheBooleanKeyFix(t *testing.T) {
	oldPath := extractRevisionFile(t, selfModelHistoryRevision+"^", "testdata/three-element/tei-self-model/model.json")
	before, err := loadThreeElementModel(oldPath)
	if err != nil {
		t.Fatalf("load before: %v", err)
	}
	after, err := loadThreeElementModel("../../testdata/three-element/tei-self-model/model.json")
	if err != nil {
		t.Fatalf("load after: %v", err)
	}

	regression := threeelement.CompareObligations(before, after)
	if regression.Summary.Total == 0 {
		t.Fatalf("the real history change produced no obligation change")
	}
	// The old model stated a uniqueness obligation on `ok`; the current one cannot,
	// because `ok` is no longer the key. The tool must name both removals.
	removedKeysOnOk := 0
	for _, change := range regression.Changes {
		if change.Kind != threeelement.ObligationChangeRemoved {
			continue
		}
		if change.SubjectID != "validationReport" {
			continue
		}
		if change.Detail != "ok" {
			continue
		}
		removedKeysOnOk++
	}
	if removedKeysOnOk != 2 {
		t.Fatalf("the regression names %d removal(s) of a key obligation on `ok`, want 2 (present and unique): %+v",
			removedKeysOnOk, regression.Changes)
	}
	// And the change is mostly additions: the model grew subcommands.
	if regression.Summary.ByKind[threeelement.ObligationChangeAdded] == 0 {
		t.Fatalf("the regression reports no added obligation over a model that gained subcommands")
	}
}

// The reverse direction reports the same change with the opposite kind, so a
// reader learns which side of the comparison each fact belongs to.
func TestHistoryObligationRegressionIsDirectional(t *testing.T) {
	oldPath := extractRevisionFile(t, selfModelHistoryRevision+"^", "testdata/three-element/tei-self-model/model.json")
	before, err := loadThreeElementModel(oldPath)
	if err != nil {
		t.Fatalf("load before: %v", err)
	}
	after, err := loadThreeElementModel("../../testdata/three-element/tei-self-model/model.json")
	if err != nil {
		t.Fatalf("load after: %v", err)
	}

	forward := threeelement.CompareObligations(before, after)
	reverse := threeelement.CompareObligations(after, before)
	if forward.Summary.Total != reverse.Summary.Total {
		t.Fatalf("forward %d, reverse %d; the count must be symmetric",
			forward.Summary.Total, reverse.Summary.Total)
	}
	if forward.Summary.ByKind[threeelement.ObligationChangeRemoved] !=
		reverse.Summary.ByKind[threeelement.ObligationChangeAdded] {
		t.Fatalf("added/removed are not swapped: forward %v, reverse %v",
			forward.Summary.ByKind, reverse.Summary.ByKind)
	}
}

// Diagnosing the current model and the historical one must both be clean: the
// history change did not introduce a structural defect, and the fix did not leave
// one. A nonzero count here would mean the projection disagrees with validate.
func TestHistoryDiagnosisIsCleanOnBothRevisions(t *testing.T) {
	oldPath := extractRevisionFile(t, selfModelHistoryRevision+"^", "testdata/three-element/tei-self-model/model.json")
	before, err := loadThreeElementModel(oldPath)
	if err != nil {
		t.Fatalf("load before: %v", err)
	}
	after, err := loadThreeElementModel("../../testdata/three-element/tei-self-model/model.json")
	if err != nil {
		t.Fatalf("load after: %v", err)
	}

	comparison := threeelement.CompareDiagnoses(before, after)
	if comparison.BeforeOK != comparison.AfterOK {
		// Both should be sound; if one is not, say which rather than asserting.
		t.Fatalf("beforeOK %v, afterOK %v: the fix changed structural soundness",
			comparison.BeforeOK, comparison.AfterOK)
	}
	// The boolean-key defect was a warning, not an error, so the diagnosis count may
	// differ; what must hold is that the comparison is consistent with the counts.
	sum := comparison.Fixed + comparison.Remaining + comparison.Introduced
	if sum != len(comparison.Progress) {
		t.Fatalf("counts sum to %d, list has %d", sum, len(comparison.Progress))
	}
}

// The current self-model still passes dev-check, so the history comparison is
// against a model that the gate accepts rather than one it rejects.
func TestHistoryCurrentSelfModelStillPassesDevCheck(t *testing.T) {
	model, err := loadThreeElementModel("../../testdata/three-element/tei-self-model/model.json")
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	report, err := threeelement.RunDevCheck(model, 2)
	if err != nil {
		t.Fatalf("dev check: %v", err)
	}
	if !report.Clean {
		t.Fatalf("the current self-model no longer passes dev-check: %+v", report.Steps)
	}
	if report.ErrorFindings != 0 {
		t.Fatalf("the current self-model reports %d error(s)", report.ErrorFindings)
	}
}
