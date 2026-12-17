package execution

import (
	"fmt"
	"sort"

	"tei/internal/runlog"
	"tei/internal/semantic"
)

// RunRecords is a journal that can list every record it holds.
//
// The runner's journal seat answers "what was the last record of this run" and
// appends; a plan that declares `concurrency singleton` asks a wider question
// ("is any other run of this plan in flight?"), so it needs the wider seat. A
// caller that supplies no seat has not answered that question, and the runner
// refuses to pretend it was answered.
type RunRecords interface {
	Records() ([]runlog.Record, error)
}

// SingletonConflict returns the run keys of this plan that are still in flight,
// other than the run that is starting.
//
// A run is in flight when the latest record for its run key is not `completed`:
// it may still be running, it may have failed and be resumable, or it may be
// blocked waiting for a lookup. Each of those is a reason a second run of the
// same plan must not start, so they all count. A run whose latest record is
// completed has finished, and repeating it needs a different business key
// (which is the run key), so it is not a conflict.
//
// The answer is sorted, so a message and a test see one order.
func SingletonConflict(planID, runKey string, records []runlog.Record) []string {
	latest := map[string]runlog.Status{}
	for _, record := range records {
		if record.PlanID != planID {
			continue
		}
		// Records are appended in order, so the last one wins.
		latest[record.RunKey] = record.Status
	}
	var inFlight []string
	for other, status := range latest {
		if other == runKey {
			continue
		}
		if status != runlog.Completed {
			inFlight = append(inFlight, other)
		}
	}
	sort.Strings(inFlight)
	return inFlight
}

// singletonReason is why a run may not start while another run of the plan is
// in flight. It names the declaration and what makes the declaration relevant.
func singletonReason(planID string, inFlight []string) string {
	return fmt.Sprintf("run plan %s declares concurrency singleton and %d other run(s) of it are not finished (%s); two runs of a plan that declares one at a time must not both proceed",
		planID, len(inFlight), joinNames(inFlight))
}

// singletonNotEnforced is why a runner refuses to start when the declaration
// cannot be checked at all: silence would read as "checked and free".
func singletonNotEnforced(planID string) string {
	return fmt.Sprintf("run plan %s declares concurrency singleton but no run-record source was supplied, so the declaration cannot be checked; a run that ignored it would break the promise it declares", planID)
}

// singletonCheck is what one look at the declared concurrency found.
//
// The two outcomes that stop a run are different facts and are kept apart:
//
//   - conflict: another run of the plan is unfinished, so this run may not
//     start. Both the runner and the preflight refuse.
//   - not checked: no source could answer, so the declaration is unverified. A
//     preflight may still answer the rest of its questions and say plainly that
//     this one was not checked; a runner refuses, because it would otherwise
//     break the promise it declares.
type singletonCheck struct {
	conflict   string
	notChecked string
}

// checkSingleton asks the supplied source whether another run of the plan is in
// flight. A plan that declares something else is not checked here.
func checkSingleton(plan semantic.RunPlan, runKey string, source RunRecords) (singletonCheck, error) {
	if plan.Concurrency != "singleton" {
		return singletonCheck{}, nil
	}
	if source == nil {
		return singletonCheck{notChecked: singletonNotEnforced(string(plan.ID))}, nil
	}
	records, err := source.Records()
	if err != nil {
		return singletonCheck{}, fmt.Errorf("run plan %s: read run records: %w", plan.ID, err)
	}
	if inFlight := SingletonConflict(string(plan.ID), runKey, records); len(inFlight) > 0 {
		return singletonCheck{conflict: singletonReason(string(plan.ID), inFlight)}, nil
	}
	return singletonCheck{}, nil
}

// joinNames joins names with commas, for one-line reasons.
func joinNames(names []string) string {
	out := ""
	for index, name := range names {
		if index > 0 {
			out += ", "
		}
		out += name
	}
	return out
}
