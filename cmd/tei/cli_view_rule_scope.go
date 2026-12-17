package main

import (
	"fmt"
	"slices"

	"tei/internal/core"
	"tei/internal/semantic"
)

// ruleNotAskedReason says why one rule of an Application is not asked of the
// rows a real-database read returned, or "" when it can be asked.
//
// An Application may use rules about several Data, and one Pattern reads one of
// them. The rule reader refuses a rule whose attribute is not an item of the
// rows being read; that refusal is correct, but in a read that answers a whole
// Application it is not a failure of the read. The rule is reported as not
// asked with the reason, so an answer that belongs to different rows is never
// attached to these rows and the rule is never silently dropped either.
//
// kind names the read in the reason ("header-detail", "browse") so the reader
// can tell which read declined the rule.
func ruleNotAskedReason(rule semantic.Validation, data semantic.Data, relation semantic.Relation, kind string) string {
	attributes := map[core.CanonicalID]bool{}
	for _, attribute := range data.Attributes {
		attributes[attribute.ID] = true
	}
	var named []core.CanonicalID
	if rule.Attribute != "" {
		named = append(named, rule.Attribute)
	}
	if rule.Compared != "" {
		named = append(named, rule.Compared)
	}
	for _, attribute := range named {
		if !attributes[attribute] {
			return fmt.Sprintf(
				"the rule is about %s, which is not an item of %s, the rows this %s Pattern reads; it is not asked here",
				attribute, data.ID, kind,
			)
		}
	}
	if rule.Relation != "" && rule.Relation != relation.ID {
		return fmt.Sprintf(
			"the rule is about the rows of relation %s, but this %s read returns the rows of %s; it is not asked here",
			rule.Relation, kind, relation.ID,
		)
	}
	return ""
}

// verifyViewRuleInputOwners is a refusal-only preflight for an applicable
// single-record operator. The pattern owns the set of declared items a record
// may supply; whether its Query actually fetched any of them is a later result.
//
// The dependency projection is used here only to recognize a well-formed
// reference that this Data cannot supply. The reader does not use it as a
// read plan or as a replacement for Workspace validation. Other declaration,
// signature and implementation errors keep their existing paths.
func verifyViewRuleInputOwners(rules []semantic.Validation, operators []semantic.Operator, data semantic.Data, relation semantic.Relation, kind string) error {
ruleLoop:
	for _, rule := range rules {
		if rule.Kind != semantic.ValidationOperator || rule.Relation != "" || len(rule.Inputs) == 0 ||
			ruleNotAskedReason(rule, data, relation, kind) != "" {
			continue
		}
		reads, err := semantic.ProjectRuleDirectReads(rule, operators)
		if err != nil {
			continue // not an ownership finding
		}
		for _, input := range reads.Inputs {
			if input.OfEachRow {
				continue ruleLoop
			}
		}
		for _, input := range reads.Inputs[1:] {
			if input.Attribute != "" && !slices.ContainsFunc(data.Attributes, func(attribute semantic.Attribute) bool {
				return attribute.ID == input.Attribute
			}) {
				return fmt.Errorf("rule %s reads operator %s input %q from %s, which is not an item of %s; use a column of the same record or a constant",
					rule.ID, rule.Operator, input.Name, input.Attribute, data.ID)
			}
		}
	}
	return nil
}
