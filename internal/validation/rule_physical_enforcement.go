package validation

import (
	"fmt"
	"sort"

	"tei/internal/core"
	"tei/internal/database/persistence"
	"tei/internal/ir"
	"tei/internal/semantic"
	"tei/internal/subject"
)

// ValidateRulePhysicalEnforcement reports a declared rule that no physical
// constraint enforces. A relation-unique rule is a claim about every row of a
// relation; the declaration alone does not make the database reject a duplicate
// (measured: the same input saved two rows until a unique constraint was added).
//
// This check surfaces the gap at validate time instead of leaving it to a
// runtime observation. It is a warning: the declaration is valid meaning, and a
// deployment may enforce it elsewhere (a provider routine, a batch check), but a
// reader must not treat "the rule is declared" as "the database refuses it".
func ValidateRulePhysicalEnforcement(w ir.World) []Diagnostic {
	dataByID := map[core.CanonicalID]semantic.Data{}
	relationTarget := map[core.CanonicalID]core.CanonicalID{}
	for _, namespace := range w.Semantics {
		for _, data := range namespace.Data {
			dataByID[data.ID] = data
			for _, relation := range data.Relations {
				relationTarget[relation.ID] = relation.Target
			}
		}
	}
	mappingsByData := map[core.CanonicalID][]persistence.Mapping{}
	for _, mapping := range w.Persistence {
		mappingsByData[mapping.SemanticData] = append(mappingsByData[mapping.SemanticData], mapping)
	}

	var out []Diagnostic
	for _, namespace := range w.Semantics {
		for _, rule := range namespace.Validations {
			if rule.Kind != semantic.ValidationRelationUnique {
				continue
			}
			targetID, ok := relationTarget[rule.Relation]
			ruleSubject := subject.Subject{Kind: "semantic-validation", ID: string(rule.ID)}
			if !ok || targetID == "" {
				// The relation itself is reported by the rule-shape checks; this
				// check only speaks about a rule whose relation resolves.
				continue
			}
			attributes := ruleAttributeSet(rule)
			if len(attributes) == 0 {
				continue
			}
			mappings, exists := mappingsByData[targetID]
			if !exists || len(mappings) == 0 {
				continue
			}
			enforced := false
			var columns []string
			for _, mapping := range mappings {
				columns = append(columns, storedColumns(mapping, attributes)...)
				if constraintCovers(mapping, attributes) {
					enforced = true
					break
				}
			}
			if enforced {
				continue
			}
			out = append(out, Diagnostic{
				Code:     "RULE_PHYSICAL_ENFORCEMENT_UNDECLARED",
				Severity: Warning,
				Subject:  &ruleSubject,
				Message: fmt.Sprintf(
					"relation-unique semantic validation %s is declared, but no persistence mapping of %s declares a physical unique constraint over %s; the declaration does not make the database reject a duplicate. Add a unique constraint or a unique index to the persistence mapping, or treat the rule as unenforced",
					rule.ID,
					targetID,
					joinAttributes(attributes),
				),
			})
		}
	}
	return out
}

// ruleAttributeSet returns the attributes a rule constrains. Relation-unique
// rules constrain the rule attribute; a rule with no attribute is skipped by the
// caller.
func ruleAttributeSet(rule semantic.Validation) map[core.CanonicalID]bool {
	out := map[core.CanonicalID]bool{}
	if rule.Attribute != "" {
		out[rule.Attribute] = true
	}
	if rule.Compared != "" {
		out[rule.Compared] = true
	}
	return out
}

// storedColumns returns the physical columns that store the given attributes.
func storedColumns(mapping persistence.Mapping, attributes map[core.CanonicalID]bool) []string {
	var out []string
	for _, column := range mapping.Columns {
		if attributes[column.Attribute] {
			out = append(out, column.Column)
		}
	}
	return out
}

// constraintCovers reports whether a unique constraint or a unique index in the
// mapping covers exactly the given attributes. A constraint over a superset does
// not enforce the rule (two rows could share the rule attributes while differing
// in the extra column), so a superset is not accepted.
func constraintCovers(mapping persistence.Mapping, attributes map[core.CanonicalID]bool) bool {
	covers := func(declared []core.CanonicalID) bool {
		if len(declared) != len(attributes) {
			return false
		}
		seen := map[core.CanonicalID]bool{}
		for _, attribute := range declared {
			if !attributes[attribute] {
				return false
			}
			if seen[attribute] {
				return false
			}
			seen[attribute] = true
		}
		return true
	}
	for _, constraint := range mapping.UniqueConstraints {
		if covers(constraint.Attributes) {
			return true
		}
	}
	for _, index := range mapping.Indexes {
		if index.Unique && covers(index.Attributes) {
			return true
		}
	}
	return false
}

func joinAttributes(attributes map[core.CanonicalID]bool) string {
	order := make([]string, 0, len(attributes))
	for attribute := range attributes {
		order = append(order, string(attribute))
	}
	sort.Strings(order)
	out := ""
	for i, attribute := range order {
		if i > 0 {
			out += ", "
		}
		out += attribute
	}
	if out == "" {
		out = fmt.Sprintf("%d attribute(s)", len(attributes))
	}
	return out
}
