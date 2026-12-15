package execution

import (
	"fmt"
	"sort"
	"strings"

	"tei/internal/core"
	"tei/internal/ir"
	"tei/internal/semantic"
)

// SuppliedRequirements states what the execution environment a caller
// configured can actually provide for a plan step.
//
// The declarations `receipt required` and `detailGuard digest` are
// requirements on the binding, not properties of the operation. Only the
// caller knows which boundary, executor and store it wired together, so this
// type is the caller's statement and never guessed by the runner.
//
// The zero value states nothing. It is not "nothing is required": a plan
// step whose capability declares one of those requirements is refused with
// the declaration named, because a run that silently ignored a declared
// requirement would leave no operation identity or no concurrency guard
// behind and report success anyway. That is the failure the standardadapter
// refuses in the same words.
type SuppliedRequirements struct {
	// OperationIdentity is true when the configured command boundary records
	// an operation identity and a confirmed-result record (a command
	// StageLifecycle: CommandID, Owner, Generation, and the observed stage).
	OperationIdentity bool
	// DetailSetDigest is true when the configured path compares the caller's
	// detail-set digest before applying a multi-level save.
	DetailSetDigest bool
}

// IsStated reports whether the caller stated anything at all. A caller that
// stated nothing has not answered the question, which is different from
// answering "yes".
func (s SuppliedRequirements) IsStated() bool {
	return s.OperationIdentity || s.DetailSetDigest
}

// declaredRequirementReason returns why the step may not run, when the bound
// capability declares a requirement this statement does not satisfy. An
// empty answer means nothing is declared, or everything declared is supplied.
//
// The reason names the declaration and what is missing, so a person reading
// the blocked step can tell which declaration refused it. It never says
// "unsupported": the declaration is supported, the configured environment is
// what falls short.
func declaredRequirementReason(capability semantic.Capability, supplied SuppliedRequirements) string {
	var gaps []string
	if capability.Receipt == semantic.ReceiptRequired && !supplied.OperationIdentity {
		gaps = append(gaps, "receipt required (an operation identity and a confirmed-result record a later retry or lookup can consult; this execution environment supplies none)")
	}
	if capability.DetailGuard == semantic.DetailGuardDigest && !supplied.DetailSetDigest {
		gaps = append(gaps, "detailGuard digest (the caller's detail-set digest compared before applying; this execution path compares none)")
	}
	if len(gaps) == 0 {
		return ""
	}
	return "the bound capability declares " + strings.Join(gaps, " and ") +
		"; a run that ignored the declaration would report success without providing it"
}

// requirementForOperation resolves one plan operation to its declared
// requirement reason. An operation the World does not declare is not refused
// here: the command boundary names that gap when it resolves the request, and
// refusing it twice would report the same fact in two vocabularies.
func requirementForOperation(world ir.World, operation core.CanonicalID, supplied SuppliedRequirements) string {
	capability, ok := capabilityOf(world, operation)
	if !ok {
		return ""
	}
	return declaredRequirementReason(capability, supplied)
}

// capabilityOf finds one declared capability by canonical ID.
func capabilityOf(world ir.World, id core.CanonicalID) (semantic.Capability, bool) {
	for i := range world.Semantics {
		for j := range world.Semantics[i].Capabilities {
			if world.Semantics[i].Capabilities[j].ID == id {
				return world.Semantics[i].Capabilities[j], true
			}
		}
	}
	return semantic.Capability{}, false
}

// DeclaredRequirement is one declaration a plan would trip over, reported so
// a reader sees both the requirement and what the configured environment
// supplies for it.
type DeclaredRequirement struct {
	Operation string `json:"operation"`
	// Requirement names the declaration (`receipt` or `detailGuard`).
	Requirement string `json:"requirement"`
	// Supplied is what the caller stated its execution environment provides.
	Supplied bool   `json:"supplied"`
	Reason   string `json:"reason"`
}

// DeclaredRequirementReport lists the unsatisfied declarations of a plan,
// in declaration order. It is a read-only projection: it answers which
// declarations the configured environment does not satisfy, without running
// anything.
//
// An empty list is "no declaration the report knows refused this plan", not
// "the plan will run".
func DeclaredRequirementReport(world ir.World, plan semantic.RunPlan, supplied SuppliedRequirements) []DeclaredRequirement {
	var out []DeclaredRequirement
	seen := map[string]bool{}
	for _, operation := range plan.Operations {
		if seen[string(operation)] {
			continue
		}
		capability, ok := capabilityOf(world, operation)
		if !ok {
			continue
		}
		if capability.Receipt == semantic.ReceiptRequired && !supplied.OperationIdentity {
			out = append(out, DeclaredRequirement{
				Operation: string(operation), Requirement: "receipt", Supplied: false,
				Reason: declaredRequirementReason(capability, supplied),
			})
			seen[string(operation)] = true
			continue
		}
		if capability.DetailGuard == semantic.DetailGuardDigest && !supplied.DetailSetDigest {
			out = append(out, DeclaredRequirement{
				Operation: string(operation), Requirement: "detailGuard", Supplied: false,
				Reason: declaredRequirementReason(capability, supplied),
			})
			seen[string(operation)] = true
		}
	}
	return out
}

// RequirementStops adapts the unsatisfied declarations to the runner's stop
// hook. A declared requirement that the configured environment does not
// supply stops an unattended run before the step, for the same reason a
// precondition does: nobody is present to notice the missing receipt or guard,
// and reporting success without it is the data loss the declaration exists to
// prevent.
//
// An attended run is not stopped by this hook. A person is present, and the
// lookup a missing receipt would force is what attendance already provides.
// The preflight still reports the declaration for both, so an attending person
// sees it before running.
func RequirementStops(world ir.World, plan semantic.RunPlan, supplied SuppliedRequirements) PreconditionFunc {
	if supplied.OperationIdentity && supplied.DetailSetDigest {
		// Everything declared is supplied, or nothing is declared. Either way
		// this hook has nothing to refuse.
		return nil
	}
	reasons := map[core.CanonicalID]string{}
	for _, operation := range plan.Operations {
		if reason := requirementForOperation(world, operation, supplied); reason != "" {
			reasons[operation] = reason
		}
	}
	if len(reasons) == 0 {
		return nil
	}
	return func(operation core.CanonicalID) string {
		return reasons[operation]
	}
}

// DeclaredRequirementOperations lists the operations of a plan whose
// declarations are not satisfied, in declaration order. It is the stable
// form a report and a test compare, where a map's iteration order would not
// be.
func DeclaredRequirementOperations(world ir.World, plan semantic.RunPlan, supplied SuppliedRequirements) []string {
	var out []string
	seen := map[string]bool{}
	for _, operation := range plan.Operations {
		if seen[string(operation)] {
			continue
		}
		if requirementForOperation(world, operation, supplied) != "" {
			out = append(out, string(operation))
			seen[string(operation)] = true
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

// formatRequirements is the one-line rendering a refusal uses, so a caller
// that reports every unsatisfied operation names them in one sentence.
func formatRequirements(operations []string) string {
	if len(operations) == 0 {
		return ""
	}
	return fmt.Sprintf("%d operation(s) declare a requirement the configured execution environment does not supply: %s",
		len(operations), strings.Join(operations, ", "))
}
