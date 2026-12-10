package adoption_test

import (
	"testing"

	"tei/internal/adoption"
	"tei/internal/database/physical"
	"tei/internal/ir"
)

// TestModelCandidateSchemaVersionIsTheWireValue pins the literal, not the Go
// constant, the way the plan's own version is pinned: the report is a wire
// contract, and a constant renamed in Go would silently change what consumers
// read.
func TestModelCandidateSchemaVersionIsTheWireValue(t *testing.T) {
	if adoption.ModelCandidateSchemaVersion != "tei.adoption.model-candidate/v0" {
		t.Fatalf("ModelCandidateSchemaVersion=%q, want the published wire value", adoption.ModelCandidateSchemaVersion)
	}
	snapshot := physical.SchemaSnapshot{
		Database: "sales_core",
		Tables: []physical.Table{{
			Schema: "public", Name: "customers", Kind: physical.TableKindTable,
			Columns: []physical.Column{
				{Name: "customer_id", PhysicalType: "int8", Nullable: false, Ordinal: 1},
			},
			PrimaryKey: []string{"customer_id"},
		}},
	}
	report := adoption.BuildModelCandidate(ir.World{}, snapshot, "live-introspection")
	if report.Provenance.Source != "live-introspection" {
		t.Fatalf("provenance source=%q, want live-introspection", report.Provenance.Source)
	}
	if report.SchemaVersion != adoption.ModelCandidateSchemaVersion {
		t.Fatalf("report schemaVersion=%q, want the constant", report.SchemaVersion)
	}
	if report.Effect != "read-only" {
		t.Fatalf("effect=%q", report.Effect)
	}
	if len(report.AuthorityLimits) == 0 {
		t.Fatal("authorityLimits is empty")
	}
	if len(report.Tables) != 1 || report.Tables[0].Data == nil {
		t.Fatalf("tables=%d, want 1 projected", len(report.Tables))
	}
	if report.Totals.Projected != 1 {
		t.Fatalf("totals=%+v", report.Totals)
	}
}
