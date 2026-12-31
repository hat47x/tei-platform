package main

import (
	"context"
	"slices"

	"tei/internal/applicationview"
	"tei/internal/command"
	"tei/internal/core"
	"tei/internal/hook"
	"tei/internal/ir"
)

// cliHookReport records the hooks the CLI consulted before a reference command,
// and which of them it could not evaluate.
//
// The CLI reference run has no data source: it does not read a database, so a
// hook that declares reads cannot be evaluated unless the caller supplied a
// value for every declared attribute. Recording that as "not evaluated" keeps
// the difference between "the hook passed" and "the hook never ran" visible; it
// does not let a skipped hook look like a satisfied one, and it does not
// fabricate a value the run did not read.
//
// The phase policy itself lives in internal/hook (Runner.RunReachable), so the
// CLI and Studio do not each carry their own copy of it. This type adds only
// the wording a CLI reader needs.
type cliHookReport struct {
	*hook.PhaseReport
	// Pattern is the pattern whose interaction declares the hooks.
	Pattern core.CanonicalID `json:"pattern"`
	// Note states the boundary: running a declared hook is not evidence that a
	// rule plugin decided it, and it does not make the command effect observed.
	Note string `json:"note"`
	// CommandOutcome is the Command-side name this refusal corresponds to, when
	// the hook named one that Command also uses. It is empty when the hook's
	// outcome has no Command counterpart (`not-satisfied`), so a caller does not
	// read "the hook was not satisfied" as a Command refusal reason.
	CommandOutcome string `json:"commandOutcome,omitempty"`
	// PhaseReach says which declared phases this build can run at all. A phase
	// in Unrunnable was asked for by the declaration and this composition has
	// no boundary for it; that is a gap in the build, not in the Source. It is
	// reported separately from Executed/Skipped so a reader never confuses "did
	// not run this time" with "cannot run in this build".
	PhaseReach *hook.PhaseReach `json:"phaseReach,omitempty"`
}

const cliHookNote = "the reference rule evaluates the declared reads only; running it does not accept the rule, observe the command effect, or grant authority"

// runDeclaredHooks runs the hooks a pattern declares that the reference run can
// reach, before the reference command.
//
// A phase runs only when it is a before-change phase and every declared read
// has a value from the command inputs. Everything else is recorded as skipped
// or not evaluated with a reason; the command still runs, because a reference
// run has no data effect that an unevaluated hook could have guarded.
//
// A hook that does run and refuses stops the command, so a failure the reference
// rule did decide is not overridden.
func runDeclaredHooks(ctx context.Context, world ir.World, applicationID, patternID core.CanonicalID, inputs map[string]string) (*cliHookReport, error) {
	// The CLI reference run applies no business rule of its own: the rule it
	// consults only checks that the declared reads exist, which hook.ReadsFor
	// already enforces. A host that wants a rule supplies one through
	// runDeclaredHooksWithRule.
	return runDeclaredHooksWithRule(ctx, world, applicationID, patternID, inputs, hook.ReferenceRule{})
}

// runDeclaredHooksWithRule is runDeclaredHooks with an explicit reference rule,
// so a caller (or a test) can decide what the hook considers unsatisfied.
func runDeclaredHooksWithRule(ctx context.Context, world ir.World, applicationID, patternID core.CanonicalID, inputs map[string]string, rule hook.Implementation) (*cliHookReport, error) {
	return runDeclaredHooksHalf(ctx, world, applicationID, patternID, inputs, rule, hook.ReferenceReach{}, hookHalfAll)
}

// runDeclaredHooksWithRows is runDeclaredHooks with the row set a row-scoped hook
// is applied to, and with the rule that decides each row.
//
// The reference command path (view -command -execute) has no data source: it
// carries command inputs, not a page, so it supplies no row set and a row-scoped
// hook is skipped there with a reason. This entry exists so a caller that does
// hold the rows — a host reading a browse result, or a test pinning the wiring —
// can hand them over instead of the phase being skipped for want of rows no
// caller could produce. Nothing here invents a row: an empty row set stays empty
// and the phase stays skipped.
func runDeclaredHooksWithRows(ctx context.Context, world ir.World, applicationID, patternID core.CanonicalID, inputs map[string]string, rows []map[core.CanonicalID]string, rule hook.Implementation) (*cliHookReport, error) {
	return runDeclaredHooksHalfWithRows(ctx, world, applicationID, patternID, inputs, rows, rule, hook.ReferenceReach{}, hookHalfAll)
}

// hookHalf selects which side of the change a hook run covers.
//
// A run that applies its change cannot consult every phase in one pass: the
// before-* phases have to decide before the change and the after-* phases after
// it, with the change in between. The two named halves let the caller put the
// change where it belongs instead of the runner guessing a point.
type hookHalf int

const (
	// hookHalfAll consults every declared phase, which is what a reference run
	// does because it has no change to sit between the halves.
	hookHalfAll hookHalf = iota
	// hookHalfBefore consults the before-* phases only.
	hookHalfBefore
	// hookHalfAfter consults the after-* phases only.
	hookHalfAfter
)

// runDeclaredHooksHalf consults one half of the declared phases, with the reach
// the caller says applies.
func runDeclaredHooksHalf(ctx context.Context, world ir.World, applicationID, patternID core.CanonicalID, inputs map[string]string, rule hook.Implementation, reach hook.Reach, half hookHalf) (*cliHookReport, error) {
	return runDeclaredHooksHalfWithRowsAndStore(ctx, world, applicationID, patternID, inputs, nil, rule, reach, half, nil)
}

// runDeclaredHooksHalfWithRows is runDeclaredHooksHalf with the row set a
// row-scoped hook is applied to.
//
// The row set goes to hook.Runner.Rows, which is the field the runner reads to
// decide whether a scope row declaration can be applied. An empty row set is
// "the caller has none", not "the hook passed": the phase is reported as skipped
// with a reason, so a row-scoped hook is never run once for the record as if the
// scope did not matter.
func runDeclaredHooksHalfWithRows(ctx context.Context, world ir.World, applicationID, patternID core.CanonicalID, inputs map[string]string, rows []map[core.CanonicalID]string, rule hook.Implementation, reach hook.Reach, half hookHalf) (*cliHookReport, error) {
	return runDeclaredHooksHalfWithRowsAndStore(ctx, world, applicationID, patternID, inputs, rows, rule, reach, half, nil)
}

// runDeclaredHooksHalfWithRowsAndStore adds the store an after-change read comes
// from.
//
// A before-change phase reads what the caller supplied, because nothing has been
// applied yet. An after-change phase reads the record the command just wrote;
// feeding it the request again would report "read the stored value" while
// reading the caller's inputs. When store is nil the inputs are used, which is
// what every phase did before this existed.
func runDeclaredHooksHalfWithRowsAndStore(ctx context.Context, world ir.World, applicationID, patternID core.CanonicalID, inputs map[string]string, rows []map[core.CanonicalID]string, rule hook.Implementation, reach hook.Reach, half hookHalf, store *command.MemoryStore) (*cliHookReport, error) {
	runner := hook.Runner{World: world, Implementation: rule, Rows: rows}
	// A hook that declares `uses` promises a call. Give the runner the boundary
	// that can keep it: the Command invoker, with the pattern resolution
	// CommandPatternFor performs. The capability's inputs are the hook's own
	// inputs, bound through the resolved command pattern.
	invoker := command.Invoker{
		World:      world,
		Executor:   command.ReferenceExecutor{World: world},
		UnitOfWork: &command.MemoryUnitOfWork{},
		Authorizer: command.ReferenceAuthorizer{},
	}
	runner.Caller = hook.CommandCaller{
		Invoker:     invoker,
		Application: applicationID,
		Pattern: func(capability core.CanonicalID) (core.CanonicalID, bool) {
			pattern, err := hook.CommandPatternFor(world, applicationID, capability)
			if err != nil {
				return "", false
			}
			return pattern, true
		},
	}
	reads := attributeValues(inputs)
	if store != nil {
		reads = storeReads(world, applicationID, patternID, store, reads)
	}
	var report *hook.PhaseReport
	var err error
	switch half {
	case hookHalfBefore:
		report, err = runner.RunBeforeChange(ctx, applicationID, patternID, reads, reach)
	case hookHalfAfter:
		report, err = runner.RunAfterChange(ctx, applicationID, patternID, reads, reach)
	default:
		report, err = runner.RunReachable(ctx, applicationID, patternID, reads, reach)
	}
	if report == nil {
		return nil, err
	}
	out := &cliHookReport{PhaseReport: report, Pattern: patternID, Note: cliHookNote}
	// Say which declared phases this build can run at all, separately from
	// which phases ran this time.
	phaseReach := runner.PhaseReachOf(applicationID, patternID)
	out.PhaseReach = &phaseReach
	// Only a refusal names an outcome. The name is mapped through the declared
	// correspondence; a name with no Command counterpart stays empty rather than
	// being reported as a Command refusal reason.
	if name, ok := hook.CommandOutcomeFor(report.Outcome); ok {
		out.CommandOutcome = name
	}
	return out, err
}

// hookCallInputs binds, for each capability a pattern's hooks declare in
// `uses`, the inputs the Command boundary receives. The hook's own inputs are
// used as-is: this function does not invent a mapping from a hook's reads to a
// capability's parameters, because that correspondence is a declaration the
// hook does not currently carry. An unbound capability is reported as not
// called rather than called with made-up values.
func hookCallInputs(world ir.World, applicationID, patternID core.CanonicalID, inputs map[string]string) map[core.CanonicalID]map[string]string {
	bound := map[core.CanonicalID]map[string]string{}
	for i := range world.Applications {
		if world.Applications[i].ID != applicationID {
			continue
		}
		for _, pattern := range world.Applications[i].Patterns {
			if pattern.ID != patternID || pattern.Interaction == nil {
				continue
			}
			for _, declaration := range pattern.Interaction.Hooks {
				for _, capability := range declaration.Uses {
					if _, done := bound[capability]; done {
						continue
					}
					bound[capability] = copyInputs(inputs)
				}
			}
		}
	}
	return bound
}

// copyInputs returns a copy so a capability cannot widen the caller's map after
// the binding is recorded.
func copyInputs(inputs map[string]string) map[string]string {
	out := make(map[string]string, len(inputs))
	for name, value := range inputs {
		out[name] = value
	}
	return out
}

// attributeValues keys the command inputs by canonical attribute name so the
// hook boundary can look up what each phase declares.
func attributeValues(inputs map[string]string) map[core.CanonicalID]string {
	values := make(map[core.CanonicalID]string, len(inputs))
	for name, value := range inputs {
		values[core.CanonicalID(name)] = value
	}
	return values
}

// unknownViewInputs returns the -input names nothing in a view command reads.
// Dropping one would let a mistyped name, or a row id the save never compares,
// look as if it had been applied.
func unknownViewInputs(world ir.World, applicationID, patternID core.CanonicalID, plan applicationview.CommandPlan, values map[string]string) []string {
	known := map[string]bool{}
	for _, input := range plan.Inputs {
		known[input.Name] = true
	}
	for _, app := range world.Applications {
		if app.ID != applicationID {
			continue
		}
		for _, pattern := range app.Patterns {
			if pattern.ID != patternID || pattern.Interaction == nil {
				continue
			}
			for _, declared := range pattern.Interaction.Hooks {
				for _, read := range declared.Reads {
					known[string(read)] = true
				}
			}
		}
	}
	var unknown []string
	for name := range values {
		if !known[name] && !command.IsCheckInputName(name) {
			unknown = append(unknown, name)
		}
	}
	slices.Sort(unknown)
	return unknown
}

// hookReportHolds reports whether a list of phases holds a phase.
func hookReportHolds(list []string, value string) bool {
	for _, item := range list {
		if item == value {
			return true
		}
	}
	return false
}

// mergeHookReports joins the two halves of an applied run into the one report the
// CLI prints.
//
// The halves are separate runs, so each carries only what it saw. A refusal or a
// proposal belongs to the phase that produced it, and the order the halves were
// run in is the order the report lists.
func mergeHookReports(before, after *cliHookReport) *cliHookReport {
	if before == nil {
		return after
	}
	if after == nil {
		return before
	}
	out := &cliHookReport{
		PhaseReport: &hook.PhaseReport{
			Reasons: map[string]string{},
		},
		Pattern: before.Pattern,
		Note:    before.Note,
	}
	for _, source := range []*cliHookReport{before, after} {
		if source.PhaseReport == nil {
			continue
		}
		out.Executed = append(out.Executed, source.Executed...)
		out.Warned = append(out.Warned, source.Warned...)
		out.Skipped = append(out.Skipped, source.Skipped...)
		out.NotEvaluated = append(out.NotEvaluated, source.NotEvaluated...)
		for phase, reason := range source.Reasons {
			out.Reasons[phase] = reason
		}
		if source.Refused != "" {
			out.Refused = source.Refused
		}
		if source.Outcome != "" {
			out.Outcome = source.Outcome
		}
		for phase, produced := range source.Produced {
			if out.Produced == nil {
				out.Produced = map[string]hook.Produced{}
			}
			out.Produced[phase] = produced
		}
		if len(source.Uncalled) > 0 && out.Uncalled == nil {
			out.Uncalled = map[string][]core.CanonicalID{}
		}
		for phase, capabilities := range source.Uncalled {
			out.Uncalled[phase] = append(out.Uncalled[phase], capabilities...)
		}
		if len(source.Calls) > 0 && out.Calls == nil {
			out.Calls = map[string][]hook.CallOutcome{}
		}
		for phase, calls := range source.Calls {
			out.Calls[phase] = append(out.Calls[phase], calls...)
		}
	}
	out.CommandOutcome = before.CommandOutcome
	if after.CommandOutcome != "" {
		out.CommandOutcome = after.CommandOutcome
	}
	return out
}

// runAfterHalfRevertingOnRefusal consults the after-change phases, and puts the
// store back when one of them refuses.
//
// The effect was applied before this runs, so a refusal here comes after the
// change. Leaving the change in place would keep something the declaration did
// not accept; leaving the report silent about it would read as "nothing was
// applied". Both are avoided: the store is restored to the snapshot taken
// before the run, and the caller is told the effect was reverted.
//
// The reference rule never refuses, so the CLI's own runs do not reach the
// revert today. The path exists and is tested with a refusing rule, because the
// rule a plugin supplies is what makes it reachable — that is the boundary this
// function is written for.
func runAfterHalfRevertingOnRefusal(ctx context.Context, world ir.World, applicationID, patternID core.CanonicalID, inputs map[string]string, rule hook.Implementation, store *command.MemoryStore, snapshot command.StoreSnapshot, before *cliHookReport) (*cliHookReport, bool, error) {
	after, err := runDeclaredHooksHalfWithRowsAndStore(ctx, world, applicationID, patternID, inputs, nil, rule, hook.AppliedChangeReach{}, hookHalfAfter, store)
	merged := mergeHookReports(before, after)
	if err == nil {
		return merged, false, nil
	}
	store.Restore(snapshot)
	return merged, true, err
}

// storeReads replaces the caller-supplied values with what the store holds for
// the attributes each hook declares.
//
// Only declared attributes are asked for: the store is not searched for values
// the hook did not name, so a hook cannot pick up data outside its declaration.
// Attributes the store does not hold keep the caller's value, so a phase whose
// record was never written still reports the same unobserved/observed split it
// did before.
func storeReads(world ir.World, applicationID, patternID core.CanonicalID, store *command.MemoryStore, supplied map[core.CanonicalID]string) map[core.CanonicalID]string {
	pattern := hook.PatternFor(world, applicationID, patternID)
	if pattern == nil || pattern.Interaction == nil {
		return supplied
	}
	merged := make(map[core.CanonicalID]string, len(supplied))
	for attribute, value := range supplied {
		merged[attribute] = value
	}
	for _, declaration := range pattern.Interaction.Hooks {
		for attribute, value := range hook.ObserveFromStore(store, pattern, declaration.Reads) {
			merged[attribute] = value
		}
	}
	return merged
}
