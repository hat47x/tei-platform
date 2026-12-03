package validation_test

import (
	"testing"

	"tei/internal/database/persistence"
	"tei/internal/ir"
	"tei/internal/semantic"
	"tei/internal/validation"
)

// detailGuardWorld is a header with a many relation and a capability that updates
// the header and accepts the detail Data. The guard is set by the caller.
func detailGuardWorld(guard semantic.DetailGuardKind) ir.World {
	return ir.World{
		Semantics: []semantic.Namespace{{
			ID: "sales",
			Data: []semantic.Data{
				{
					ID: "sales.order",
					Attributes: []semantic.Attribute{
						{ID: "sales.order.order_id", Symbol: "orderId", TypeRef: "std.identifier", Required: true},
					},
					Relations: []semantic.Relation{{
						ID: "sales.order.lines", Target: "sales.order_line", Cardinality: semantic.CardinalityMany,
					}},
				},
				{
					ID: "sales.order_line",
					Attributes: []semantic.Attribute{
						{ID: "sales.order_line.order_line_id", Symbol: "orderLineId", TypeRef: "std.identifier", Required: true},
					},
				},
			},
			Capabilities: []semantic.Capability{{
				ID: "sales.order.save_all",
				Inputs: []semantic.Parameter{
					{Name: "header", Type: "sales.order"},
					{Name: "lines", Type: "sales.order_line"},
				},
				Outcomes:    []semantic.Outcome{{Name: "saved", Payload: "sales.order"}},
				Effect:      &semantic.DataEffect{Kind: semantic.DataEffectUpdate, Data: "sales.order"},
				DetailGuard: guard,
			}},
		}},
		Persistence: []persistence.Mapping{
			{ID: "sales_core.order", Database: "sales_core", SemanticData: "sales.order", Table: "orders"},
		},
	}
}

// TestDetailGuardDeclarationIsNamedWhenMissing fixes U11's remaining decision in
// the smallest way that answers it: the guard is not made mandatory, but silence
// about it is reported. A multi-level save without a guard behaves as
// last-write-wins for the detail rows, and that must be visible at validate time.
func TestDetailGuardDeclarationIsNamedWhenMissing(t *testing.T) {
	diagnostics := validation.ValidateDetailGuardDeclaration(detailGuardWorld(""))
	var found *validation.Diagnostic
	for i := range diagnostics {
		if diagnostics[i].Code == "DETAIL_GUARD_UNDECLARED" {
			found = &diagnostics[i]
		}
	}
	if found == nil {
		t.Fatalf("a guard-less multi-level save was not reported: %#v", diagnostics)
	}
	if found.Severity != validation.Warning {
		t.Fatalf("severity=%v; the declaration is weak, not invalid", found.Severity)
	}
	if found.Message == "" {
		t.Fatalf("the warning carries no explanation")
	}

	// A declared guard is silent.
	if got := validation.ValidateDetailGuardDeclaration(detailGuardWorld(semantic.DetailGuardDigest)); len(got) != 0 {
		t.Fatalf("a declared guard was still reported: %#v", got)
	}
}

// TestDetailGuardWarningNeedsARealMultiLevelSave fixes the other side: a plain
// header update that happens to have a detail relation is not a multi-level save
// and must not be warned about.
func TestDetailGuardWarningNeedsARealMultiLevelSave(t *testing.T) {
	world := detailGuardWorld("")
	// The capability stops accepting the detail Data.
	world.Semantics[0].Capabilities[0].Inputs = []semantic.Parameter{
		{Name: "header", Type: "sales.order"},
	}
	if got := validation.ValidateDetailGuardDeclaration(world); len(got) != 0 {
		t.Fatalf("a plain header update was warned about: %#v", got)
	}

	// A capability that does not update the header is not a multi-level save.
	other := detailGuardWorld("")
	other.Semantics[0].Capabilities[0].Effect = &semantic.DataEffect{Kind: semantic.DataEffectCreate, Data: "sales.order_line"}
	if got := validation.ValidateDetailGuardDeclaration(other); len(got) != 0 {
		t.Fatalf("a non-header update was warned about: %#v", got)
	}
}
