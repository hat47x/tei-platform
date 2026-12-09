// Package executionobservation reads a run journal and reports what it says.
//
// It starts nothing, stops nothing, resumes nothing, and compares nothing with a
// database. What it returns is a reading of the journal's records: it does not
// verify them, and it does not prove that a step's effect happened.
//
// "blocked" is carried through as its own progress value. A blocked run stopped
// because a precondition was not met, so it is not a failure: nothing was
// attempted. A status this package does not recognise is an error rather than an
// invented progress, and a read that did not complete returns no runs at all, so
// a partial answer cannot be mistaken for a complete one.
package executionobservation

import (
	"fmt"

	"tei/internal/runlog"
)

const (
	// ProgressNotStarted is what Lookup reports for a run key the journal has no
	// record of. It is a fact only when the Observation is complete.
	ProgressNotStarted = "not-started"
	ProgressRunning    = "running"
	ProgressCompleted  = "completed"
	// ProgressBlocked means the run stopped because a precondition was not met.
	// It is not a failure.
	ProgressBlocked = "blocked"
	ProgressFailed  = "failed"
)

// Observation is what one journal says, read in full or not at all.
type Observation struct {
	// Runs holds one entry per run key, in the order each key first appears in
	// the journal.
	Runs []Run `json:"runs"`
	// Complete is true when the whole journal was read: every line decoded and
	// every recorded status understood. A missing file is complete and has no
	// records. When the read failed, Complete is false and Runs is empty.
	Complete bool `json:"complete"`
	// Limits states what this answer does not claim.
	Limits []string `json:"authorityLimits"`
}

// Run is one run key as the journal recorded it: the fields of the latest
// record for that key, plus every line the journal holds for it.
type Run struct {
	RunKey     string   `json:"runKey"`
	PlanID     string   `json:"planId"`
	Key        []string `json:"key,omitempty"`
	Attempt    int      `json:"attempt"`
	FenceEpoch int      `json:"fenceEpoch"`
	Status     string   `json:"status"`
	Steps      []string `json:"steps,omitempty"`
	// StepResults are the answers each operation gave in the latest attempt,
	// in the order the plan declared them. The outcome is the runner's
	// three-valued answer carried through, and the detail is what the runner
	// said about it. A step in Steps with no entry here was recorded before
	// this field existed, which is "not recorded", not a success.
	StepResults []StepResult `json:"stepResults,omitempty"`
	// Unresolved lists the operations whose earlier attempt ended without
	// saying whether its effect was applied. A reader of this answer must not
	// read them as finished, and a runner must not repeat them until a lookup
	// answers the question: repeating a write that may have landed makes a
	// duplicate.
	Unresolved []string `json:"unresolved,omitempty"`
	// PlanRevision is the declaration the latest attempt ran under, when the
	// journal recorded one. An empty value means the caller did not record it,
	// which is not the same as "the plan had no revision".
	PlanRevision string `json:"planRevision,omitempty"`
	// SourceRevision is the Source Index revision the latest attempt read, when
	// the journal recorded one. An empty value means the caller did not record
	// it.
	SourceRevision string          `json:"sourceRevision,omitempty"`
	Progress       string          `json:"progress"`
	Records        int             `json:"records"`
	History        []RecordSummary `json:"history,omitempty"`
}

// StepResult is what one operation answered in the latest attempt.
//
// It is a fact about the attempt, not a statement about the world: the
// outcome is what the runner said, not a proof that an effect landed.
type StepResult struct {
	// Operation is the operation the answer is about.
	Operation string `json:"operation"`
	// Outcome is the runner's three-valued answer: "resolved", "blocked" or
	// "failed". A value outside these fails the whole record when it is read.
	Outcome string `json:"outcome"`
	// Detail is what the runner said about the answer, when it said anything.
	Detail string `json:"detail,omitempty"`
	// Decision carries what the operation decided, when the boundary reported
	// it. A step recorded before this field existed has none here, which reads
	// as "not recorded".
	Decision *DecisionContents `json:"decision,omitempty"`
	// Reads are the declared inputs the step read, and the value each had when
	// it was read. A step with no reads here was recorded before this field
	// existed, or read nothing: "not recorded" and "read nothing" are
	// different statements, and a reader that needs the difference must look
	// at the plan's declared inputs to tell which one applies.
	Reads []ReadValue `json:"reads,omitempty"`
}

// ReadValue is one declared input as the step read it.
//
// Unread is a different state from a value that was read as empty, and the
// design keeps the two apart.
// DecisionContents is what the operation decided, as the command boundary
// reported it: the declared effect and the independent observer's
// confirmation. The fields are the boundary's own words.
type DecisionContents struct {
	// EffectKind is the declared effect kind (create, update, delete).
	EffectKind string `json:"effectKind,omitempty"`
	// EffectData is the data the effect touches.
	EffectData string `json:"effectData,omitempty"`
	// Persistence is the independent observer's confirmation. Empty means the
	// boundary did not report one.
	Persistence string `json:"persistence,omitempty"`
}

type ReadValue struct {
	// Name is the declared input's name.
	Name string `json:"name"`
	// Type is the declared input's type, as the capability declares it. A
	// reader that needs "what the variable is" reads this beside the value;
	// a record written before this field existed has none here, which reads
	// as "not recorded".
	Type string `json:"type,omitempty"`
	// Value is what the step read, when it read something.
	Value string `json:"value,omitempty"`
	// Unread is true when the step did not read this input.
	Unread bool `json:"unread,omitempty"`
}

// RecordSummary is one journal line for a run.
type RecordSummary struct {
	Attempt int    `json:"attempt"`
	Status  string `json:"status"`
	// Steps counts the steps the record lists, so a resumed attempt's carried-over
	// steps are counted with the ones it finished itself.
	Steps int `json:"steps"`
}

// The vocabulary a step answer uses. It is the runner's three-valued answer,
// which is not the record's status vocabulary: a step answers "resolved"
// where a record says "running", so the two cannot be validated with one
// list.
const (
	stepOutcomeResolved = "resolved"
	stepOutcomeBlocked  = "blocked"
	stepOutcomeFailed   = "failed"
)

// isStepOutcome reports whether the value is one a runner can answer with.
func isStepOutcome(outcome string) bool {
	switch outcome {
	case stepOutcomeResolved, stepOutcomeBlocked, stepOutcomeFailed:
		return true
	default:
		return false
	}
}

// stepResultsFrom projects the journal's step answers into the answer this
// package returns. The outcome is carried through unchanged; the vocabulary
// was already checked by the caller, so a wrong value cannot reach here.
func stepResultsFrom(records []runlog.StepResult) []StepResult {
	if len(records) == 0 {
		return nil
	}
	out := make([]StepResult, 0, len(records))
	for _, record := range records {
		step := StepResult{
			Operation: record.Operation,
			Outcome:   record.Outcome,
			Detail:    record.Detail,
		}
		if record.Decision != nil {
			step.Decision = &DecisionContents{
				EffectKind:  record.Decision.EffectKind,
				EffectData:  record.Decision.EffectData,
				Persistence: record.Decision.Persistence,
			}
		}
		// The reads are carried through with the answer: a reader of the
		// observation sees the value each declared input had when the step
		// read it. An unread input is reported as unread, which is a
		// different statement from a value that was read as empty.
		for _, read := range record.Reads {
			step.Reads = append(step.Reads, ReadValue{
				Name:   read.Name,
				Type:   read.Type,
				Value:  read.Value,
				Unread: read.Unread,
			})
		}
		out = append(out, step)
	}
	return out
}

// Observe reads the journal at path and reports what it recorded.
//
// A missing file reads as empty. A damaged line makes the whole read fail: the
// error is returned, the Observation has no runs, and Complete is false. A
// status this package does not understand fails the read the same way, because
// reporting a made-up progress would state something the journal did not.
func Observe(path string) (Observation, error) {
	records, err := runlog.File{Path: path}.Records()
	if err != nil {
		return failedObservation(), err
	}
	observation := Observation{Runs: []Run{}, Limits: AuthorityLimits()}
	position := make(map[string]int, len(records))
	for index, record := range records {
		progress, known := progressFor(record.Status)
		if !known {
			return failedObservation(), fmt.Errorf(
				"run journal %s: record %d for run %s has status %q, which is not one of %s, %s, %s, %s",
				path, index+1, record.RunKey, record.Status,
				runlog.Running, runlog.Completed, runlog.Blocked, runlog.Failed)
		}
		at, seen := position[record.RunKey]
		if !seen {
			at = len(observation.Runs)
			position[record.RunKey] = at
			observation.Runs = append(observation.Runs, Run{RunKey: record.RunKey})
		}
		run := &observation.Runs[at]
		run.PlanID = record.PlanID
		run.Key = append([]string(nil), record.Key...)
		run.Attempt = record.Attempt
		run.FenceEpoch = record.FenceEpoch
		run.Status = string(record.Status)
		run.Steps = append([]string(nil), record.Steps...)
		run.Unresolved = append([]string(nil), record.Unresolved...)
		run.PlanRevision = record.PlanRevision
		run.SourceRevision = record.SourceRevision
		// The answers are read with the runner's own vocabulary, which is not
		// the record's status vocabulary: a step answers "resolved", "blocked"
		// or "failed", while a record says "running", "completed", "blocked"
		// or "failed". Mixing the two would let a step answer be validated
		// against words it can never say.
		for _, step := range record.StepResults {
			if !isStepOutcome(step.Outcome) {
				return failedObservation(), fmt.Errorf(
					"run journal %s: record %d for run %s has step %s with outcome %q, which is not one of %s, %s, %s",
					path, index+1, record.RunKey, step.Operation, step.Outcome,
					stepOutcomeResolved, stepOutcomeBlocked, stepOutcomeFailed)
			}
		}
		run.StepResults = stepResultsFrom(record.StepResults)
		run.Progress = progress
		run.Records++
		run.History = append(run.History, RecordSummary{
			Attempt: record.Attempt, Status: string(record.Status), Steps: len(record.Steps),
		})
	}
	observation.Complete = true
	return observation, nil
}

// failedObservation is what Observe returns when the journal could not be read
// as a whole. It carries the limits and no runs: a caller that ignores the error
// must not find a partial reading here.
func failedObservation() Observation {
	return Observation{Runs: []Run{}, Complete: false, Limits: AuthorityLimits()}
}

// progressFor maps a recorded status to the progress this package reports. It
// reports false for a status it does not understand; inventing a progress there
// would answer with a fact the journal never recorded.
func progressFor(status runlog.Status) (string, bool) {
	switch status {
	case runlog.Running:
		return ProgressRunning, true
	case runlog.Completed:
		return ProgressCompleted, true
	case runlog.Blocked:
		return ProgressBlocked, true
	case runlog.Failed:
		return ProgressFailed, true
	}
	return "", false
}

// Lookup returns the run for runKey. found is false when the key has no record.
// The returned Run then carries Progress: ProgressNotStarted, and every other
// field is zero — RunKey included, because the journal recorded no key, only the
// argument named one. A caller may read "not started" as a fact ONLY when
// o.Complete is true. When o.Complete is false the read was incomplete, and
// "not started" is not a fact.
//
// The returned Run is a copy: a caller that edits its slices does not change the
// Observation.
func (o Observation) Lookup(runKey string) (Run, bool) {
	for _, run := range o.Runs {
		if run.RunKey != runKey {
			continue
		}
		found := run
		found.Key = append([]string(nil), run.Key...)
		found.Steps = append([]string(nil), run.Steps...)
		found.History = append([]RecordSummary(nil), run.History...)
		return found, true
	}
	return Run{Progress: ProgressNotStarted}, false
}

// AuthorityLimits returns the fixed statements this package makes about its own
// authority. It is a constant list, not a per-caller decision, and each call
// returns its own copy.
func AuthorityLimits() []string {
	return []string{
		"this reports what a journal recorded, not that the recorded values are correct",
		"it does not verify anything against a database",
		"it does not prove that a step's effect happened",
		"blocked is not a failure: nothing was attempted",
		"it is not a breakpoint or a live debugger, and it cannot stop or resume a run",
		"it is read-only and it does not resume a run",
	}
}
