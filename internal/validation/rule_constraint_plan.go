package validation

import (
	"fmt"
	"sort"
	"strings"

	"tei/internal/core"
	"tei/internal/database/persistence"
	"tei/internal/ir"
	"tei/internal/semantic"
)

// RuleConstraintPlanSchemaVersion identifies a read-only plan for closing the gap
// between a relation-unique rule and the physical constraint that enforces it.
const RuleConstraintPlanSchemaVersion = "tei.validation.rule-constraint-plan/v0"

// RuleConstraintPlan is one rule's physical-enforcement status and, when the
// mapping can support it, the constraint a database owner could add.
type RuleConstraintPlan struct {
	Rule       core.CanonicalID   `json:"rule"`
	Kind       string             `json:"kind"`
	Data       core.CanonicalID   `json:"data"`
	Database   core.CanonicalID   `json:"database"`
	Mapping    core.CanonicalID   `json:"mapping"`
	Table      string             `json:"table"`
	Attributes []core.CanonicalID `json:"attributes"`
	Columns    []string           `json:"columns,omitempty"`
	// ScopeAttributes are the parent-key attributes that Relation Storage keeps
	// for the rule's relation in this table. A proposal puts their columns first.
	ScopeAttributes []core.CanonicalID `json:"scopeAttributes,omitempty"`
	// Status is enforced, proposed, or blocked. Proposed is a suggestion, not a
	// change to the World or the database.
	Status string `json:"status"`
	Reason string `json:"reason,omitempty"`
	// SuggestedName is deterministic and scoped to the mapping. It is a proposal
	// for the database owner, not a generated canonical element.
	SuggestedName string `json:"suggestedName,omitempty"`
}

// RuleConstraintPlanTable is the deterministic report for a whole World.
type RuleConstraintPlanTable struct {
	SchemaVersion   string               `json:"schemaVersion"`
	Effect          string               `json:"effect"`
	Plans           []RuleConstraintPlan `json:"plans"`
	AuthorityLimits []string             `json:"authorityLimits"`
}

// PlanRulePhysicalEnforcement reports what is enforced and what could be added.
// It never changes a mapping and never renders executable DDL. A proposal is made
// only when every constrained attribute is stored by exactly one mapping and all
// of those columns are required: a nullable column does not enforce relational
// uniqueness under the usual NULL semantics.
func PlanRulePhysicalEnforcement(w ir.World) RuleConstraintPlanTable {
	out := RuleConstraintPlanTable{
		SchemaVersion: RuleConstraintPlanSchemaVersion,
		Effect:        "read-only",
		Plans:         []RuleConstraintPlan{},
		AuthorityLimits: []string{
			"plan-is-read-only-and-does-not-change-the-world-or-database",
			"proposed-is-a-suggestion-for-the-database-owner-not-a-canonical-element",
			"a-plan-is-not-evidence-that-a-constraint-was-applied",
		},
	}
	relationTarget := map[core.CanonicalID]core.CanonicalID{}
	for _, namespace := range w.Semantics {
		for _, data := range namespace.Data {
			for _, relation := range data.Relations {
				if relation.Cardinality == semantic.CardinalityMany {
					relationTarget[relation.ID] = relation.Target
				}
			}
		}
	}
	mappingsByData := map[core.CanonicalID][]persistence.Mapping{}
	for _, mapping := range w.Persistence {
		mappingsByData[mapping.SemanticData] = append(mappingsByData[mapping.SemanticData], mapping)
	}
	for _, namespace := range w.Semantics {
		for _, rule := range namespace.Validations {
			if rule.Kind != semantic.ValidationRelationUnique {
				continue
			}
			target, ok := relationTarget[rule.Relation]
			if !ok {
				continue
			}
			attributes := sortedAttributeIDs(ruleAttributeSet(rule))
			if len(attributes) == 0 {
				continue
			}
			mappings := mappingsByData[target]
			if len(mappings) == 0 {
				continue
			}
			// More than one mapping is ambiguous for a physical proposal: the
			// same meaning may be realized in different databases, and choosing
			// one here would be a guess.
			if len(mappings) != 1 {
				out.Plans = append(out.Plans, RuleConstraintPlan{
					Rule: rule.ID, Kind: string(rule.Kind), Data: target,
					Attributes: attributes, Status: "blocked",
					Reason: fmt.Sprintf("Data %s has %d persistence mappings; the plan does not choose one", target, len(mappings)),
				})
				continue
			}
			mapping := mappings[0]
			plan := RuleConstraintPlan{
				Rule: rule.ID, Kind: string(rule.Kind), Data: target,
				Database: mapping.Database, Mapping: mapping.ID, Table: mapping.Table,
				Attributes: attributes,
			}
			scope := relationScope(mapping, rule.Relation)
			if constraintCovers(mapping, ruleAttributeSet(rule), scope) {
				plan.Status = "enforced"
				plan.Reason = "a physical unique constraint or unique index covers exactly the rule attributes, alone or with the parent key Relation Storage keeps for the relation"
				plan.Columns = storedColumnsInOrder(mapping, attributes)
				out.Plans = append(out.Plans, plan)
				continue
			}
			// A relation-unique rule holds within one parent. When this table
			// stores the parent key (Relation Storage), the proposal leads with
			// it: unique over the rule columns alone would also refuse the same
			// value under two different parents, which the rule allows.
			scopeColumns, scopeAttributes := scopeColumnsForProposal(mapping, rule.Relation, scope)
			columns, blocked := columnsForProposal(mapping, attributes)
			columns = append(scopeColumns, columns...)
			plan.ScopeAttributes = scopeAttributes
			plan.Columns = columns
			if blocked != "" {
				plan.Status = "blocked"
				plan.Reason = blocked
				out.Plans = append(out.Plans, plan)
				continue
			}
			plan.Status = "proposed"
			plan.SuggestedName = suggestedConstraintName(mapping.Table, columns)
			plan.Reason = "all rule attributes are stored as required columns; the database owner can add a unique constraint over exactly these columns"
			if len(scopeColumns) > 0 {
				plan.Reason = "all rule attributes are stored as required columns and Relation Storage keeps the parent key in this table; the database owner can add a unique constraint over the parent key and the rule columns, which is unique within each parent as the rule says"
			}
			out.Plans = append(out.Plans, plan)
		}
	}
	sort.Slice(out.Plans, func(i, j int) bool {
		if out.Plans[i].Rule != out.Plans[j].Rule {
			return out.Plans[i].Rule < out.Plans[j].Rule
		}
		return out.Plans[i].Mapping < out.Plans[j].Mapping
	})
	return out
}

func sortedAttributeIDs(set map[core.CanonicalID]bool) []core.CanonicalID {
	out := make([]core.CanonicalID, 0, len(set))
	for id := range set {
		out = append(out, id)
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

func storedColumnsInOrder(mapping persistence.Mapping, attributes []core.CanonicalID) []string {
	out := make([]string, 0, len(attributes))
	for _, attribute := range attributes {
		for _, column := range mapping.Columns {
			if column.Attribute == attribute {
				out = append(out, column.Column)
				break
			}
		}
	}
	return out
}

// columnsForProposal returns the columns in rule-attribute order, or the first
// reason a safe proposal cannot be made.
func columnsForProposal(mapping persistence.Mapping, attributes []core.CanonicalID) ([]string, string) {
	columns := make([]string, 0, len(attributes))
	for _, attribute := range attributes {
		var found *persistence.ColumnMapping
		for i := range mapping.Columns {
			if mapping.Columns[i].Attribute == attribute {
				found = &mapping.Columns[i]
				break
			}
		}
		if found == nil {
			return columns, fmt.Sprintf("attribute %s is not stored by mapping %s", attribute, mapping.ID)
		}
		if found.Nullability != persistence.Required {
			return columns, fmt.Sprintf("column %s is optional; a unique constraint would not reject duplicate present values under the usual NULL semantics", found.Column)
		}
		columns = append(columns, found.Column)
	}
	return columns, ""
}

// scopeColumnsForProposal returns the parent-key columns, in Relation Storage
// component order, that a proposal for a relation-unique rule must include.
func scopeColumnsForProposal(mapping persistence.Mapping, relation core.CanonicalID, scope map[core.CanonicalID]bool) ([]string, []core.CanonicalID) {
	if len(scope) == 0 {
		return nil, nil
	}
	storage, ok := mapping.RelationStorageByRelation(relation)
	if !ok {
		return nil, nil
	}
	var columns []string
	var attributes []core.CanonicalID
	for _, component := range storage.Components {
		columns = append(columns, component.Column)
		attributes = append(attributes, component.SourceAttribute)
	}
	return columns, attributes
}

// suggestedConstraintName is a stable proposal. It is deliberately derived from
// the physical table and columns, not from a semantic rule ID, so renaming a rule
// does not rename a database object.
func suggestedConstraintName(table string, columns []string) string {
	base := table
	if i := strings.LastIndex(base, "."); i >= 0 {
		base = base[i+1:]
	}
	parts := []string{"uq", base}
	parts = append(parts, columns...)
	return strings.Join(parts, "_")
}
