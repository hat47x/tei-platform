package adoption_test

import (
	"testing"

	"tei/internal/adoption"
	"tei/internal/database/physical"
	"tei/internal/ir"
)

// TestTheStageEntryCarriesTheProjectionDiagnostics fixes the travel of the
// projection's own diagnostics into the stage report.
//
// The stages aspect is what a caller consults to decide where an object sits in
// a migration, and the projection's per-table facts — a table with no physical
// key is told no-candidate-key — were computed for every observation but
// stopped at the table plan. A caller reading `expand` saw a gate to cross and
// no hint that the projection itself could not name a key for the table. The
// diagnostics travel as facts about the candidate: they decide nothing about
// the stage or the gate.
func TestTheStageEntryCarriesTheProjectionDiagnostics(t *testing.T) {
	// A table with no primary key and no unique constraint: the projection
	// reports no-candidate-key for it.
	snapshot := physical.SchemaSnapshot{
		Database: "sales_core",
		Tables: []physical.Table{
			{
				Schema: "public", Name: "free_notes", Kind: physical.TableKindTable,
				Columns: []physical.Column{
					{Name: "note_id", PhysicalType: "INTEGER", Nullable: false, Ordinal: 1},
					{Name: "body", PhysicalType: "TEXT", Nullable: true, Ordinal: 2},
				},
			},
		},
	}

	report := adoption.BuildStages(ir.World{}, snapshot)
	if len(report.Entries) != 1 {
		t.Fatalf("entries=%d, want 1", len(report.Entries))
	}
	entry := report.Entries[0]
	if entry.Stage != "expand" {
		t.Fatalf("stage=%q, want expand", entry.Stage)
	}
	if len(entry.CandidateDiagnostics) == 0 {
		t.Fatal("the projection's diagnostics did not travel with the stage entry")
	}
	found := false
	for _, code := range entry.CandidateDiagnostics {
		if code == "no-candidate-key" {
			found = true
		}
	}
	if !found {
		t.Fatalf("candidateDiagnostics=%v, want no-candidate-key", entry.CandidateDiagnostics)
	}
	// The gate is decided without the diagnostics: they are facts about the
	// candidate, not about the stage.
	if entry.GateKind != adoption.GateAcceptedDataAndMapping {
		t.Fatalf("gateKind=%q, want accepted-data-and-mapping", entry.GateKind)
	}
}

// TestARelationStageEntryCarriesNoCandidateDiagnostics fixes the negative: a
// relation entry's candidate is a physical foreign key rather than a projected
// Data, so carrying table diagnostics on it would let a caller read a table's
// projection facts as facts about the relation.
func TestARelationStageEntryCarriesNoCandidateDiagnostics(t *testing.T) {
	report := adoption.BuildStages(relationWorld(), relationSchema())
	if len(report.Entries) == 0 {
		t.Fatal("no relation entries were produced; the test proves nothing")
	}
	for _, entry := range report.Entries {
		if entry.Aspect != "relations" {
			continue
		}
		if len(entry.CandidateDiagnostics) != 0 {
			t.Fatalf("relation entry %s carries candidate diagnostics %v", entry.Object, entry.CandidateDiagnostics)
		}
	}
}

// TestTheStageDiagnosticsDoNotDecideTheGate pins the boundary: for the same
// observation, an entry whose projection reported a problem carries the same
// stage and gate it would carry without the projection running — the
// diagnostics ride along, they do not steer.
func TestTheStageDiagnosticsDoNotDecideTheGate(t *testing.T) {
	// The same table with a key and without: both are candidate-only at
	// expand, waiting on the same gate, whatever the projection said.
	withKey := schemaWithSingleTable("orders", "id")
	withoutKey := physical.SchemaSnapshot{
		Database: "sales_core",
		Tables: []physical.Table{
			{
				Schema: "public", Name: "orders", Kind: physical.TableKindTable,
				Columns: []physical.Column{
					{Name: "id", PhysicalType: "int8", Nullable: false, Ordinal: 1},
				},
			},
		},
	}
	placed := adoption.BuildStages(ir.World{}, withKey)
	bare := adoption.BuildStages(ir.World{}, withoutKey)
	if placed.Entries[0].Stage != bare.Entries[0].Stage {
		t.Fatalf("stage differs with the projection's diagnostics: %q vs %q",
			placed.Entries[0].Stage, bare.Entries[0].Stage)
	}
	if placed.Entries[0].GateKind != bare.Entries[0].GateKind {
		t.Fatalf("gate differs with the projection's diagnostics: %q vs %q",
			placed.Entries[0].GateKind, bare.Entries[0].GateKind)
	}
	if len(placed.Entries[0].CandidateDiagnostics) == len(bare.Entries[0].CandidateDiagnostics) &&
		len(placed.Entries[0].CandidateDiagnostics) == 0 {
		t.Fatal("neither entry carries diagnostics; the fixture proves nothing")
	}
}
