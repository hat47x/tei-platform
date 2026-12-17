// Package runlog identifies a run and decides whether it may start, resume, or
// must be refused. A run is not accepted meaning: it is a fact about execution,
// so it lives outside the semantic model.
package runlog

import (
	"strings"

	"tei/internal/jsonl"
)

// Status is how a run ended, or that it is still running.
type Status string

const (
	Running   Status = "running"
	Completed Status = "completed"
	Failed    Status = "failed"
	// Blocked means the run stopped because a precondition was not met. It is
	// not a failure: nothing was attempted.
	Blocked Status = "blocked"
)

// Record is one attempt of one run.
type Record struct {
	RunKey     string   `json:"runKey"`
	PlanID     string   `json:"planId"`
	Key        []string `json:"key,omitempty"`
	Attempt    int      `json:"attempt"`
	FenceEpoch int      `json:"fenceEpoch"`
	Status     Status   `json:"status"`
	// Steps lists the operations that finished in this attempt. A resumed attempt
	// continues after them instead of repeating work that is already done.
	Steps []string `json:"steps,omitempty"`
	// Unresolved lists the operations whose earlier attempt ended without
	// telling whether its effect was applied. A step is not retried until a
	// lookup answers that question (see execution.RunPlan's recovery rule):
	// repeating a write that may have landed is how a duplicate is made.
	//
	// It is additive and optional, so a record written before this field
	// existed still reads: an absent list means "no step is known to be
	// unresolved", which is the same thing the old records said.
	Unresolved []string `json:"unresolved,omitempty"`
	// UnresolvedAttempts names, for each unresolved operation, the attempt that
	// left its effect unknown. A lookup must ask that attempt: the latest
	// attempt is not always the sender, because an attempt may do nothing but
	// look (and stop again when the lookup cannot tell). Asking the latest
	// attempt would then find nothing and release a step whose original send
	// is still unknown.
	//
	// It is additive and optional. A record written before this field existed
	// has no entry; a reader must then fall back to the record's own attempt
	// and say that it did, rather than pretending the latest attempt sent.
	UnresolvedAttempts map[string]int `json:"unresolvedAttempts,omitempty"`
	// PlanRevision is the declaration the attempt ran under, when the caller
	// recorded one. A resumed attempt must run the same declaration: an
	// operation added, removed or reordered between attempts makes "continue
	// after step N" describe a different sequence, and the earlier steps no
	// longer explain what ran.
	PlanRevision string `json:"planRevision,omitempty"`
	// SourceRevision is the Source Index revision the attempt read, when the
	// caller recorded one. A resumed attempt must read the same source: if the
	// meaning changed, "resume from the checkpoint" would apply the rest of
	// the work under rules the earlier steps did not follow.
	SourceRevision string `json:"sourceRevision,omitempty"`
	// StepResults records what each operation answered, when the caller
	// recorded it. It is additive and optional, so a record written before
	// this field existed still reads.
	//
	// The outcome is the runner's three-valued answer, carried through, and
	// the detail is what the runner said about it. A step that is in Steps
	// but has no entry here was recorded before this field existed; a reader
	// that needs the answer for every step must treat the absence as
	// "not recorded", not as a success.
	StepResults []StepResult `json:"stepResults,omitempty"`
}

// StepResult is what one operation answered in one attempt.
//
// It is a fact about the attempt, not a statement about the world: the
// answer is what the runner said, not a proof that an effect landed.
type StepResult struct {
	// Operation is the operation the answer is about.
	Operation string `json:"operation"`
	// Decision carries what the operation decided, when the boundary reported
	// it. It is additive and optional, so a record written before this field
	// existed still reads; its absence reads as "not recorded".
	Decision *DecisionContents `json:"decision,omitempty"`
	// Outcome is the runner's three-valued answer: "resolved", "blocked" or
	// "failed". A value outside these fails the whole record when it is read.
	Outcome string `json:"outcome"`
	// Detail is what the runner said about the answer, when it said anything.
	Detail string `json:"detail,omitempty"`
	// Reads are the declared inputs the step read, and the value each had when
	// it was read. It is additive and optional, so a record written before
	// this field existed still reads.
	//
	// A step in Steps with no entry here was recorded before this field
	// existed; a reader that needs the answer for every step treats the
	// absence as "not recorded", not as a success.
	Reads []ReadValue `json:"reads,omitempty"`
}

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

// ReadValue is one declared input as the step read it.
//
// Unread is a different state from a value that was read as empty, and the
// design keeps the two apart.
type ReadValue struct {
	// Name is the declared input's name.
	Name string `json:"name"`
	// Type is the declared input's type, as the capability declares it
	// (std.identifier, std.text, …). It is carried so the observation answers
	// "what the variable is", not only "what it held": a debugger's variable
	// pane shows the type beside the value. A step recorded before this field
	// existed has no type here, which reads as "not recorded", not as
	// "untyped".
	Type string `json:"type,omitempty"`
	// Value is what the step read, when it read something.
	Value string `json:"value,omitempty"`
	// Unread is true when the step did not read this input.
	Unread bool `json:"unread,omitempty"`
}

// RunKey identifies a run: the plan and the values of its key inputs. The
// separator is a unit separator so a value containing a comma cannot forge a
// different key.
func RunKey(planID string, values []string) string {
	return strings.Join(append([]string{planID}, values...), "\x1f")
}

// Action is what the caller may do with a run.
type Action string

const (
	Start  Action = "start"
	Resume Action = "resume"
	Refuse Action = "refuse"
)

// Binding is the declaration a caller wants an attempt to run under. A zero
// value claims nothing, so a caller that does not track revisions keeps the
// older behaviour: the revision fields are only compared when both the record
// and the request name one.
//
// This is deliberately a claim the caller supplies, not a value this package
// computes. runlog records runs; it does not read a Workspace.
type Binding struct {
	PlanRevision   string
	SourceRevision string
}

// Decision is the outcome of applying the rules to the last record.
type Decision struct {
	Action     Action `json:"action"`
	Attempt    int    `json:"attempt"`
	FenceEpoch int    `json:"fenceEpoch"`
	Reason     string `json:"reason"`
}

// Decide applies the run rules: a run that never started may start; a run that
// is not finished may resume only when the plan declares checkpoints, and is
// refused otherwise; a finished run is always refused, because repeating it
// needs a different business key.
func Decide(resume string, last Record, found bool) Decision {
	return DecideFor(resume, last, found, Binding{})
}

// DecideFor is Decide with the declaration the caller wants to run under.
//
// A resume is refused when the record and the request disagree about the plan
// or the source. Continuing would mean "run the rest of a different plan" or
// "apply the remaining rules to work the earlier attempt did not judge the same
// way", and neither is what resuming a checkpoint means. Repeating the run with
// a changed declaration needs a decision about the change, not an automatic
// restart; that decision is the caller's, and starting over is one of its
// outcomes, not this function's assumption.
//
// An empty revision on either side claims nothing, so an older record (written
// before these fields existed) still resumes. That is a narrower guarantee than
// "the declaration did not change", and the Decision reason says so when it
// applies no check.
func DecideFor(resume string, last Record, found bool, want Binding) Decision {
	if !found {
		return Decision{Action: Start, Attempt: 1, FenceEpoch: 1, Reason: "the run has not started"}
	}
	if last.Status == Completed {
		return Decision{Action: Refuse, Reason: "the run is already completed; repeating it needs a different business key"}
	}
	if resume != "checkpoint" {
		return Decision{Action: Refuse, Reason: "the run is not finished and the plan does not resume from a checkpoint"}
	}
	if want.PlanRevision != "" && last.PlanRevision != "" && want.PlanRevision != last.PlanRevision {
		return Decision{Action: Refuse, Reason: "the run plan changed since the earlier attempt; resuming would continue a different plan"}
	}
	if want.SourceRevision != "" && last.SourceRevision != "" && want.SourceRevision != last.SourceRevision {
		return Decision{Action: Refuse, Reason: "the source changed since the earlier attempt; resuming would apply the rest of the work under different rules"}
	}
	return Decision{Action: Resume, Attempt: last.Attempt + 1, FenceEpoch: last.FenceEpoch + 1, Reason: "the run resumes from its checkpoint"}
}

// Owns reports whether this attempt still holds the run. An attempt whose fence
// epoch is stale must not write.
func Owns(last Record, attempt, fenceEpoch int) bool {
	return last.Attempt == attempt && last.FenceEpoch == fenceEpoch
}

// File stores run records as JSON lines.
type File struct {
	Path string
}

// Append implements the journal write.
func (f File) Append(record Record) error {
	return jsonl.Append(f.Path, "run log", record)
}

// Last returns the latest record for a run key.
func (f File) Last(runKey string) (Record, bool, error) {
	records, err := f.Records()
	if err != nil {
		return Record{}, false, err
	}
	for i := len(records) - 1; i >= 0; i-- {
		if records[i].RunKey == runKey {
			return records[i], true, nil
		}
	}
	return Record{}, false, nil
}

// Records reads every record. A missing file is empty; a damaged line is an
// error and the records before it are returned.
func (f File) Records() ([]Record, error) {
	return jsonl.Read(f.Path, "run log", jsonl.DecodeJSON[Record])
}
