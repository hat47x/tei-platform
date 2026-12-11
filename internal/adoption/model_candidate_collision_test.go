package adoption_test

import (
	"strings"
	"testing"

	"tei/internal/adoption"
	"tei/internal/database/physical"
	"tei/internal/database/schematosemantic"
	"tei/internal/ir"
)

// #8286 B1 at the adoption level: the candidate report and the plan must name
// the colliding tables' refusal and must not take the non-colliding table's
// candidate away. The expectation is written from the physical snapshot the
// test builds, not from the projection's output.

func b1Snapshot() physical.SchemaSnapshot {
	return physical.SchemaSnapshot{
		Database: "sales_core",
		Tables: []physical.Table{
			{
				Schema: "a", Name: "b_c", Kind: physical.TableKindTable,
				Columns: []physical.Column{
					{Name: "id", PhysicalType: "int8", Ordinal: 1},
					{Name: "amount", PhysicalType: "int8", Ordinal: 2},
				},
			},
			{
				Schema: "a_b", Name: "c", Kind: physical.TableKindTable,
				Columns: []physical.Column{
					{Name: "id", PhysicalType: "int8", Ordinal: 1},
					{Name: "customer_name", PhysicalType: "varchar", Ordinal: 2},
				},
			},
			{
				Schema: "public", Name: "customers", Kind: physical.TableKindTable,
				Columns: []physical.Column{
					{Name: "customer_id", PhysicalType: "int8", Ordinal: 1},
					{Name: "customer_name", PhysicalType: "varchar", Ordinal: 2},
				},
				PrimaryKey: []string{"customer_id"},
			},
		},
	}
}

// TestTheCandidateReportRefusesTheCollidingPairAndKeepsTheRest pins both halves
// of acceptance item 1 in one observation: one row per observed table, the
// colliding pair carries the refusal code, the non-colliding table still carries
// its candidate.
func TestTheCandidateReportRefusesTheCollidingPairAndKeepsTheRest(t *testing.T) {
	report := adoption.BuildModelCandidate(ir.World{}, b1Snapshot(), schematosemantic.SavedSnapshotSource)
	rows := map[string]adoption.TableCandidate{}
	for _, row := range report.Tables {
		rows[row.Table] = row
	}
	if len(rows) != 3 {
		t.Fatalf("rows=%d, want one per observed table (3)", len(rows))
	}
	if report.Totals.Projected != 1 || report.Totals.NotProjected != 2 {
		t.Fatalf("totals=%+v, want one projected and two not projected", report.Totals)
	}

	// The colliding rows say why in the projection's own closed code.
	for _, table := range []string{"a.b_c", "a_b.c"} {
		row := rows[table]
		if row.Data != nil {
			t.Fatalf("%s received a candidate model; it must not be joined to another table's", table)
		}
		if !hasReason(row.Diagnostics, schematosemantic.CandidateDataIDCollides) {
			t.Fatalf("%s diagnostics=%v, want %q", table, row.Diagnostics, schematosemantic.CandidateDataIDCollides)
		}
		if !hasReason(row.Reasons, "the-projection-refused-this-tables-candidate-identity") {
			t.Fatalf("%s reasons=%v, want the refusal reason", table, row.Reasons)
		}
	}

	// The non-colliding row keeps the candidate and describes its own columns.
	customers := rows["public.customers"]
	if customers.Data == nil {
		t.Fatalf("public.customers lost its candidate: reasons=%v", customers.Reasons)
	}
	columns := map[string]bool{}
	for _, attribute := range customers.Data.Attributes {
		columns[attribute.Symbol] = true
	}
	if !columns["customer_id"] || !columns["customer_name"] {
		t.Fatalf("public.customers candidate columns=%v, want customer_id and customer_name", columns)
	}
}

func hasReason(reasons []string, want string) bool {
	for _, reason := range reasons {
		if strings.Contains(reason, want) {
			return true
		}
	}
	return false
}

// TestThePlanNamesTheCollisionWithoutMisjoining is the same observation through
// the plan: both colliding tables stay in the plan (they were observed), each
// carries the collision diagnostic, and neither is reported as modelled.
func TestThePlanNamesTheCollisionWithoutMisjoining(t *testing.T) {
	plan := adoption.Build(ir.World{}, b1Snapshot())
	rows := map[string]adoption.TableAdoption{}
	for _, row := range plan.Tables {
		rows[row.Table] = row
	}
	if len(rows) != 3 {
		t.Fatalf("plan rows=%d, want 3", len(rows))
	}
	for _, table := range []string{"a.b_c", "a_b.c"} {
		row := rows[table]
		if row.State != adoption.CoverageUnexplained {
			t.Fatalf("%s state=%q, want unexplained (the projection refused the table's candidate identity)", table, row.State)
		}
		if !hasReason(row.CandidateDiagnostics, schematosemantic.CandidateDataIDCollides) {
			t.Fatalf("%s candidateDiagnostics=%v, want %q", table, row.CandidateDiagnostics, schematosemantic.CandidateDataIDCollides)
		}
		if row.CandidateData != "" {
			t.Fatalf("%s names candidateData=%q; a refused table has no candidate", table, row.CandidateData)
		}
		if !hasReason(row.Reasons, "the-projection-refused-this-tables-candidate-identity") {
			t.Fatalf("%s reasons=%v, want the refusal reason", table, row.Reasons)
		}
	}
}
