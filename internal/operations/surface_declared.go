package operations

import (
	"fmt"
	"sort"
	"strings"
	"unicode/utf8"

	"tei/internal/application"
	"tei/internal/core"
	"tei/internal/ir"
	"tei/internal/semantic"
)

// declaredCommandKind is the operation kind of a declaration-only command:
// the command Pattern names a business procedure (a capability) and the
// derivation cannot read a data effect from it.
const declaredCommandKind = "command"

// DeclaredOperationKinds names the operation kinds the declared-pattern rule
// adds for a declaration that has no derived counterpart. They are not derived
// standard operations and they declare no data effect; the screen's closed
// vocabulary reads this list beside the derived kinds so the two cannot drift.
var DeclaredOperationKinds = []string{declaredCommandKind}

// declaredPatternPolicy is the whole rule for reading declared Application
// Patterns against the derived standard operations. It is covered by the
// surface rule fingerprint (through operationSurfaceRulePolicy), so changing
// the mapping without changing the rule version is a review failure.
//
// Two kinds are added by this rule, and only for declarations that name a
// subject but have no derived operation to replace: "command" (the operation a
// command Pattern is, when the capability's effect cannot be read as a standard
// write) and the declared read/list of a known subject. They are never executed
// through the surface: the surface stays a reading.
const declaredPatternPolicy = `declared-pattern-priority/v2
browse -> list and record -> read, on the declared data
command -> create or update, only when the referenced capability declares that
          effect on the same data and the derived operation is bound to it
an update command whose capability names outcomes, or that declares a transition,
is a named action operation:
  its id is the command Pattern's id, its binding is the capability, it keeps
  the capability's update effect on the same data, and it does not claim or
  replace the single derived update
a named action states its transition explicitly with an attribute, a source
  state, a fixed target state, and zero or more rule ids in requires
the source and fixed target values must fit the state attribute's declared
  value vocabulary and primitive type; an unreadable type or out-of-domain
  value is a missing-input gap
outcome names never stand for state values; a missing or unresolved transition
  is a missing-input gap and the action receives no standard operation contract
reference -> read, header-detail -> list and read, on the relation target data
a declaration replaces the derived operation of the same kind and target:
  origin becomes "overridden" and overriddenBy carries the pattern id
two declarations claiming one operation are a conflict; this rule does not choose
a declaration with no derived counterpart is listed as origin "declared" with a
  gap that names the missing derivation
a command whose capability declares no effect is a declared "command" operation
  on that capability, and the gap says it is out-of-scope: no write operation is
  invented to make a link appear
effects attached to interaction hooks or commands are not read by this rule: such
  an operation is human-gated and the unread effects are reported as a gap
`

// operationKey names one derived operation by its kind and target.
func operationKey(kind, target string) string {
	return kind + "\x00" + target
}

// relationTargets indexes Relation id to its target Data, keyed the same way the
// reference crosswalk does, so the two readings do not drift.
func relationTargets(world ir.World) map[core.CanonicalID]core.CanonicalID {
	out := map[core.CanonicalID]core.CanonicalID{}
	for _, namespace := range world.Semantics {
		for _, data := range namespace.Data {
			for _, relation := range data.Relations {
				if relation.Target == "" {
					continue
				}
				if _, exists := out[relation.ID]; !exists {
					out[relation.ID] = relation.Target
				}
			}
		}
	}
	return out
}

// patternCandidate is one way a declared Pattern reads as one operation kind on
// one subject. binding is set only for a command, where the declaration names the
// capability that must be the execution binding of the derived operation.
// relation records the read-through that decided the subject, so the provenance
// can be written into the declared operation's basis.
type patternCandidate struct {
	kind            string
	target          core.CanonicalID
	binding         string
	relation        core.CanonicalID
	namedTransition bool
}

// patternProblem is a declaration the rule cannot read as a derived operation.
// It uses the operation-surface gap vocabulary so a reader does not learn a
// second set of names. A problem is reported next to any candidate the same
// declaration produced: a command can be listed as a declared operation and
// still carry the gap that says why it replaces nothing.
type patternProblem struct {
	target string
	kind   string
	reason string
	detail string
}

// resolveDeclaredPattern reads one Pattern as operation kinds. Candidates may be
// empty (the declaration names no subject at all), and problems may be empty (the
// declaration was read cleanly).
func resolveDeclaredPattern(
	pattern application.Pattern,
	relations map[core.CanonicalID]core.CanonicalID,
	index surfaceIndex,
) ([]patternCandidate, []patternProblem) {
	dataKind := func(kind string) ([]patternCandidate, []patternProblem) {
		if pattern.Data == "" {
			return nil, []patternProblem{{
				kind: kind, reason: "missing-semantics",
				detail: "pattern " + string(pattern.ID) + " declares no data",
			}}
		}
		return []patternCandidate{{kind: kind, target: pattern.Data}}, nil
	}

	relationKinds := func(kinds ...string) ([]patternCandidate, []patternProblem) {
		if pattern.Relation == "" {
			return nil, []patternProblem{{
				kind: kinds[0], reason: "missing-semantics",
				detail: "pattern " + string(pattern.ID) + " declares no relation",
			}}
		}
		target, ok := relations[pattern.Relation]
		if !ok || target == "" {
			return nil, []patternProblem{{
				kind: kinds[0], reason: "missing-input",
				detail: "relation " + string(pattern.Relation) + " has no declared target data",
			}}
		}
		out := make([]patternCandidate, 0, len(kinds))
		for _, kind := range kinds {
			out = append(out, patternCandidate{kind: kind, target: target, relation: pattern.Relation})
		}
		return out, nil
	}

	switch pattern.Kind {
	case application.PatternBrowse:
		return dataKind("list")
	case application.PatternRecord:
		return dataKind("read")
	case application.PatternReference:
		return relationKinds("read")
	case application.PatternHeaderDetail:
		return relationKinds("list", "read")
	case application.PatternCommand:
		if pattern.Capability == "" {
			return nil, []patternProblem{{
				kind: declaredCommandKind, reason: "missing-semantics",
				detail: "pattern " + string(pattern.ID) + " declares no capability",
			}}
		}
		capability, ok := index.capabilities[pattern.Capability]
		if !ok {
			// The command names a procedure that is not declared. The named
			// subject is the capability, which §3 of the design admits as a
			// business procedure target; no data is invented for it.
			// The candidate and the problem are built as variables first, so
			// the composite literals have one spelling every gofmt agrees on:
			// a return of two nested literals is indented differently by
			// go1.26 and go1.27, and the file must not depend on which ran.
			candidate := []patternCandidate{{kind: declaredCommandKind, target: pattern.Capability}}
			problem := []patternProblem{{
				target: string(pattern.Capability), kind: declaredCommandKind, reason: "missing-input",
				detail: "capability " + string(pattern.Capability) + " is not declared",
			}}
			return candidate, problem
		}
		if capability.Effect == nil {
			// A read-only command has no derived write operation to replace. The
			// rule never adds an effect to make the link appear.
			candidate := []patternCandidate{{kind: declaredCommandKind, target: pattern.Capability}}
			problem := []patternProblem{{
				target: string(pattern.Capability), kind: declaredCommandKind, reason: "out-of-scope",
				detail: "pattern " + string(pattern.ID) + ": capability " +
					string(pattern.Capability) + " declares no effect, so no derived write operation exists to replace",
			}}
			return candidate, problem
		}
		var kind string
		switch capability.Effect.Kind {
		case semantic.DataEffectCreate:
			kind = "create"
		case semantic.DataEffectUpdate:
			kind = "update"
		default:
			candidate := []patternCandidate{{kind: declaredCommandKind, target: pattern.Capability}}
			problem := []patternProblem{{
				target: string(capability.Effect.Data), kind: declaredCommandKind, reason: "out-of-scope",
				detail: "pattern " + string(pattern.ID) + ": effect " + string(capability.Effect.Kind) +
					" has no standard operation in this rule",
			}}
			return candidate, problem
		}
		// A named outcome on an update capability makes the command an authored
		// action, not another spelling of the one generic update. The operation
		// id is the Pattern's id, so two commands can keep their separate ids
		// while both carry the same update effect. The source/target state and
		// extra rules come only from the Pattern's transition clause; the caller
		// validates them and never infers them from the outcome names.
		if kind == "update" && (len(capability.Outcomes) > 0 || pattern.Transition != nil) {
			return []patternCandidate{{
				kind: kind, target: capability.Effect.Data, binding: string(pattern.Capability),
				namedTransition: true,
			}}, nil
		}
		return []patternCandidate{{
			kind: kind, target: capability.Effect.Data, binding: string(pattern.Capability),
		}}, nil
	default:
		return nil, []patternProblem{{
			kind: string(pattern.Kind), reason: "out-of-scope",
			detail: "pattern " + string(pattern.ID) + " has a kind this rule does not read",
		}}
	}
}

// declaredAutonomy decides the autonomy class of an operation that a declaration
// introduces or replaces. A declaration that attaches interaction hooks or
// commands may carry effects this rule does not read, so it is human-gated. A
// declaration that replaces a derived write operation without such hooks keeps
// that class. A declared command is human-gated: the surface has not resolved
// its effect.
func declaredAutonomy(pattern application.Pattern, kind string, replaced *Operation) string {
	if hasInteractionEffects(pattern) {
		return "human-gated"
	}
	switch kind {
	case "create", "update":
		if replaced != nil {
			return replaced.Autonomy
		}
		return "attended"
	case "list", "read":
		return "unattended"
	default:
		return "human-gated"
	}
}

func hasInteractionEffects(pattern application.Pattern) bool {
	return pattern.Interaction != nil &&
		(len(pattern.Interaction.Hooks) > 0 || len(pattern.Interaction.Commands) > 0)
}

func hasGapFor(gaps []SurfaceGap, target, kind string) bool {
	for _, gap := range gaps {
		if gap.Target == target && gap.Kind == kind {
			return true
		}
	}
	return false
}

func quoteOrNone(value string) string {
	if value == "" {
		return "no execution binding"
	}
	return value
}

// declaredBasis names the declaration an operation came from. The optional
// relation read-through is written into the basis so the reader can see that a
// relation target, not a mapping, decided the subject (§7 appendix item 1).
func declaredBasis(pattern application.Pattern, candidate patternCandidate) string {
	basis := "declared:" + string(pattern.ID)
	if candidate.relation != "" {
		basis += " via relation " + string(candidate.relation)
	}
	return basis
}

// patternIDFromDeclaredBasis reads the pattern identifier out of a operation
// basis written by declaredBasis. A basis that does not carry the declared
// prefix yields an empty id.
func patternIDFromDeclaredBasis(basis string) string {
	rest, ok := strings.CutPrefix(basis, "declared:")
	if !ok {
		return ""
	}
	if space := strings.IndexByte(rest, ' '); space >= 0 {
		return rest[:space]
	}
	return rest
}

type declaredClaim struct {
	patternID string
	pattern   application.Pattern
	candidate patternCandidate
}

// DeclaredPatternClaim is one operation kind and subject a declared Pattern
// claims, with the pattern id and the capability that must be its binding.
// It is exported so a consumer (the design artifacts' consistency check) can
// verify that a declared operation really comes from an authored Pattern
// instead of inventing a second mapping rule.
type DeclaredPatternClaim struct {
	Pattern string
	Kind    string
	Target  string
	Binding string
}

// DeclaredPatternClaims returns every claim the application's declared Patterns
// make, in pattern-id order. Declarations whose subject cannot be resolved are
// left out; the operation surface reports those as gaps, and this function does
// not turn them into links.
func DeclaredPatternClaims(world ir.World, app application.Application) []DeclaredPatternClaim {
	index := newSurfaceIndex(world)
	relations := relationTargets(world)
	patterns := append([]application.Pattern(nil), app.Patterns...)
	sort.Slice(patterns, func(i, j int) bool { return patterns[i].ID < patterns[j].ID })
	out := []DeclaredPatternClaim{}
	for _, pattern := range patterns {
		candidates, _ := resolveDeclaredPattern(pattern, relations, index)
		for _, candidate := range candidates {
			out = append(out, DeclaredPatternClaim{
				Pattern: string(pattern.ID),
				Kind:    candidate.kind,
				Target:  string(candidate.target),
				Binding: candidate.binding,
			})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Pattern != out[j].Pattern {
			return out[i].Pattern < out[j].Pattern
		}
		if out[i].Kind != out[j].Kind {
			return out[i].Kind < out[j].Kind
		}
		return out[i].Target < out[j].Target
	})
	return out
}

// MatchesDeclaredClaim reports whether the operation's basis names the pattern
// claim for this kind and subject. It is the one shared reading of the declared
// basis format for consumers.
func MatchesDeclaredClaim(operation Operation, claim DeclaredPatternClaim) bool {
	if operation.Kind != claim.Kind || operation.Target != claim.Target {
		return false
	}
	return patternIDFromDeclaredBasis(operation.Basis) == claim.Pattern
}

// applyDeclaredPatternLinks applies the design's priority rule (§7): a declared
// Pattern replaces the derived operation of the same kind and target, the
// replaced operation keeps its entry with origin "overridden" and the pattern id
// in overriddenBy, and a declaration with no derived counterpart is listed as
// origin "declared" together with the gap that says what derivation was missing.
//
// Two declarations that claim one operation are reported as a conflict and
// neither one is applied: the rule never picks a winner. An update command
// whose capability names outcomes is a named action operation instead: it
// keeps its own id and binding beside the shared update effect and does not
// claim the one derived update. It only reads: no identifier, operation or
// acceptance is written back to the World, and the result is not execution
// authority.
func applyDeclaredPatternLinks(
	world ir.World,
	app application.Application,
	index surfaceIndex,
	derived []Operation,
	gaps []SurfaceGap,
) ([]Operation, []SurfaceGap, []SurfaceConflict) {
	relations := relationTargets(world)
	ops := append([]Operation(nil), derived...)
	byKey := map[string]int{}
	for i := range ops {
		byKey[operationKey(ops[i].Kind, ops[i].Target)] = i
	}

	patterns := append([]application.Pattern(nil), app.Patterns...)
	sort.Slice(patterns, func(i, j int) bool { return patterns[i].ID < patterns[j].ID })

	addedGaps := []SurfaceGap{}
	claims := map[string][]declaredClaim{}
	namedTransitions := []declaredClaim{}

	// Phase 1: read every declaration, collect the operations it claims, and
	// report the declarations (or parts of them) the rule could not read.
	for _, pattern := range patterns {
		candidates, problems := resolveDeclaredPattern(pattern, relations, index)
		for _, problem := range problems {
			addedGaps = append(addedGaps, SurfaceGap{
				Target: problem.target, Kind: problem.kind,
				Reason: problem.reason, Detail: problem.detail,
			})
		}
		if hasInteractionEffects(pattern) {
			for _, candidate := range candidates {
				if candidate.namedTransition {
					continue
				}
				addedGaps = append(addedGaps, SurfaceGap{
					Target: string(candidate.target), Kind: candidate.kind, Reason: "out-of-scope",
					Detail: "pattern " + string(pattern.ID) +
						" attaches interaction hooks or commands; this rule does not read their effects",
				})
			}
		}
		for _, candidate := range candidates {
			if candidate.namedTransition {
				namedTransitions = append(namedTransitions, declaredClaim{
					patternID: string(pattern.ID), pattern: pattern, candidate: candidate,
				})
				continue
			}
			key := operationKey(candidate.kind, string(candidate.target))
			claims[key] = append(claims[key], declaredClaim{
				patternID: string(pattern.ID), pattern: pattern, candidate: candidate,
			})
		}
	}

	// Phase 2: decide each claimed operation. A claim with more than one
	// declaration is a conflict, not a choice.
	keys := make([]string, 0, len(claims))
	for key := range claims {
		keys = append(keys, key)
	}
	sort.Strings(keys)

	conflicts := []SurfaceConflict{}
	for _, key := range keys {
		group := claims[key]
		if len(group) > 1 {
			names := make([]string, 0, len(group))
			for _, claim := range group {
				names = append(names, claim.patternID)
			}
			sort.Strings(names)
			conflicts = append(conflicts, SurfaceConflict{
				Application: string(app.ID),
				Target:      string(group[0].candidate.target), Kind: group[0].candidate.kind,
				Detail: "patterns " + joinNames(names) +
					" both claim this operation; this rule does not choose one",
			})
			continue
		}

		claim := group[0]
		if i, ok := byKey[key]; ok {
			op := &ops[i]
			if claim.candidate.binding != "" && op.Binding != claim.candidate.binding {
				// The derived write operation is bound to another capability.
				// Two ways to execute one operation are not silently merged.
				conflicts = append(conflicts, SurfaceConflict{
					Application: string(app.ID),
					Target:      string(claim.candidate.target), Kind: claim.candidate.kind,
					Detail: "pattern " + claim.patternID + " names capability " + claim.candidate.binding +
						" but the derived operation is bound to " + quoteOrNone(op.Binding),
				})
				continue
			}
			op.Origin = "overridden"
			op.OverriddenBy = claim.patternID
			op.Autonomy = declaredAutonomy(claim.pattern, claim.candidate.kind, op)
			continue
		}

		// A declaration with no derived counterpart is listed as declared so a
		// reader can see the authored operation, and the gap names what the
		// derivation was missing instead of filling it with a default.
		op := Operation{
			ID:       declaredOperationID(app, claim.pattern, claim.candidate),
			Kind:     claim.candidate.kind,
			Target:   string(claim.candidate.target),
			Origin:   "declared",
			Autonomy: declaredAutonomy(claim.pattern, claim.candidate.kind, nil),
			Basis:    declaredBasis(claim.pattern, claim.candidate),
		}
		if claim.candidate.binding != "" {
			op.Binding = claim.candidate.binding
			switch claim.candidate.kind {
			case "create":
				op.Effects = []string{"create:" + string(claim.candidate.target)}
			case "update":
				op.Effects = []string{"update:" + string(claim.candidate.target)}
			}
			if rules := index.effectRules[core.CanonicalID(claim.candidate.binding)]; len(rules) > 0 {
				op.EffectRules = append([]string(nil), rules...)
			}
		}
		if periodID, rejects := periodFields(index, claim.candidate.target); periodID != "" {
			op.Period = periodID
			op.PeriodRejects = rejects
		}
		byKey[key] = len(ops)
		ops = append(ops, op)
		// A command kind is added by this rule alone: there is never a derived
		// "command" operation to replace, and its own problem already says why.
		// Only standard kinds get the generic "no derived counterpart" gap.
		if claim.candidate.kind != declaredCommandKind && !hasGapFor(gaps, string(claim.candidate.target), claim.candidate.kind) {
			addedGaps = append(addedGaps, SurfaceGap{
				Target: string(claim.candidate.target), Kind: claim.candidate.kind, Reason: "missing-input",
				Detail: "declared pattern " + claim.patternID + " has no derived " +
					claim.candidate.kind + " operation on " + string(claim.candidate.target) + " to replace",
			})
		}
	}

	// A named update action keeps its own operation id even though it shares
	// the update effect with another action. The standard update stays in the
	// surface: these are additional named operations, not replacements for it.
	// The declaration has no source state or guard slot yet, so the missing
	// transition precondition is stated as a gap and is not guessed from the
	// outcome name.
	seenOperationIDs := map[string]bool{}
	for i := range ops {
		seenOperationIDs[ops[i].ID] = true
	}
	for _, claim := range namedTransitions {
		target := string(claim.candidate.target)
		templateIndex, ok := byKey[operationKey("update", target)]
		if !ok {
			addedGaps = append(addedGaps, SurfaceGap{
				Target: target, Kind: "update", Reason: "missing-input",
				Detail: "pattern " + claim.patternID +
					" names a named update action, but no derived update operation on " +
					target + " exists to carry the shared write contract",
			})
			continue
		}
		declaredTransition, problem := declaredTransitionForNamedAction(claim, index)
		op := namedTransitionOperation(ops[templateIndex], claim, index)
		if seenOperationIDs[op.ID] {
			addedGaps = append(addedGaps, SurfaceGap{
				Target: target, Kind: "update", Reason: "missing-input",
				Detail: "named update action pattern " + claim.patternID +
					" cannot keep its operation id because another operation already uses it",
			})
			continue
		}
		if problem == "" {
			op.Transition = declaredTransition.Transition
			op.TransitionGuards = declaredTransition.Guards
			op.TransitionGuardReads = declaredTransition.GuardReads
			seen := map[string]bool{}
			for _, precondition := range op.Preconditions {
				seen[precondition] = true
			}
			for _, required := range declaredTransition.Transition.Requires {
				if !seen[string(required)] {
					op.Preconditions = append(op.Preconditions, string(required))
					seen[string(required)] = true
				}
			}
			sort.Strings(op.Preconditions)
		}
		ops = append(ops, op)
		seenOperationIDs[op.ID] = true
		if problem != "" {
			addedGaps = append(addedGaps, SurfaceGap{
				Target: target, Kind: "update", Reason: "missing-input",
				Detail: "pattern " + claim.patternID + " names an update action, but " + problem +
					"; the operation id and shared effect are kept, while no transition precondition contract is derived",
			})
		}
	}

	gaps = append(gaps, addedGaps...)
	gaps = dedupeGaps(gaps)
	sortGaps(gaps)
	conflicts = dedupeConflicts(conflicts)
	sortConflicts(conflicts)
	return ops, gaps, conflicts
}

// declaredTransitionForNamedAction reads only the explicit declaration on the
// command Pattern. Outcome names are business results, not state values. An
// absent or unresolved declaration returns a gap text; it never guesses a
// source state, target state or guard.
type transitionDeclaration struct {
	Transition *application.Transition
	Guards     []semantic.RuleDirectReads
	GuardReads []core.CanonicalID
}

func declaredTransitionForNamedAction(claim declaredClaim, index surfaceIndex) (transitionDeclaration, string) {
	declared := claim.pattern.Transition
	if declared == nil {
		return transitionDeclaration{}, "the declaration has no transition clause"
	}
	target, ok := index.data[claim.candidate.target]
	if !ok {
		return transitionDeclaration{}, "the transition target data is not declared"
	}
	attributes := map[core.CanonicalID]semantic.Attribute{}
	for _, attribute := range target.Attributes {
		attributes[attribute.ID] = attribute
	}
	if declared.Attribute == "" {
		return transitionDeclaration{}, "the transition names no state attribute"
	}
	stateAttribute, ok := attributes[declared.Attribute]
	if !ok {
		return transitionDeclaration{}, "transition attribute " + string(declared.Attribute) + " is not an attribute of " + string(claim.candidate.target)
	}
	if declared.From == "" || declared.To == "" {
		return transitionDeclaration{}, "the transition must state both its source state and fixed target state"
	}
	if problem := stateValueProblem(index.types, stateAttribute, declared.From); problem != "" {
		return transitionDeclaration{}, "the transition source state " + problem
	}
	if problem := stateValueProblem(index.types, stateAttribute, declared.To); problem != "" {
		return transitionDeclaration{}, "the transition fixed target state " + problem
	}
	requires := append([]core.CanonicalID(nil), declared.Requires...)
	sort.Slice(requires, func(i, j int) bool { return requires[i] < requires[j] })
	seen := map[core.CanonicalID]bool{}
	declaredOperators := operatorsForIndex(index)
	guards := make([]semantic.RuleDirectReads, 0, len(requires))
	readSet := map[core.CanonicalID]bool{}
	for _, id := range requires {
		if seen[id] {
			return transitionDeclaration{}, "transition requires validation " + string(id) + " more than once"
		}
		seen[id] = true
		validation, ok := index.validations[id]
		if !ok {
			return transitionDeclaration{}, "transition requires validation " + string(id) + ", which is not declared"
		}
		if validation.Kind == semantic.ValidationOperator {
			if _, ok := index.operators[validation.Operator]; !ok {
				return transitionDeclaration{}, "transition requires validation " + string(id) + ", whose operator " + string(validation.Operator) + " is not declared"
			}
		}
		reads, err := semantic.ProjectRuleDirectReads(validation, declaredOperators)
		if err != nil {
			return transitionDeclaration{}, "transition requires validation " + string(id) + ", whose stored read projection is unresolved: " + err.Error()
		}
		guardReads, problem := singleRowGuardReads(reads, attributes, claim.candidate.target)
		if problem != "" {
			return transitionDeclaration{}, "transition requires validation " + string(id) + ": " + problem
		}
		guards = append(guards, reads)
		for _, attribute := range guardReads {
			readSet[attribute] = true
		}
	}
	guardReads := make([]core.CanonicalID, 0, len(readSet))
	for attribute := range readSet {
		guardReads = append(guardReads, attribute)
	}
	sort.Slice(guardReads, func(i, j int) bool { return guardReads[i] < guardReads[j] })
	return transitionDeclaration{
		Transition: &application.Transition{
			Attribute: declared.Attribute,
			From:      declared.From,
			To:        declared.To,
			Requires:  requires,
		},
		Guards:     guards,
		GuardReads: guardReads,
	}, ""
}

func operatorsForIndex(index surfaceIndex) []semantic.Operator {
	ids := make([]core.CanonicalID, 0, len(index.operators))
	for id := range index.operators {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	out := make([]semantic.Operator, 0, len(ids))
	for _, id := range ids {
		out = append(out, index.operators[id])
	}
	return out
}

// singleRowGuardReads keeps only the existing Validation kinds and Operator
// signatures that read attributes of the one saved row. The returned
// attributes are the stored inputs an expected-state comparison must cover for
// a decision made before the save to remain true in the same UPDATE. A rule
// that reads relation rows is not made single-row here.
func singleRowGuardReads(reads semantic.RuleDirectReads, attributes map[core.CanonicalID]semantic.Attribute, target core.CanonicalID) ([]core.CanonicalID, string) {
	if reads.Relation != "" || reads.GroupBy != "" || reads.OpenEnded {
		return nil, fmt.Sprintf("validation %s reads relation state, not one stored row", reads.Rule)
	}
	collected := make([]core.CanonicalID, 0, len(reads.Inputs)+1)
	switch reads.Kind {
	case semantic.ValidationPositive:
		collected = append(collected, reads.Attribute)
	case semantic.ValidationNotAfter, semantic.ValidationRequiredIf:
		if reads.Compared == "" {
			return nil, fmt.Sprintf("validation %s has no comparison attribute for its single-row guard read", reads.Rule)
		}
		collected = append(collected, reads.Attribute, reads.Compared)
	case semantic.ValidationOperator:
		for _, input := range reads.Inputs {
			if input.OfEachRow {
				return nil, fmt.Sprintf("validation %s reads every row of a relation through input %s, not one stored row", reads.Rule, input.Name)
			}
			if input.IsLiteral {
				continue
			}
			if input.Attribute == "" {
				return nil, fmt.Sprintf("validation %s input %s names neither a stored attribute nor a literal", reads.Rule, input.Name)
			}
			collected = append(collected, input.Attribute)
		}
		if len(collected) == 0 {
			return nil, fmt.Sprintf("validation %s reads no stored attribute on the saved row", reads.Rule)
		}
	case semantic.ValidationRelationUnique, semantic.ValidationNoOverlap:
		return nil, fmt.Sprintf("validation %s kind %s reads relation rows, not one stored row", reads.Rule, reads.Kind)
	default:
		return nil, fmt.Sprintf("validation %s kind %s is not a supported single-row guard", reads.Rule, reads.Kind)
	}
	sort.Slice(collected, func(i, j int) bool { return collected[i] < collected[j] })
	unique := collected[:0]
	for _, attribute := range collected {
		if len(unique) > 0 && unique[len(unique)-1] == attribute {
			continue
		}
		if _, ok := attributes[attribute]; !ok {
			return nil, fmt.Sprintf("guard reads attribute %s, which is not an attribute of %s", attribute, target)
		}
		unique = append(unique, attribute)
	}
	return unique, ""
}

// stateValueProblem checks a declared state literal against the state
// attribute's existing value vocabulary and type declaration. It does not
// define a new validation language: it reads semantic.Type's own Values and
// the parsers the semantic contract already uses for numbers, dates and
// truths. If the type cannot be read, the transition stops rather than treating
// an unchecked literal as compatible.
func stateValueProblem(types map[core.CanonicalID]semantic.Type, attribute semantic.Attribute, value string) string {
	if value == "" {
		return "must not be empty"
	}
	if vocabulary, declared := semantic.EffectiveTypeValues(types, attribute.TypeRef); declared {
		inDomain := false
		for _, allowed := range vocabulary {
			if value == allowed {
				inDomain = true
				break
			}
		}
		if !inDomain {
			return fmt.Sprintf("%q is outside the declared value domain of %s (%s)", value, attribute.TypeRef, strings.Join(vocabulary, ", "))
		}
	}
	root := attribute.TypeRef
	seen := map[core.CanonicalID]bool{}
	for {
		if seen[root] {
			return fmt.Sprintf("cannot be checked because type %s has an alias cycle", attribute.TypeRef)
		}
		seen[root] = true
		typ, known := types[root]
		if !known {
			return fmt.Sprintf("cannot be checked because type %s is not declared", root)
		}
		if typ.Kind != semantic.TypeAlias {
			break
		}
		if typ.Underlying == "" {
			return fmt.Sprintf("cannot be checked because alias %s names no underlying type", root)
		}
		root = typ.Underlying
	}
	switch root {
	case "std.integer":
		number, err := semantic.ParseOperatorCaseValue(value)
		if err != nil || !number.IsInt() {
			return fmt.Sprintf("%q is not an integer for type %s", value, attribute.TypeRef)
		}
	case "std.decimal", "std.money":
		if _, err := semantic.ParseOperatorCaseValue(value); err != nil {
			return fmt.Sprintf("%q is not a decimal for type %s", value, attribute.TypeRef)
		}
	case "std.date":
		if _, err := semantic.ParseCalendarDate(value); err != nil {
			return fmt.Sprintf("%q is not a calendar date for type %s", value, attribute.TypeRef)
		}
	case "std.boolean":
		if _, err := semantic.ParseOperatorTruthValue(value); err != nil {
			return fmt.Sprintf("%q is not a truth for type %s", value, attribute.TypeRef)
		}
	case "std.text", "std.code", "std.identifier", "std.datetime", "std.time", "std.binary", "std.json":
		// These primitives have no narrower literal reader in this package.
		// The declared value vocabulary above, when present, is still enforced.
	default:
		return fmt.Sprintf("cannot be checked because type %s has no transition-state value reader", attribute.TypeRef)
	}
	if attribute.MaxLength != nil && utf8.RuneCountInString(value) > *attribute.MaxLength {
		return fmt.Sprintf("has %d characters, exceeding the declared max-length %d of %s", utf8.RuneCountInString(value), *attribute.MaxLength, attribute.TypeRef)
	}
	return ""
}

// namedTransitionOperation copies the standard update's typed contract fields
// to an explicit action operation. It keeps a distinct operation id and its
// own capability binding, while the effect stays the one shared update effect.
// State and extra business conditions come only from the declared transition;
// this helper does not infer them from outcome names.
func namedTransitionOperation(base Operation, claim declaredClaim, index surfaceIndex) Operation {
	op := base
	op.ID = claim.patternID
	op.Kind = "update"
	op.Target = string(claim.candidate.target)
	op.Origin = "derived"
	op.OverriddenBy = ""
	op.Inputs = append([]string(nil), base.Inputs...)
	op.Preconditions = append([]string(nil), base.Preconditions...)
	op.Effects = []string{"update:" + op.Target}
	op.Concurrency = base.Concurrency
	op.Binding = claim.candidate.binding
	op.EffectRules = nil
	if rules := index.effectRules[core.CanonicalID(claim.candidate.binding)]; len(rules) > 0 {
		op.EffectRules = append([]string(nil), rules...)
	}
	op.Period = base.Period
	op.PeriodRejects = append([]string(nil), base.PeriodRejects...)
	op.Autonomy = declaredAutonomy(claim.pattern, "update", &base)
	op.Basis = declaredBasis(claim.pattern, claim.candidate)
	return op
}

// declaredOperationID names a declared operation. A derived counterpart would
// use the same app.kind.subject shape; a declaration with no counterpart keeps
// that shape too, except a command, whose subject is the business procedure it
// names: that operation is named by its Pattern, because it is not the derived
// standard operation of any data.
func declaredOperationID(app application.Application, pattern application.Pattern, candidate patternCandidate) string {
	if candidate.kind == declaredCommandKind {
		return string(pattern.ID)
	}
	return operationID(app.ID, candidate.kind, candidate.target)
}

// joinNames joins two or more pattern ids for a conflict sentence.
func joinNames(names []string) string {
	out := ""
	for i, name := range names {
		if i > 0 {
			out += " and "
		}
		out += name
	}
	return out
}

func dedupeConflicts(conflicts []SurfaceConflict) []SurfaceConflict {
	seen := map[string]struct{}{}
	out := make([]SurfaceConflict, 0, len(conflicts))
	for _, conflict := range conflicts {
		key := conflict.Application + "\x00" + conflict.Target + "\x00" + conflict.Kind + "\x00" + conflict.Detail
		if _, exists := seen[key]; exists {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, conflict)
	}
	return out
}

func sortConflicts(conflicts []SurfaceConflict) {
	sort.Slice(conflicts, func(i, j int) bool {
		if conflicts[i].Application != conflicts[j].Application {
			return conflicts[i].Application < conflicts[j].Application
		}
		if conflicts[i].Target != conflicts[j].Target {
			return conflicts[i].Target < conflicts[j].Target
		}
		if conflicts[i].Kind != conflicts[j].Kind {
			return conflicts[i].Kind < conflicts[j].Kind
		}
		return conflicts[i].Detail < conflicts[j].Detail
	})
}
