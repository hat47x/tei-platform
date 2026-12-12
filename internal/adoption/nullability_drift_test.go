package adoption_test

import (
	"strings"
	"testing"

	"tei/internal/adoption"
	"tei/internal/core"
	"tei/internal/database/persistence"
	"tei/internal/database/physical"
	"tei/internal/ir"
	"tei/internal/semantic"
)

// The expectations below are written from the nullability drift contract:
// the Mapping and the catalog disagreeing about whether a column accepts NULL
// is drift, and the report names the column and the direction of the
// disagreement so a reader can tell which side to fix without opening the
// Mapping.

func nullableDriftFixture(
	mappingRequired bool, observedNullable bool,
) (ir.World, physical.SchemaSnapshot) {
	table := physical.Table{
		Schema: "public", Name: "audit_log", Kind: physical.TableKindTable,
		Columns: []physical.Column{
			{Name: "id", PhysicalType: "int8", Ordinal: 1, Nullable: false},
			{Name: "note", PhysicalType: "text", Ordinal: 2, Nullable: observedNullable},
		},
	}
	schema := physical.SchemaSnapshot{Database: "sales_core", Tables: []physical.Table{table}}
	nullable := persistence.Optional
	if mappingRequired {
		nullable = persistence.Required
	}
	world := ir.World{
		Semantics: []semantic.Namespace{{
			ID:   "sales",
			Data: []semantic.Data{{ID: "public_audit_log", Symbol: "AuditLog"}},
		}},
		Persistence: []persistence.Mapping{{
			ID:           core.CanonicalID("sales_core.audit_log"),
			Database:     "sales_core",
			SemanticData: "public_audit_log",
			Table:        "public.audit_log",
			Columns: []persistence.ColumnMapping{
				{Attribute: core.CanonicalID("public_audit_log_id"), Column: "id", Storage: persistence.StorageInt64, Nullability: persistence.Required},
				{Attribute: core.CanonicalID("public_audit_log_note"), Column: "note", Storage: persistence.StorageText, Nullability: nullable},
			},
		}},
	}
	return world, schema
}

func TestRequiredButCatalogAllowsNULLIsDrift(t *testing.T) {
	world, schema := nullableDriftFixture(true, true)
	plan := adoption.Build(world, schema)
	if plan.Tables[0].State != adoption.CoverageMappedWithDrift {
		t.Fatalf("state=%q, want mapped-with-drift; a required column the catalog lets NULL through is drift", plan.Tables[0].State)
	}
	if len(plan.Tables[0].NullabilityDrift) == 0 {
		t.Fatal("NullabilityDrift is empty; the drift was not reported")
	}
	drift := plan.Tables[0].NullabilityDrift[0]
	if !strings.Contains(drift, "note") {
		t.Errorf("drift=%q does not name the column", drift)
	}
	if !strings.Contains(drift, "declared required but the catalog allows NULL") {
		t.Errorf("drift=%q does not state the direction", drift)
	}
}

func TestOptionalButCatalogEnforcesNOTNULLIsDrift(t *testing.T) {
	world, schema := nullableDriftFixture(false, false)
	plan := adoption.Build(world, schema)
	if plan.Tables[0].State != adoption.CoverageMappedWithDrift {
		t.Fatalf("state=%q, want mapped-with-drift; an optional column the catalog enforces NOT NULL on is drift", plan.Tables[0].State)
	}
	if len(plan.Tables[0].NullabilityDrift) == 0 {
		t.Fatal("NullabilityDrift is empty")
	}
	drift := plan.Tables[0].NullabilityDrift[0]
	if !strings.Contains(drift, "declared optional but the catalog enforces NOT NULL") {
		t.Errorf("drift=%q does not state the direction", drift)
	}
}

func TestMatchingNullabilityIsNotDrift(t *testing.T) {
	for _, tc := range []struct {
		name             string
		mappingRequired  bool
		observedNullable bool
	}{
		{"required and NOT NULL", true, false},
		{"optional and nullable", false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			world, schema := nullableDriftFixture(tc.mappingRequired, tc.observedNullable)
			plan := adoption.Build(world, schema)
			if plan.Tables[0].State != adoption.CoverageModelled {
				t.Fatalf("state=%q; matching nullability must not read as drift (reasons=%v)",
					plan.Tables[0].State, plan.Tables[0].Reasons)
			}
			if len(plan.Tables[0].NullabilityDrift) != 0 {
				t.Fatalf("NullabilityDrift=%v; matching nullability must not read as drift",
					plan.Tables[0].NullabilityDrift)
			}
		})
	}
}
