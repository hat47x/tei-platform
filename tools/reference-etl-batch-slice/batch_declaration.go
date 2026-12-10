package etlbatchslice

import (
	"encoding/json"
	"fmt"

	"tei/internal/core"
	"tei/internal/ir"
	"tei/internal/sourceindex"
)

// DeclaredBatchPlanID is the run plan the example Workspace declares for this
// slice. The slice's own PlanID stays the identity of the thing it implements;
// this constant is the declaration it binds to when the Workspace carries one.
const DeclaredBatchPlanID = "etl.first_slice.batch"

// DeclaredBatchPlan is the Batch's meaning as the Workspace declares it: the
// steps in order, the business key, the concurrency and resume strategies, the
// outputs, and the autonomy. It is read from semantic.RunPlan and not from a
// second declaration language — the design's W4 face separation asks for the
// existing declarations to carry these fields, not for a new keyword.
type DeclaredBatchPlan struct {
	ID          string   `json:"id"`
	Operations  []string `json:"operations"`
	Key         []string `json:"key,omitempty"`
	Concurrency string   `json:"concurrency,omitempty"`
	Resume      string   `json:"resume,omitempty"`
	Outputs     []string `json:"outputs,omitempty"`
	Autonomy    string   `json:"autonomy,omitempty"`
	// Revision fingerprints the declaration itself, so two runs that read the
	// same Data but were bound to different Batch declarations have different
	// versions.
	Revision string `json:"revision"`
}

// FindDeclaredBatchPlan returns the run plan with the given ID, when the World
// declares one. A nil result with a nil error means the Workspace does not
// declare this Batch: the slice keeps its fixed contract and records the
// absence, instead of inventing a declaration.
func FindDeclaredBatchPlan(world ir.World, id string) (*DeclaredBatchPlan, error) {
	for _, namespace := range world.Semantics {
		for i := range namespace.RunPlans {
			plan := namespace.RunPlans[i]
			if string(plan.ID) != id {
				continue
			}
			declared := &DeclaredBatchPlan{
				ID:          string(plan.ID),
				Operations:  canonicalIDs(plan.Operations),
				Key:         canonicalIDs(plan.Key),
				Concurrency: plan.Concurrency,
				Resume:      plan.Resume,
				Outputs:     canonicalIDs(plan.Outputs),
				Autonomy:    plan.Autonomy,
			}
			encoded, err := json.Marshal(declared)
			if err != nil {
				return nil, fmt.Errorf("encode the declared batch plan: %w", err)
			}
			declared.Revision = sourceindex.Fingerprint(encoded)
			return declared, nil
		}
	}
	return nil, nil
}

// The steps the slice implements, in the order it runs them. A declaration
// that names a different sequence is not this Batch's meaning, whatever its ID
// says: "run the rest of a different plan" is what the resume rules already
// refuse, and the same refusal applies to a run that never started.
var implementedStepOrder = []string{
	"etl.filter_orders",
	"etl.convert_to_jpy",
	"etl.aggregate_by_customer",
}

// RequiredOutput is the declared output the slice publishes: the summary.
const RequiredOutput = "etl.order_summary"

// ImplementedKey is the business key attribute the slice actually groups and
// identifies rows by (OrderRow's candidate key). The declaration must name
// exactly this key: a different key would describe a different grain, and the
// run record would carry a plan whose identification the slice does not follow.
const ImplementedKey = "etl.order_row.order_id"

// CheckDeclaredBatchPlan reports every way the declaration disagrees with what
// the slice implements. Each failure names the field, so a caller fixes the
// declaration rather than guessing which condition failed.
//
// What this check is not: it does not prove the declaration is the only plan
// over the same Data, that the named capabilities are *implemented* by this
// slice (the slice's steps are fixed code), or that an operator authorised the
// run. Those are the place, authority and result faces.
func CheckDeclaredBatchPlan(plan DeclaredBatchPlan) error {
	if len(plan.Operations) != len(implementedStepOrder) {
		return fmt.Errorf("the declared plan %s names %d operation(s) (%v); this slice implements %d (%v)",
			plan.ID, len(plan.Operations), plan.Operations, len(implementedStepOrder), implementedStepOrder)
	}
	for i, want := range implementedStepOrder {
		if plan.Operations[i] != want {
			return fmt.Errorf("the declared plan %s runs operation %d as %q; this slice runs %q there",
				plan.ID, i+1, plan.Operations[i], want)
		}
	}
	// The resume strategy is checked against the caller's intent, not against
	// the implementation: a plan that declares "none" may still be run, but a
	// caller asking to resume under it must be refused. See
	// CheckResumePermitted.
	if plan.Concurrency != "" && plan.Concurrency != "singleton" {
		return fmt.Errorf("the declared plan %s declares concurrency %q; this slice runs one attempt per run key at a time (singleton)",
			plan.ID, plan.Concurrency)
	}
	if len(plan.Key) != 1 || plan.Key[0] != ImplementedKey {
		return fmt.Errorf("the declared plan %s declares key %v; this slice identifies rows by %q, so the declaration must name exactly that key",
			plan.ID, plan.Key, ImplementedKey)
	}
	// The output set must match exactly: the slice publishes only the summary,
	// so a declaration that adds another output describes a product this run
	// will not produce. Naming the extras keeps the refusal concrete.
	if len(plan.Outputs) != 1 || plan.Outputs[0] != RequiredOutput {
		return fmt.Errorf("the declared plan %s declares outputs %v; this slice publishes exactly %q, so the declaration must name exactly that output",
			plan.ID, plan.Outputs, RequiredOutput)
	}
	return nil
}

// canonicalIDs renders canonical IDs as strings for the declaration snapshot.
func canonicalIDs(ids []core.CanonicalID) []string {
	if len(ids) == 0 {
		return nil
	}
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		out = append(out, string(id))
	}
	return out
}

// CheckResumePermitted decides whether a caller may resume under the declared
// plan. A declaration that says resume "none" forbids resuming; it does not
// forbid a fresh run, so this check is separate from CheckDeclaredBatchPlan.
// An empty strategy is treated as "not declaring resume": a resume is refused
// and the fresh run continues, recording the absence.
func CheckResumePermitted(plan DeclaredBatchPlan, wantsResume bool) error {
	if !wantsResume {
		return nil
	}
	if plan.Resume != "checkpoint" {
		strategy := plan.Resume
		if strategy == "" {
			strategy = "(undeclared)"
		}
		return fmt.Errorf("the declared plan %s declares resume %s; resuming from a checkpoint needs a \"checkpoint\" declaration",
			plan.ID, strategy)
	}
	return nil
}
