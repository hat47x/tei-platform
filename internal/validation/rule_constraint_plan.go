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
	SchemaVersion string               `json:"schemaVersion"`
	Effect        string               `json:"effect"`
	Plans         []RuleConstraintPlan `json:"plans"`
	// PlannedKinds names the validation kinds this plan looks at. A kind that is
	// not named here is not reported at all, so a rule of that kind is absent
	// from Plans — which must not be read as "that rule needs no constraint".
	PlannedKinds []string `json:"plannedKinds"`
	// UnplannedKinds names the validation kinds a rule in this World declares
	// that this plan does not look at, with the reason it does not. Without this
	// list an absent rule is indistinguishable from a rule the plan never
	// considered.
	UnplannedKinds  []UnplannedKind `json:"unplannedKinds,omitempty"`
	AuthorityLimits []string        `json:"authorityLimits"`
}

// UnplannedKind is one validation kind the plan does not report, and why.
type UnplannedKind struct {
	Kind   string `json:"kind"`
	Reason string `json:"reason"`
}

// plannedKinds lists the validation kinds PlanRulePhysicalEnforcement answers
// for. A kind added here must also be handled in that function; the two are
// kept together so the report cannot claim to cover a kind it skips.
var plannedKinds = []semantic.ValidationKind{
	semantic.ValidationRelationUnique,
	semantic.ValidationRequiredIf,
}

// unplannedKindReasons says why the remaining kinds are not answered. The
// reason is a fact about what the persistence model can express today, not a
// judgement that the rule is unimportant.
var unplannedKindReasons = map[semantic.ValidationKind]string{
	semantic.ValidationPositive:  "a positive value is enforced by a CHECK constraint, and the persistence model has no CHECK constraint to propose",
	semantic.ValidationOperator:  "an operator rule is decided by an implementation, not by a column constraint; no column or constraint expresses it",
	semantic.ValidationNotAfter:  "a date comparison is enforced by a CHECK constraint, and the persistence model has no CHECK constraint to propose",
	semantic.ValidationNoOverlap: "non-overlapping periods need an exclusion constraint, which the persistence model does not express",
}

// UnplannedKindReasons returns the reason this plan gives for not answering a
// validation kind, and whether it gives a specific one.
//
// Every kind the language knows must be answered in one of two ways: the plan
// answers for it (plannedKinds) or it states why not (unplannedKindReasons).
// The second half is exposed so a test can require a specific reason for every
// kind, rather than accepting the generic fallback the planner uses at run
// time. The fallback keeps the report readable when a World declares a kind
// this build has no entry for; it must not be how a kind shipped.
func UnplannedKindReasons() (map[string]string, []string) {
	reasons := make(map[string]string, len(unplannedKindReasons))
	for kind, reason := range unplannedKindReasons {
		reasons[string(kind)] = reason
	}
	planned := make([]string, 0, len(plannedKinds))
	for _, kind := range plannedKinds {
		planned = append(planned, string(kind))
	}
	return reasons, planned
}

// PlanRulePhysicalEnforcement reports what is enforced and what could be added.
// It never changes a mapping and never renders executable DDL. A proposal is made
// only when every constrained attribute is stored by exactly one mapping and all
// of those columns are required: a nullable column does not enforce relational
// uniqueness under the usual NULL semantics.
//
// The report names the kinds it looks at and, for every other kind a rule in the
// World declares, why it does not. An absent rule is then a stated gap instead
// of a silent one.
func PlanRulePhysicalEnforcement(w ir.World) RuleConstraintPlanTable {
	out := RuleConstraintPlanTable{
		SchemaVersion: RuleConstraintPlanSchemaVersion,
		Effect:        "read-only",
		Plans:         []RuleConstraintPlan{},
		PlannedKinds:  make([]string, 0, len(plannedKinds)),
		AuthorityLimits: []string{
			"plan-is-read-only-and-does-not-change-the-world-or-database",
			"proposed-is-a-suggestion-for-the-database-owner-not-a-canonical-element",
			"a-plan-is-not-evidence-that-a-constraint-was-applied",
			"a-kind-not-named-in-planned-kinds-is-not-reported-at-all",
		},
	}
	planned := make(map[semantic.ValidationKind]bool, len(plannedKinds))
	for _, kind := range plannedKinds {
		out.PlannedKinds = append(out.PlannedKinds, string(kind))
		planned[kind] = true
	}
	seenUnplanned := make(map[semantic.ValidationKind]bool)
	for _, namespace := range w.Semantics {
		for _, rule := range namespace.Validations {
			if planned[rule.Kind] || seenUnplanned[rule.Kind] {
				continue
			}
			seenUnplanned[rule.Kind] = true
			reason := unplannedKindReasons[rule.Kind]
			if reason == "" {
				reason = "this plan has no answer for this validation kind"
			}
			out.UnplannedKinds = append(out.UnplannedKinds, UnplannedKind{Kind: string(rule.Kind), Reason: reason})
		}
	}
	sort.Slice(out.UnplannedKinds, func(i, j int) bool { return out.UnplannedKinds[i].Kind < out.UnplannedKinds[j].Kind })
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
				plan.Reason = "a primary key, unique constraint, or unconditional attribute-only unique index covers exactly the rule attributes, alone or with the parent key Relation Storage keeps for the relation"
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
	// A `required-if` rule states an implication: if the trigger attribute
	// holds a value, the required attribute must hold one too. It differs from
	// the uniqueness rules above in one important way: whether a physical
	// column constraint already enforces it depends on the nullability of the
	// two columns, not on a constraint somebody declared.
	//
	//   - The required column being NOT NULL makes the consequent always true,
	//     so the implication holds however the trigger turns out.
	//   - The trigger column being NOT NULL makes the antecedent always true,
	//     so the implication reduces to "the required column is NOT NULL",
	//     which the required column's own NOT NULL then enforces.
	//
	// When both columns are nullable, no column constraint enforces the rule:
	// a row could hold a trigger value and no required value. A CHECK
	// constraint would express it, but this plan never writes one, so the rule
	// is reported as blocked rather than proposed. Saying "proposed" without a
	// constraint to propose would claim an enforcement that does not exist.
	for _, namespace := range w.Semantics {
		for _, rule := range namespace.Validations {
			if rule.Kind != semantic.ValidationRequiredIf {
				continue
			}
			if rule.Attribute == "" || rule.Compared == "" {
				continue
			}
			// A required-if rule constrains two attributes of one record, so
			// both must belong to the same Data. That Data is the table whose
			// columns could enforce the implication.
			dataID, shared := dataOwningBoth(w, rule.Attribute, rule.Compared)
			if !shared {
				continue
			}
			mappings := mappingsByData[dataID]
			if len(mappings) == 0 {
				continue
			}
			plan := RuleConstraintPlan{
				Rule: rule.ID, Kind: string(rule.Kind), Data: dataID,
				Attributes: []core.CanonicalID{rule.Compared, rule.Attribute},
			}
			if len(mappings) != 1 {
				plan.Status = "blocked"
				plan.Reason = fmt.Sprintf("Data %s has %d persistence mappings; the plan does not choose one", dataID, len(mappings))
				out.Plans = append(out.Plans, plan)
				continue
			}
			mapping := mappings[0]
			plan.Database, plan.Mapping, plan.Table = mapping.Database, mapping.ID, mapping.Table
			triggerColumn, triggerFound := columnForAttribute(mapping, rule.Compared)
			requiredColumn, requiredFound := columnForAttribute(mapping, rule.Attribute)
			if !triggerFound || !requiredFound {
				plan.Status = "blocked"
				plan.Reason = fmt.Sprintf(
					"attribute %s or %s is not stored by mapping %s; a column constraint cannot speak about an attribute the table does not hold",
					rule.Compared, rule.Attribute, mapping.ID)
				out.Plans = append(out.Plans, plan)
				continue
			}
			plan.Columns = []string{triggerColumn.Column, requiredColumn.Column}
			switch {
			case requiredColumn.Nullability == persistence.Required:
				plan.Status = "enforced"
				plan.Reason = fmt.Sprintf(
					"column %s is required, so the required attribute holds a value whether or not the trigger %s does; the implication always holds",
					requiredColumn.Column, triggerColumn.Column)
			case triggerColumn.Nullability == persistence.Required:
				plan.Status = "enforced"
				plan.Reason = fmt.Sprintf(
					"column %s is required, so the trigger always holds a value and the rule reduces to %s being required, which its own NOT NULL enforces",
					triggerColumn.Column, requiredColumn.Column)
			default:
				plan.Status = "blocked"
				plan.Reason = fmt.Sprintf(
					"columns %s and %s are both optional; a row could hold a trigger value and no required value, so no column constraint enforces the rule. A CHECK constraint would express it, but this plan does not propose one",
					triggerColumn.Column, requiredColumn.Column)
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

// dataOwningBoth reports the Data that declares both attributes, and whether
// one Data declares both. A rule about two attributes of one record can only be
// physically constrained where both are stored by the same table, so a pair
// that spans two Data is not this plan's business.
func dataOwningBoth(w ir.World, first, second core.CanonicalID) (core.CanonicalID, bool) {
	for _, namespace := range w.Semantics {
		for _, data := range namespace.Data {
			owns := map[core.CanonicalID]bool{}
			for _, attribute := range data.Attributes {
				owns[attribute.ID] = true
			}
			if owns[first] && owns[second] {
				return data.ID, true
			}
		}
	}
	return "", false
}

// columnForAttribute returns the column that stores attribute in the mapping.
func columnForAttribute(mapping persistence.Mapping, attribute core.CanonicalID) (persistence.ColumnMapping, bool) {
	for _, column := range mapping.Columns {
		if column.Attribute == attribute {
			return column, true
		}
	}
	return persistence.ColumnMapping{}, false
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
