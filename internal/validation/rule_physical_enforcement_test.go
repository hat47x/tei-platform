package validation_test

import (
	"testing"

	"tei/internal/core"
	"tei/internal/database/persistence"
	"tei/internal/ir"
	"tei/internal/semantic"
	"tei/internal/validation"
)

// TestRulePhysicalEnforcementDistinguishesDeclaredFromEnforced fixes U10: a
// relation-unique rule is only enforced when a physical unique constraint or
// unique index covers exactly its attributes. The test walks the three cases a
// declaration can be in: declared only, constrained, and constrained over the
// wrong attribute set.
func TestRulePhysicalEnforcementDistinguishesDeclaredFromEnforced(t *testing.T) {
	world := enforcementWorld()
	diagnostics := validation.ValidateRulePhysicalEnforcement(world)
	if !hasDiagnosticCode(diagnostics, "RULE_PHYSICAL_ENFORCEMENT_UNDECLARED") {
		t.Fatalf("a rule with no physical constraint was not reported: %#v", diagnostics)
	}
	if len(diagnostics) != 1 {
		t.Fatalf("diagnostics=%#v", diagnostics)
	}
	if diagnostics[0].Severity != validation.Warning {
		t.Fatalf("severity=%v; a declared-but-unenforced rule must stay a warning, not an error", diagnostics[0].Severity)
	}

	// A unique index over exactly the rule attribute enforces it.
	withIndex := enforcementWorld()
	withIndex.Persistence[0].Indexes = []persistence.IndexMapping{{
		Name:       "line_number_unique",
		Attributes: []core.CanonicalID{"sales.order_line.line_number"},
		Unique:     true,
	}}
	if got := validation.ValidateRulePhysicalEnforcement(withIndex); len(got) != 0 {
		t.Fatalf("a unique index over the rule attribute was still reported: %#v", got)
	}

	// A unique constraint over exactly the rule attribute enforces it too.
	withConstraint := enforcementWorld()
	withConstraint.Persistence[0].UniqueConstraints = []persistence.UniqueConstraintMapping{{
		Name:       "line_number_unique",
		Attributes: []core.CanonicalID{"sales.order_line.line_number"},
	}}
	if got := validation.ValidateRulePhysicalEnforcement(withConstraint); len(got) != 0 {
		t.Fatalf("a unique constraint over the rule attribute was still reported: %#v", got)
	}

	// A unique index over a different attribute does not enforce the rule.
	wrongAttribute := enforcementWorld()
	wrongAttribute.Persistence[0].Indexes = []persistence.IndexMapping{{
		Name:       "quantity_unique",
		Attributes: []core.CanonicalID{"sales.order_line.quantity"},
		Unique:     true,
	}}
	if got := validation.ValidateRulePhysicalEnforcement(wrongAttribute); len(got) != 1 {
		t.Fatalf("an index over another attribute was accepted as enforcement: %#v", got)
	}

	// A unique index over a superset does not enforce the rule either: two rows
	// could share the rule attribute while differing in the extra column.
	superset := enforcementWorld()
	superset.Persistence[0].Indexes = []persistence.IndexMapping{{
		Name:       "line_number_and_item",
		Attributes: []core.CanonicalID{"sales.order_line.line_number", "sales.order_line.item_code"},
		Unique:     true,
	}}
	if got := validation.ValidateRulePhysicalEnforcement(superset); len(got) != 1 {
		t.Fatalf("a superset index was accepted as enforcement: %#v", got)
	}
}

// enforcementWorld is one Data with a relation and a relation-unique rule, plus a
// persistence mapping with no unique constraint: the shape the reference
// workspace has.
func enforcementWorld() ir.World {
	data := semantic.Data{
		ID: "sales.order_line",
		Attributes: []semantic.Attribute{
			{ID: "sales.order_line.order_line_id", Symbol: "orderLineId", TypeRef: "std.identifier", Required: true},
			{ID: "sales.order_line.line_number", Symbol: "lineNumber", TypeRef: "std.integer", Required: true},
			{ID: "sales.order_line.item_code", Symbol: "itemCode", TypeRef: "std.code", Required: true},
			{ID: "sales.order_line.quantity", Symbol: "quantity", TypeRef: "std.decimal", Required: true},
		},
	}
	parent := semantic.Data{
		ID: "sales.order",
		Attributes: []semantic.Attribute{
			{ID: "sales.order.order_id", Symbol: "orderId", TypeRef: "std.identifier", Required: true},
		},
		Relations: []semantic.Relation{{
			ID:          "sales.order.lines",
			Target:      "sales.order_line",
			Cardinality: semantic.CardinalityMany,
		}},
	}
	return ir.World{
		Semantics: []semantic.Namespace{{
			ID: "sales",
			Data: []semantic.Data{
				parent,
				data,
			},
			Validations: []semantic.Validation{{
				ID:        "sales.order.lines.line_number_unique",
				Symbol:    "lineNumberUnique",
				Kind:      semantic.ValidationRelationUnique,
				Relation:  "sales.order.lines",
				Attribute: "sales.order_line.line_number",
			}},
		}},
		Persistence: []persistence.Mapping{{
			ID:           "sales_core.order_line",
			Database:     "sales_core",
			SemanticData: "sales.order_line",
			Table:        "public.order_lines",
			PrimaryKey:   []core.CanonicalID{"sales.order_line.order_line_id"},
			Columns: []persistence.ColumnMapping{
				{Attribute: "sales.order_line.order_line_id", Column: "order_line_id", Storage: persistence.StorageInt64, Nullability: persistence.Required},
				{Attribute: "sales.order_line.line_number", Column: "line_number", Storage: persistence.StorageInt64, Nullability: persistence.Required},
				{Attribute: "sales.order_line.item_code", Column: "item_code", Storage: persistence.StorageVarchar, Nullability: persistence.Required},
				{Attribute: "sales.order_line.quantity", Column: "quantity", Storage: persistence.StorageDecimal, Nullability: persistence.Required},
			},
		}},
	}
}
