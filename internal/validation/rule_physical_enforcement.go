package validation

import (
	"fmt"
	"sort"
	"strings"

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
			// Every mapping that stores the attributes is its own table and has
			// to refuse the duplicate itself. When none stores them, none does.
			var uncovered, all []string
			stored := false
			for _, mapping := range mappings {
				all = append(all, string(mapping.ID))
				if !storesAll(mapping, attributes) {
					continue
				}
				stored = true
				if !constraintCovers(mapping, attributes, relationScope(mapping, rule.Relation)) {
					uncovered = append(uncovered, string(mapping.ID))
				}
			}
			if !stored {
				uncovered = all
			}
			if len(uncovered) == 0 {
				continue
			}
			out = append(out, Diagnostic{
				Code:     "RULE_PHYSICAL_ENFORCEMENT_UNDECLARED",
				Severity: Warning,
				Subject:  &ruleSubject,
				Message: fmt.Sprintf(
					"relation-unique semantic validation %s is declared, but persistence mapping %s of %s declares no primary key, unique constraint, or unconditional attribute-only unique index over %s (alone, or together with the parent key that Relation Storage keeps for %s); the declaration does not make that database reject a duplicate. Add a unique constraint or a unique index to the persistence mapping, or treat the rule as unenforced",
					rule.ID,
					strings.Join(uncovered, ", "),
					targetID,
					joinAttributes(attributes),
					rule.Relation,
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

// storesAll reports whether the mapping has a column for every attribute.
func storesAll(mapping persistence.Mapping, attributes map[core.CanonicalID]bool) bool {
	stored := map[core.CanonicalID]bool{}
	for _, column := range mapping.Columns {
		stored[column.Attribute] = true
	}
	return allStored(sortedAttributeIDs(attributes), stored)
}

// relationScope returns the parent-key attributes that the mapping's Relation
// Storage keeps for relation, in this table. A relation-unique rule speaks about
// the rows of one parent at a time, so a unique constraint over these attributes
// plus the rule attributes enforces exactly the rule. It returns nil when the
// mapping does not store the relation, or when a component cannot be named by a
// constraint (see persistence.ConstraintColumnsByAttribute).
func relationScope(mapping persistence.Mapping, relation core.CanonicalID) map[core.CanonicalID]bool {
	resolvable := persistence.ConstraintColumnsByAttribute(mapping)
	mapped := map[core.CanonicalID]bool{}
	for _, column := range mapping.Columns {
		mapped[column.Attribute] = true
	}
	var scope map[core.CanonicalID]bool
	for _, storage := range mapping.RelationStorage {
		if storage.Relation != relation {
			continue
		}
		if scope != nil || len(storage.Components) == 0 {
			// The same relation stored twice in one table is ambiguous.
			return nil
		}
		scope = map[core.CanonicalID]bool{}
		for _, component := range storage.Components {
			if mapped[component.SourceAttribute] || resolvable[component.SourceAttribute] != component.Column {
				return nil
			}
			scope[component.SourceAttribute] = true
		}
	}
	return scope
}

// constraintCovers reports whether one of the mapping's full-row unique
// declarations (see fullRowUniqueSets) enforces a relation-unique rule over the given attributes. Two shapes
// are accepted:
//
//   - exactly the rule attributes. This is unique over the whole table, which
//     is at least as strict as unique within each parent.
//   - the rule attributes plus exactly the parent key in scope (see
//     relationScope). This is unique within each parent, which is the rule.
//
// Any other superset does not enforce the rule: two rows could share the rule
// attributes while differing in the extra column.
func constraintCovers(mapping persistence.Mapping, attributes, scope map[core.CanonicalID]bool) bool {
	exact := func(declared []core.CanonicalID, want map[core.CanonicalID]bool) bool {
		if len(want) == 0 || len(declared) != len(want) {
			return false
		}
		seen := map[core.CanonicalID]bool{}
		for _, attribute := range declared {
			if !want[attribute] || seen[attribute] {
				return false
			}
			seen[attribute] = true
		}
		return true
	}
	scoped := map[core.CanonicalID]bool{}
	if len(scope) > 0 {
		for attribute := range attributes {
			scoped[attribute] = true
		}
		for attribute := range scope {
			if scoped[attribute] {
				// A parent key that is also a rule attribute makes the
				// scoped shape collapse into the exact one.
				scoped = nil
				break
			}
			scoped[attribute] = true
		}
	}
	for _, declared := range fullRowUniqueSets(mapping) {
		if exact(declared, attributes) || exact(declared, scoped) {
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
