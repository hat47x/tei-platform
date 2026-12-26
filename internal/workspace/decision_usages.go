package workspace

import (
	"tei/internal/sourceindex"
)

// Decision subject usages: where a decision table names an operator, a
// decision it is applied after, or a rule that derives one of its inputs.
//
// These are navigation sites, recorded the way rule operands are recorded
// (Result.MarkdownRuleSubjectUsages). They are deliberately NOT written into
// the recorded Source Index: a token in a Markdown comment is not a token the
// rename and edit-coverage machinery can rewrite, so putting it in the index
// would let a plan claim coverage it cannot deliver. A consumer that answers
// "where is this used" merges these with the index, exactly as
// operations.traceSubjectSourcesFromLoad does.
//
// A decision is resolved against the whole Workspace after every source is
// read, and a table that names an operator or rule nothing declares stops the
// Load. Every reference recorded here therefore names a subject the Workspace
// declares; the accessor does not have to filter unknown names, and it must
// not invent one for a token the parse did not resolve.

// decisionUsageKinds are the subject kinds a decision table can name. Keeping
// the closed set here lets the accessor refuse a kind it does not know rather
// than silently answering nothing for it.
var decisionUsageKinds = map[string]bool{
	"semantic-operator":   true,
	"semantic-validation": true,
}

// recordDecisionSubjectUsages appends the navigation references one resolved
// decision table states. It runs inside resolveDecisionTables, where the
// operator, the decisions it waits for and the rules it derives from have all
// been checked against the Workspace.
func (r *Result) recordDecisionSubjectUsages(file string, table DecisionTable) {
	appendUsage := func(kind, id, file string, at sourceindex.Range) {
		if !decisionUsageKinds[kind] {
			return
		}
		r.decisionUsages = append(r.decisionUsages, sourceindex.Reference{
			Subject:      sourceindex.Subject{Kind: kind, ID: id},
			ArtifactPath: file,
			Range:        at,
			Role:         sourceindex.RoleUsage,
		})
	}
	appendUsage("semantic-operator", string(table.Operator), file, table.OperatorRange)
	for _, after := range table.After {
		appendUsage("semantic-operator", string(after.Operator), file, after.At)
	}
	for _, derivation := range table.Derivations {
		for i, rule := range derivation.Rules {
			if i >= len(derivation.RuleRanges) {
				continue
			}
			appendUsage("semantic-validation", string(rule), file, derivation.RuleRanges[i])
		}
	}
}

// DecisionSubjectUsages reports the tokens of resolved decision tables that
// name the subject. The result is a navigation projection: it answers where a
// decision table speaks about this operator or rule, and it is not evidence
// that a rename can rewrite the table, that the decision answers for any
// record, or that a consumer read the table.
func (r Result) DecisionSubjectUsages(subject sourceindex.Subject) []sourceindex.Reference {
	var uses []sourceindex.Reference
	for _, use := range r.decisionUsages {
		if use.Subject == subject {
			uses = append(uses, use)
		}
	}
	return uses
}

// AllDecisionSubjectUsages returns every navigation reference the resolved
// decision tables state, in the order the tables were accepted. A caller that
// projects one feature's change scope needs all of them: a reader is found by
// asking which subjects the feature declares, and those subjects are not known
// before the projection runs.
func (r Result) AllDecisionSubjectUsages() []sourceindex.Reference {
	if len(r.decisionUsages) == 0 {
		return nil
	}
	return append([]sourceindex.Reference(nil), r.decisionUsages...)
}

// navigationReferences are the two kinds of site Load records but keeps out of
// the recorded Source Index: a decision table naming its operator, its
// predecessors and the rules that derive its inputs, and a rule written as
// Markdown naming the attributes and named operator inputs it reads.
//
// They are one set, not two, because a consumer that asks "who reads this
// subject" must see both. The round that added the decision table's sites
// merged them only there and left the rule's sites out, which read as "nothing
// reads this attribute". Keeping the definition here means a third kind is
// added in one place instead of a consumer.

// NavigationReferencesFor returns every navigation site Load recorded for one
// subject. It is a read-only projection: the references stay out of the
// recorded Source Index, so no edit plan may claim they can be rewritten.
func (r Result) NavigationReferencesFor(subject sourceindex.Subject) []sourceindex.Reference {
	uses := r.DecisionSubjectUsages(subject)
	uses = append(uses, r.MarkdownRuleSubjectUsages(subject)...)
	return uses
}

// AllNavigationReferences returns every navigation site Load recorded, in the
// order the sites were accepted. A caller that projects one unit's change scope
// needs all of them: which subjects the unit declares is known only after the
// projection runs.
func (r Result) AllNavigationReferences() []sourceindex.Reference {
	uses := r.AllDecisionSubjectUsages()
	uses = append(uses, r.AllMarkdownRuleSubjectUsages()...)
	return uses
}
