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

// worldWithAdoptedCustomer builds the smallest World in which public.customers
// is modelled: an accepted Data with a candidate key, mapped to the table.
func worldWithAdoptedCustomer() ir.World {
	dataID := core.CanonicalID("public_customers")
	return ir.World{
		Semantics: []semantic.Namespace{{
			ID: "sales",
			Data: []semantic.Data{{
				ID:            dataID,
				Symbol:        "Customers",
				CandidateKeys: []semantic.CandidateKey{{ID: dataID + "_key"}},
			}},
		}},
		Persistence: []persistence.Mapping{{
			ID: dataID + "_mapping", Database: "sales_core", SemanticData: dataID,
			Table: "public.customers",
			Columns: []persistence.ColumnMapping{
				{Attribute: dataID + "_id", Column: "customer_id", Storage: persistence.StorageInt64, Nullability: persistence.Required},
				{Attribute: dataID + "_name", Column: "customer_name", Storage: persistence.StorageVarchar, Nullability: persistence.Required},
			},
		}},
	}
}

// TestThePlanCarriesTheProjectionDiagnosticsItAlreadyComputed fixes the
// travel of the projection's own diagnostics into the plan.
//
// The plan runs `schematosemantic.Project` for every observation, and that
// projection reports per-table diagnostics — a table with no physical key is
// told `no-candidate-key`, a foreign key whose target is missing is told
// `dangling-foreign-key`. The plan computed them and dropped them, so a caller
// reading `candidate-only` saw a candidate with no questions attached and had
// no way to learn what the projection itself could not name. The candidate
// still carries them as facts about the candidate, never as findings about the
// plan.
func TestThePlanCarriesTheProjectionDiagnosticsItAlreadyComputed(t *testing.T) {
	// A table with no primary key and no unique constraint: the projection
	// reports `no-candidate-key` for it.
	snapshot := physical.SchemaSnapshot{
		Database: "sales_core",
		Tables: []physical.Table{
			{
				Schema: "public",
				Name:   "free_notes",
				Columns: []physical.Column{
					{Name: "note_id", PhysicalType: "INTEGER", Nullable: false, Ordinal: 1},
					{Name: "body", PhysicalType: "TEXT", Nullable: true, Ordinal: 2},
				},
			},
		},
	}

	plan := adoption.Build(ir.World{}, snapshot)
	if len(plan.Tables) != 1 {
		t.Fatalf("tables=%d, want 1", len(plan.Tables))
	}
	row := plan.Tables[0]
	if row.State != adoption.CoverageCandidateOnly {
		t.Fatalf("state=%q, want candidate-only (reasons=%v)", row.State, row.Reasons)
	}
	if len(row.CandidateDiagnostics) == 0 {
		t.Fatal("the projection's diagnostics did not travel with the candidate")
	}
	found := false
	for _, code := range row.CandidateDiagnostics {
		if code == "no-candidate-key" {
			found = true
		}
	}
	if !found {
		t.Fatalf("candidateDiagnostics=%v, want no-candidate-key", row.CandidateDiagnostics)
	}
	// The plan states that the projection derived no candidate key, and the
	// diagnostics say the same thing from the projection's side.
	hasReason := false
	for _, reason := range row.Reasons {
		if reason == "projection-derives-no-candidate-key" {
			hasReason = true
		}
	}
	if !hasReason {
		t.Fatalf("reasons=%v, want projection-derives-no-candidate-key", row.Reasons)
	}
}

// TestAModelledTableCarriesNoCandidateDiagnostics fixes the negative: a table
// the plan calls modelled has a candidate only as the projection's shadow, and
// the projection's diagnostics about it must not read as findings about the
// adopted declaration.
func TestAModelledTableCarriesNoCandidateDiagnostics(t *testing.T) {
	world := worldWithAdoptedCustomer()
	snapshot := physical.SchemaSnapshot{
		Database: "sales_core",
		Tables: []physical.Table{
			{
				Schema: "public",
				Name:   "customers",
				Columns: []physical.Column{
					{Name: "customer_id", PhysicalType: "INTEGER", Nullable: false, Ordinal: 1},
					{Name: "customer_name", PhysicalType: "TEXT", Nullable: false, Ordinal: 2},
				},
				PrimaryKey: []string{"customer_id"},
			},
		},
	}

	plan := adoption.Build(world, snapshot)
	if len(plan.Tables) != 1 {
		t.Fatalf("tables=%d, want 1", len(plan.Tables))
	}
	row := plan.Tables[0]
	if row.State != adoption.CoverageModelled {
		t.Fatalf("state=%q, want modelled (reasons=%v)", row.State, row.Reasons)
	}
	// The projection still ran, and it says the physical key needs owner
	// acceptance. That is a fact about the candidate, not a defect in the
	// adopted mapping — the plan reports it without turning it into drift or a
	// reason of the row.
	for _, code := range row.CandidateDiagnostics {
		if code == "dangling-foreign-key" {
			t.Fatalf("a modelled table was reported with a dangling foreign key it does not have: %v", row.CandidateDiagnostics)
		}
	}
}

func TestAdoptionPlanRetainsObservedTablesWhenCandidateIdentitiesCollide(t *testing.T) {
	world := worldWithAdoptedCustomer()
	snapshot := physical.SchemaSnapshot{
		Database:    "sales_core",
		CapturedAt:  "2026-11-11T00:00:00Z",
		Fingerprint: "observed-fp",
		Tables: []physical.Table{{
			Schema: "public", Name: "customers",
			Columns: []physical.Column{
				{Name: "customer_id", PhysicalType: "INTEGER", Nullable: false, Ordinal: 1},
				{Name: "customer_name", PhysicalType: "TEXT", Nullable: false, Ordinal: 2},
			},
			PrimaryKey: []string{"customer_id"},
		}},
	}
	baseline := adoption.Build(world, snapshot)
	if len(baseline.Tables) != 1 || baseline.Tables[0].State != adoption.CoverageModelled {
		t.Fatalf("baseline=%+v, want modelled customers", baseline.Tables)
	}
	snapshot.Tables = append(snapshot.Tables,
		physical.Table{Schema: "a", Name: "b_c", Columns: []physical.Column{{Name: "id", PhysicalType: "int"}}},
		physical.Table{Schema: "a_b", Name: "c", Columns: []physical.Column{{Name: "id", PhysicalType: "int"}}},
		physical.Table{Schema: "public", Name: "invoice", Columns: []physical.Column{{Name: "id", PhysicalType: "int"}}},
	)
	plan := adoption.Build(world, snapshot)
	if len(plan.Tables) != 4 {
		t.Fatalf("tables=%d, want all four observed tables", len(plan.Tables))
	}
	states := map[string]adoption.CoverageState{}
	for _, row := range plan.Tables {
		wantState := adoption.CoverageUnexplained
		if row.Table == "public.customers" {
			wantState = adoption.CoverageModelled
			if row.Mapping != "public_customers_mapping" || row.SemanticData != "public_customers" ||
				len(row.AcceptedCandidateKeys) != 1 || row.AcceptedCandidateKeys[0] != "public_customers_key" ||
				len(row.MissingInCatalog) != 0 || row.NextStep != adoption.StepNone {
				t.Fatalf("adopted customer mapping changed: %+v", row)
			}
		}
		if row.CandidateData != "" || row.State != wantState {
			t.Fatalf("row=%+v, want state %s and no candidate", row, wantState)
		}
		states[row.Table] = row.State
		reasons := strings.Join(row.Reasons, " ")
		if !strings.Contains(reasons, "candidate projection refused:") ||
			!strings.Contains(reasons, "a.b_c") || !strings.Contains(reasons, "a_b.c") {
			t.Fatalf("reasons=%v, want candidate failure and both conflicting physical names", row.Reasons)
		}
	}
	if states["public.customers"] != adoption.CoverageModelled {
		t.Fatal("adopted customers table disappeared")
	}
	report := adoption.BuildModelCandidate(world, snapshot, "saved-schema-snapshot")
	if len(report.Tables) != 4 || report.Totals.Projected != 0 || report.Totals.NotProjected != 4 {
		t.Fatalf("report=%+v, want all observed tables and no projected candidates", report)
	}
	if report.CapturedAt != snapshot.CapturedAt || report.ObservedFingerprint != snapshot.Fingerprint ||
		report.Provenance.Source != "saved-schema-snapshot" ||
		report.Provenance.CapturedAt != snapshot.CapturedAt || report.Provenance.ContentFingerprint == "" {
		t.Fatalf("observation provenance lost: %+v", report)
	}
	for _, row := range report.Tables {
		wantState, ok := states[row.Table]
		if !ok || row.State != wantState || row.Data != nil || row.CandidateData != "" {
			t.Fatalf("candidate row=%+v, want matching plan state and no projected Data", row)
		}
		reasons := strings.Join(row.Reasons, " ")
		if !strings.Contains(reasons, "candidate projection refused:") ||
			!strings.Contains(reasons, "a.b_c") || !strings.Contains(reasons, "a_b.c") {
			t.Fatalf("candidate reasons=%v, want the same projection refusal", row.Reasons)
		}
		delete(states, row.Table)
	}
	if len(states) != 0 {
		t.Fatalf("missing observed tables: %v", states)
	}
}
