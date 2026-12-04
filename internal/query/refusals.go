package query

import (
	"fmt"
	"sort"
)

// A refusal is where the analysis declined to claim something. #2387 QX-03
// requires that a same-named-but-different scope, a correlated reference, or an
// unresolved table or column never be joined to the wrong scope, and that a
// partial analysis, an opaque operation or an unsupported operation be shown as
// unresolved/unsupported rather than silently producing a plausible lineage.
//
// DeriveFromAnalysis already declines those joins: it falls back to "name-only"
// rather than guessing. What was missing is that the *reason* never reached a
// reader -- the field simply had a weaker resolution value and a consumer could
// not tell "resolved differently" from "refused". This file records the reason.

// RefusalKind is why a claim was declined.
type RefusalKind string

const (
	// RefusalDuplicateScope means two scopes share an ID, so a reference naming
	// that ID cannot be attributed to one of them.
	RefusalDuplicateScope RefusalKind = "duplicate-scope"
	// RefusalScopeChain means the scope's declared ancestry is not a valid
	// chain, so a lexical lookup across it would be a guess.
	RefusalScopeChain RefusalKind = "invalid-scope-chain"
	// RefusalCorrelation means a correlated reference did not name a strict
	// ancestor of the referencing scope, so it is not a valid outer reference.
	RefusalCorrelation RefusalKind = "invalid-correlation"
	// RefusalAmbiguousSource means more than one eligible source could have
	// supplied the column, so no one of them is preferred.
	RefusalAmbiguousSource RefusalKind = "ambiguous-source"
	// RefusalUnknownSource means an eligible source in the scope was not
	// resolved, so its columns are unknown and no attribution is safe.
	RefusalUnknownSource RefusalKind = "unknown-source"
	// RefusalOpaqueOperation means the analysis could not describe an
	// operation, so anything downstream of it is unsupported.
	RefusalOpaqueOperation RefusalKind = "opaque-operation"
	// RefusalPartialAnalysis means the analysis as a whole did not cover
	// everything, so a missing claim may be a coverage gap rather than an
	// absence.
	RefusalPartialAnalysis RefusalKind = "partial-analysis"
)

// Refusal is one declined claim, located so a reader can act on it.
type Refusal struct {
	// Kind is why the claim was declined.
	Kind RefusalKind `json:"kind"`
	// ScopeID is the scope the claim would have been made in, when known.
	ScopeID string `json:"scopeId,omitempty"`
	// Field is the field or occurrence the claim was about, when known.
	Field string `json:"field,omitempty"`
	// Detail says what was refused, in the analysis's own terms.
	Detail string `json:"detail"`
}

// Describe renders the refusal in one line for a status output.
func (r Refusal) Describe() string {
	where := ""
	if r.ScopeID != "" {
		where = " in " + r.ScopeID
	}
	if r.Field != "" {
		where += " at " + r.Field
	}
	return string(r.Kind) + where + ": " + r.Detail
}

// Refusals collects every claim the derivation declined, in a stable order.
//
// The list is additive: DeriveFromAnalysis does not build it, because the
// derivation must keep producing the same DerivedIR it always has and a caller
// that does not ask for refusals must not pay for them. RefusalsFromIR derives
// the list from what the IR already records, so it can be computed at any time
// from an existing artifact.
type Refusals struct {
	// Query names the query the refusals belong to.
	Query string `json:"query"`
	// Items are the declined claims, sorted so two readings agree.
	Items []Refusal `json:"items"`
	// Unresolved names what the list itself does not decide, so a partial list
	// is not read as "nothing else was refused".
	Unresolved []string `json:"unresolved,omitempty"`
}

// Count returns how many refusals of one kind were recorded.
func (r Refusals) Count(kind RefusalKind) int {
	count := 0
	for _, item := range r.Items {
		if item.Kind == kind {
			count++
		}
	}
	return count
}

// Has reports whether any refusal of the kind was recorded.
func (r Refusals) Has(kind RefusalKind) bool { return r.Count(kind) > 0 }

// RefusalsFromIR derives the declined claims from an existing DerivedIR.
//
// It reads only what the derivation already wrote, so it cannot add a claim the
// derivation did not make; it can only explain one the derivation declined.
// A field whose resolution is "name-only" is a declined attribution: the
// derivation found a name but would not say which source it came from. The
// reason is inferred from the IR's own state (duplicate scopes, unresolved
// sources, physical/logical both matching), never from the SQL text.
func RefusalsFromIR(ir DerivedIR) Refusals {
	refusals := Refusals{
		Query: string(ir.Query),
		Items: []Refusal{},
		Unresolved: []string{
			"refusal-reasons-are-inferred-from-the-IR-not-from-the-SQL",
			"a-refusal-does-not-say-the-query-is-wrong",
		},
	}

	// Two scopes with one ID make every reference to that ID unattributable.
	seen := map[string]int{}
	for _, scope := range ir.Scopes {
		seen[scope.ID]++
	}
	duplicateScopes := map[string]bool{}
	for id, count := range seen {
		if count > 1 {
			duplicateScopes[id] = true
			refusals.Items = append(refusals.Items, Refusal{
				Kind: RefusalDuplicateScope, ScopeID: id,
				Detail: fmt.Sprintf("%d scopes share this ID, so a reference to it has no single owner", count),
			})
		}
	}

	// A scope whose declared parent is missing breaks the lexical chain.
	known := map[string]bool{}
	for _, scope := range ir.Scopes {
		known[scope.ID] = true
	}
	for _, scope := range ir.Scopes {
		if scope.ParentID == "" {
			continue
		}
		if !known[scope.ParentID] {
			refusals.Items = append(refusals.Items, Refusal{
				Kind: RefusalScopeChain, ScopeID: scope.ID,
				Detail: fmt.Sprintf("the declared parent %s is not a known scope", scope.ParentID),
			})
		}
	}

	// A correlated reference whose outer scope is not a strict ancestor cannot
	// be an outer reference.
	parents := map[string]string{}
	for _, scope := range ir.Scopes {
		parents[scope.ID] = scope.ParentID
	}
	for _, field := range ir.Fields {
		if !field.Correlated {
			continue
		}
		if !isStrictAncestorID(parents, field.ScopeID, field.OuterScopeID) {
			refusals.Items = append(refusals.Items, Refusal{
				Kind: RefusalCorrelation, ScopeID: field.ScopeID, Field: string(field.ID),
				Detail: fmt.Sprintf("the outer scope %q is not a strict ancestor, so this is not a valid outer reference", field.OuterScopeID),
			})
		}
	}

	// A field with no physical and no logical source is an attribution the
	// derivation declined. The reason is inferred from the IR: an unresolved
	// source in the scope makes every column unknown, and a scope whose source
	// matched both a table and a CTE is the ambiguity the derivation refuses.
	for _, field := range ir.Fields {
		if field.Resolution != "name-only" {
			continue
		}
		kind := RefusalAmbiguousSource
		detail := fmt.Sprintf("%q was not attributed to one source", field.Name)
		if duplicateScopes[field.ScopeID] {
			kind = RefusalDuplicateScope
			detail = fmt.Sprintf("%q is in a scope with a duplicate ID, so its source has no single owner", field.Name)
		} else if hasUnresolvedSourceInScope(ir, field.ScopeID) {
			kind = RefusalUnknownSource
			detail = fmt.Sprintf("%q is in a scope holding an unresolved source, so its columns are unknown", field.Name)
		}
		refusals.Items = append(refusals.Items, Refusal{
			Kind: kind, ScopeID: field.ScopeID, Field: string(field.ID), Detail: detail,
		})
	}

	// An opaque relational node means the analysis could not describe the
	// operation, so anything depending on it is unsupported rather than absent.
	for _, node := range ir.Relational.Nodes {
		if node.Kind != RelOpaque {
			continue
		}
		refusals.Items = append(refusals.Items, Refusal{
			Kind: RefusalOpaqueOperation, ScopeID: node.ScopeID, Field: node.ID,
			Detail: "the analysis could not describe this operation, so what depends on it is unsupported",
		})
	}

	// A partial analysis means a missing claim may be a coverage gap.
	if ir.Coverage.Resolution == CoveragePartial || ir.Coverage.Lowering == CoveragePartial {
		refusals.Items = append(refusals.Items, Refusal{
			Kind: RefusalPartialAnalysis,
			Detail: fmt.Sprintf("resolution=%s lowering=%s, so an absent claim may be a coverage gap rather than an absence",
				ir.Coverage.Resolution, ir.Coverage.Lowering),
		})
	}

	sort.SliceStable(refusals.Items, func(i, j int) bool {
		if refusals.Items[i].Kind != refusals.Items[j].Kind {
			return refusals.Items[i].Kind < refusals.Items[j].Kind
		}
		if refusals.Items[i].ScopeID != refusals.Items[j].ScopeID {
			return refusals.Items[i].ScopeID < refusals.Items[j].ScopeID
		}
		return refusals.Items[i].Field < refusals.Items[j].Field
	})
	return refusals
}

// isStrictAncestorID reports whether ancestor is a strict ancestor of scope in
// the declared parent chain.
//
// The whole chain from scope is walked before the answer is decided: if the chain
// is cyclic, it is not an ancestry chain, and no scope on it is a valid ancestor.
// Checking for the ancestor on the way and stopping at the first match would
// report a cycle member as an ancestor, which is exactly the false lineage
// #2387 QX-03 forbids.
func isStrictAncestorID(parents map[string]string, scope, ancestor string) bool {
	if scope == "" || ancestor == "" || scope == ancestor {
		return false
	}
	var chain []string
	seen := map[string]bool{}
	current := scope
	for {
		parent := parents[current]
		if parent == "" {
			break
		}
		if seen[parent] {
			// A cycle: this is not an ancestry chain.
			return false
		}
		seen[parent] = true
		chain = append(chain, parent)
		current = parent
	}
	for _, candidate := range chain {
		if candidate == ancestor {
			return true
		}
	}
	return false
}

// hasUnresolvedSourceInScope reports whether any source in the scope was not
// resolved to a physical or logical target.
func hasUnresolvedSourceInScope(ir DerivedIR, scopeID string) bool {
	for _, source := range ir.Sources {
		if source.ScopeID != scopeID {
			continue
		}
		if source.Resolution != "schema-resolved" && source.Resolution != "logical-resolved" {
			return true
		}
	}
	// No source in the scope at all is also a gap: a column there has nothing
	// to be attributed to.
	count := 0
	for _, source := range ir.Sources {
		if source.ScopeID == scopeID {
			count++
		}
	}
	return count == 0
}
