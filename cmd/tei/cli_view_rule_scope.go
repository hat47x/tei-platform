package main

import (
	"fmt"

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
