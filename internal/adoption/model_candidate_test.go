package adoption_test

import (
	"reflect"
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
		Database:    "sales_core",
		CapturedAt:  "2026-11-11T00:00:00Z",
		Fingerprint: "observed-fp",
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
	saved := adoption.BuildModelCandidate(ir.World{}, snapshot, "saved-schema-snapshot")
	if saved.Provenance.Source != "saved-schema-snapshot" {
		t.Fatalf("provenance source=%q, want saved-schema-snapshot", saved.Provenance.Source)
	}
	if report.CapturedAt != snapshot.CapturedAt || report.Provenance.CapturedAt != snapshot.CapturedAt {
		t.Fatalf("capture time changed: report=%q provenance=%q", report.CapturedAt, report.Provenance.CapturedAt)
	}
	if report.Provenance.ContentFingerprint == "" || report.ObservedFingerprint != snapshot.Fingerprint {
		t.Fatalf("missing fingerprints: %+v", report)
	}
	// Only the observation route differs. No clock, candidate or identity
	// should change merely because the same observation was read from a file.
	saved.Provenance.Source = report.Provenance.Source
	if !reflect.DeepEqual(saved, report) {
		t.Fatalf("same snapshot yielded different reports beyond source: saved=%+v live=%+v", saved, report)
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
