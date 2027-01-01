package etlbatchslice_test

// The receipt lookup's journey through the run path (#4411 W7). receipt.go
// answers "what did the earlier attempt do?" when a journal record carries
// unresolved steps; until this wiring, Run always took the plain
// DecideResumeFromJournal path, so a caller that had an observation still got
// the "look each one up before reprocessing" refusal with no way to supply it.
//
// These tests drive the exported Run entry (not just the decision helpers),
// because the claim under test is that the observation reaches the decision
// and its answer reaches the published run record.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/workspace"
	etlbatchslice "tei/tools/reference-etl-batch-slice"
)

// unresolvedCheckpointRun runs the slice once with -resume over a journal that
// holds a partial attempt with the given unresolved steps, and with the given
// lookup. It returns the error (nil when the run proceeded).
func unresolvedCheckpointRun(t *testing.T, request etlbatchslice.Request, unresolved []string) (etlbatchslice.Response, error) {
	t.Helper()
	journal := filepath.Join(t.TempDir(), "run-journal.jsonl")
	// Seed the checkpoint the resume decision reads. Its run key and versions
	// must match what the slice will compute, so the record is built from a
	// real run: run once without resume to learn the identity, then rewrite the
	// journal entry with the unresolved steps.
	seed := request
	seed.Resume = false
	seed.ResumeJournal = journal
	first, err := etlbatchslice.RunFromWorkspace(seed, sampleIdentity())
	if err != nil {
		t.Fatalf("seed run: %v", err)
	}
	record := first.Record
	record.Verdict = etlbatchslice.VPartial
	record.Unresolved = append([]string(nil), unresolved...)
	// The run path supplies no fencing lease, so its request carries attempt 0.
	// A checkpoint recorded with the same values is the fixture that isolates
	// the question under test (does the observation reach the decision?) from
	// the fencing boundary (#4194 W8), which this test does not exercise.
	record.Attempt = 0
	record.FenceEpoch = 0
	if err := os.Remove(journal); err != nil {
		t.Fatal(err)
	}
	if err := etlbatchslice.AppendJournal(journal, record); err != nil {
		t.Fatal(err)
	}

	// A resume publishes into a fresh directory: the seed run already wrote the
	// complete output into request.OutDir, and publishing refuses to overwrite
	// different bytes (the partial-publication rule, which this test does not
	// exercise).
	request.Resume = true
	request.ResumeJournal = journal
	request.OutDir = t.TempDir()
	return etlbatchslice.RunFromWorkspace(request, sampleIdentity())
}

// lookupAnswers builds an EffectLookup from fixed answers.
func lookupAnswers(answers map[string]string) etlbatchslice.EffectLookup {
	return func(step string) etlbatchslice.EffectObservation {
		state, ok := answers[step]
		if !ok {
			return etlbatchslice.EffectObservation{State: etlbatchslice.ObservationUnknown}
		}
		return etlbatchslice.EffectObservation{State: state, Source: "test-observation"}
	}
}

// exampleRequest is a complete, valid slice request over the example Workspace.
func exampleRequest(t *testing.T) etlbatchslice.Request {
	t.Helper()
	loaded, err := workspace.Load(workspaceRoot)
	if err != nil {
		t.Fatalf("load Workspace: %v", err)
	}
	_ = loaded
	return etlbatchslice.Request{
		Workspace:   workspaceRoot,
		Input:       fixedInput(t),
		Rates:       fixedRates(t),
		RateOptions: etlbatchslice.DefaultRateOptions(),
		OutDir:      t.TempDir(),
	}
}

// An observation of "not-applied" resolves the unresolved step: the run
// proceeds (the earlier effect did not land, so redoing it is the correct
// continuation), and the record says the effect was reported by an observation.
func TestARunWithANotAppliedObservationResumes(t *testing.T) {
	request := exampleRequest(t)
	request.EffectLookup = lookupAnswers(map[string]string{"step-transform": etlbatchslice.ObservationNotApplied})
	response, err := unresolvedCheckpointRun(t, request, []string{"step-transform"})
	if err != nil {
		t.Fatalf("the run was refused despite a not-applied observation: %v", err)
	}
	if !response.Complete() {
		t.Fatalf("verdict=%s, want complete", response.Record.Verdict)
	}
	if response.Record.ResumeEffectState != etlbatchslice.EffectReported {
		t.Fatalf("resumeEffectState=%q, want %q", response.Record.ResumeEffectState, etlbatchslice.EffectReported)
	}
}

// An observation of "applied" also resolves it for a pure conversion: a repeat
// over the same versions does not change the end state, and the record says the
// decision was informed by an observation rather than an absence.
func TestARunWithAnAppliedObservationResumes(t *testing.T) {
	request := exampleRequest(t)
	request.EffectLookup = lookupAnswers(map[string]string{"step-transform": etlbatchslice.ObservationApplied})
	response, err := unresolvedCheckpointRun(t, request, []string{"step-transform"})
	if err != nil {
		t.Fatalf("the run was refused despite an applied observation: %v", err)
	}
	if response.Record.ResumeEffectState != etlbatchslice.EffectReported {
		t.Fatalf("resumeEffectState=%q, want %q", response.Record.ResumeEffectState, etlbatchslice.EffectReported)
	}
}

// An observation of "unknown" is never rounded: the run is refused and the
// refusal names the step whose effect stayed unknown (N-07).
func TestARunWithAnUnknownObservationIsRefused(t *testing.T) {
	request := exampleRequest(t)
	request.EffectLookup = lookupAnswers(map[string]string{"step-transform": etlbatchslice.ObservationUnknown})
	_, err := unresolvedCheckpointRun(t, request, []string{"step-transform"})
	if err == nil {
		t.Fatal("the run was accepted although the lookup answered unknown")
	}
	if !strings.Contains(err.Error(), "unknown") || !strings.Contains(err.Error(), "step-transform") {
		t.Fatalf("the refusal does not name the unknown step: %v", err)
	}
}

// With no lookup supplied, the existing refusal stands: the unresolved steps
// stay unresolved and the run does not continue.
func TestARunWithoutALookupKeepsTheExistingRefusal(t *testing.T) {
	request := exampleRequest(t)
	_, err := unresolvedCheckpointRun(t, request, []string{"step-transform"})
	if err == nil {
		t.Fatal("the run was accepted although the checkpoint had unresolved steps and no lookup")
	}
	if !strings.Contains(err.Error(), "unresolved") {
		t.Fatalf("the refusal does not name the unresolved condition: %v", err)
	}
}

// A checkpoint with no unresolved steps does not consult the lookup at all:
// supplying one cannot turn a plain start into a "reported by observation"
// claim.
func TestACheckpointWithoutUnresolvedStepsDoesNotConsultTheLookup(t *testing.T) {
	request := exampleRequest(t)
	consulted := false
	request.EffectLookup = func(step string) etlbatchslice.EffectObservation {
		consulted = true
		return etlbatchslice.EffectObservation{State: etlbatchslice.ObservationApplied}
	}
	response, err := unresolvedCheckpointRun(t, request, nil)
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if consulted {
		t.Fatal("the lookup was consulted for a checkpoint with no unresolved steps")
	}
	if response.Record.ResumeLookupRequired {
		t.Fatal("the record claims a lookup is required although none was")
	}
}
