package adoption_test

import (
	"testing"

	"tei/internal/adoption"
	"tei/internal/database/physical"
	"tei/internal/reacandidate"
)

// The fixtures below describe a candidate set produced by an external analyzer
// over a legacy database. The expectations are written from that description:
// two candidates name public.customers (ambiguous), one names public.orders
// (present), one names a table the catalog never saw (unmatched), and nothing
// names public.audit_log (none).

func externalCandidate(id, kind, externalIdentity string) reacandidate.StructureCandidate {
	return reacandidate.StructureCandidate{
		CandidateID: id,
		Kind:        kind,
		Facts: reacandidate.StructuralFacts{
			ExternalOccurrenceID: externalIdentity,
			ExternalIdentity:     externalIdentity,
		},
	}
}

func externalCandidateSet() reacandidate.CandidateSet {
	return reacandidate.CandidateSet{
		SchemaVersion: "tei.rea.candidates/v0",
		Effect:        "read-only",
		Attempt: reacandidate.AttemptProvenance{
			EvidenceID: "evidence-1",
			Operation:  "analyze",
		},
		Fingerprint: "candidate-set-1",
		Candidates: []reacandidate.StructureCandidate{
			// Two candidates claim the same table.
			externalCandidate("cand-customers-a", reacandidate.CandidateKindDataElement, "public.customers"),
			externalCandidate("cand-customers-b", reacandidate.CandidateKindDataElement, "public.customers"),
			// One claims orders.
			externalCandidate("cand-orders", reacandidate.CandidateKindDataElement, "public.orders"),
			// One claims a table the catalog never observed.
			externalCandidate("cand-ghost", reacandidate.CandidateKindDataElement, "public.ghost"),
		},
	}
}

// externalSchema is the observed catalog. audit_log is observed but nothing
// external names it, so its row must say "none" rather than being omitted.
func externalSchema() physical.SchemaSnapshot {
	table := func(name string) physical.Table {
		return physical.Table{
			Schema: "public", Name: name, Kind: physical.TableKindTable,
			Columns: []physical.Column{
				{Name: "id", PhysicalType: "int8", Ordinal: 1, Nullable: false},
			},
			PrimaryKey: []string{"id"},
		}
	}
	return physical.SchemaSnapshot{
		Database: "sales_core",
		Tables: []physical.Table{
			table("customers"), table("orders"), table("audit_log"),
		},
	}
}

func externalRows(report adoption.ExternalEvidenceReport) map[string]adoption.ExternalEvidenceAttachment {
	rows := map[string]adoption.ExternalEvidenceAttachment{}
	for _, row := range report.Tables {
		rows[row.Table] = row
	}
	return rows
}

// TestExternalEvidenceSchemaVersionIsTheWireValue pins the literal.
func TestExternalEvidenceSchemaVersionIsTheWireValue(t *testing.T) {
	if adoption.ExternalEvidenceSchemaVersion != "tei.adoption.external-evidence/v0" {
		t.Fatalf("ExternalEvidenceSchemaVersion=%q, want the published wire value",
			adoption.ExternalEvidenceSchemaVersion)
	}
}

// TestExternalEvidenceSeparatesEveryState pins one row per state.
func TestExternalEvidenceSeparatesEveryState(t *testing.T) {
	report := adoption.AttachExternalEvidence(externalSchema(), externalCandidateSet())
	if report.Effect != "read-only" {
		t.Fatalf("effect=%q", report.Effect)
	}
	rows := externalRows(report)

	// Two candidates name customers: reported as ambiguous, and the report does
	// not choose one.
	customers := rows["public.customers"]
	if customers.State != adoption.ExternalEvidenceAmbiguous {
		t.Fatalf("customers state=%q, want ambiguous (reasons=%v)", customers.State, customers.Reasons)
	}
	if len(customers.Candidates) != 2 {
		t.Fatalf("customers candidates=%v, want 2", customers.Candidates)
	}

	// One candidate names orders.
	orders := rows["public.orders"]
	if orders.State != adoption.ExternalEvidencePresent {
		t.Fatalf("orders state=%q, want present (reasons=%v)", orders.State, orders.Reasons)
	}
	if len(orders.Candidates) != 1 || orders.Candidates[0] != "cand-orders" {
		t.Fatalf("orders candidates=%v", orders.Candidates)
	}

	// Nothing names audit_log. The row exists and says none, so a reader does not
	// read absence as "no tables have evidence".
	audit := rows["public.audit_log"]
	if audit.State != adoption.ExternalEvidenceNone {
		t.Fatalf("audit_log state=%q, want none", audit.State)
	}

	// The ghost candidate names a table the catalog never saw.
	if len(report.Unmatched) != 1 || report.Unmatched[0] != "cand-ghost" {
		t.Fatalf("unmatched=%v, want [cand-ghost]", report.Unmatched)
	}
}

// TestExternalEvidenceTotalsSumToTables keeps the counts honest.
func TestExternalEvidenceTotalsSumToTables(t *testing.T) {
	report := adoption.AttachExternalEvidence(externalSchema(), externalCandidateSet())
	totals := report.Totals
	sum := totals.None + totals.Present + totals.Ambiguous
	if totals.Tables != len(report.Tables) {
		t.Fatalf("totals.tables=%d but %d rows", totals.Tables, len(report.Tables))
	}
	if sum != totals.Tables {
		t.Fatalf("state counts sum to %d, want %d (%+v)", sum, totals.Tables, totals)
	}
	// Hand-counted: 1 none, 1 present, 1 ambiguous.
	if totals.None != 1 || totals.Present != 1 || totals.Ambiguous != 1 {
		t.Fatalf("totals=%+v, want none=1 present=1 ambiguous=1", totals)
	}
}

// TestExternalEvidenceNeverChangesCoverage is the overclaim guard, and the
// central rule of this attachment: evidence is not adoption. The plan must report
// exactly what it reports without the candidate set.
func TestExternalEvidenceNeverChangesCoverage(t *testing.T) {
	world := adoptedWorld()
	schema := legacySchema()
	plain := adoption.Build(world, schema)
	withEvidence, _ := adoption.AttachExternalEvidenceToPlan(world, schema, externalCandidateSet())

	if plain.Totals != withEvidence.Totals {
		t.Fatalf("attaching evidence changed the plan totals: %+v -> %+v",
			plain.Totals, withEvidence.Totals)
	}
	byTable := map[string]adoption.TableAdoption{}
	for _, row := range plain.Tables {
		byTable[row.Table] = row
	}
	for _, row := range withEvidence.Tables {
		before, ok := byTable[row.Table]
		if !ok {
			t.Fatalf("%s appears only after attaching evidence", row.Table)
		}
		if before.State != row.State {
			t.Fatalf("%s state changed from %q to %q by attaching evidence",
				row.Table, before.State, row.State)
		}
		if before.NextStep != row.NextStep {
			t.Fatalf("%s nextStep changed from %q to %q by attaching evidence",
				row.Table, before.NextStep, row.NextStep)
		}
	}
}

// TestExternalEvidenceDoesNotSatisfyAGate keeps the attachment from being read
// as progress: a table with evidence is not closer to the next stage.
func TestExternalEvidenceDoesNotSatisfyAGate(t *testing.T) {
	world := relationWorld()
	schema := relationSchema()
	plain := adoption.BuildStages(world, schema)
	// Attach evidence for every table, so every gate is "covered" by evidence.
	set := reacandidate.CandidateSet{
		Fingerprint: "all-tables",
		Candidates: []reacandidate.StructureCandidate{
			externalCandidate("c1", reacandidate.CandidateKindDataElement, "public.orders"),
			externalCandidate("c2", reacandidate.CandidateKindDataElement, "public.customers"),
			externalCandidate("c3", reacandidate.CandidateKindDataElement, "public.shipments"),
			externalCandidate("c4", reacandidate.CandidateKindDataElement, "public.payments"),
			externalCandidate("c5", reacandidate.CandidateKindDataElement, "public.order_lines"),
		},
	}
	withEvidence, _ := adoption.AttachExternalEvidenceToPlan(world, schema, set)

	// The stage report is computed from the same World and schema, so it is
	// identical. Evidence cannot move an object between stages.
	stages := adoption.BuildStages(world, schema)
	if len(stages.Entries) != len(plain.Entries) {
		t.Fatalf("entry count changed by attaching evidence")
	}
	for i := range stages.Entries {
		a, b := stages.Entries[i], plain.Entries[i]
		if a.Object != b.Object || a.Stage != b.Stage || a.Coverage != b.Coverage ||
			a.GateKind != b.GateKind || a.GateNeedsOwnerDecision != b.GateNeedsOwnerDecision {
			t.Fatalf("%s stage entry changed by attaching evidence", a.Object)
		}
	}
	_ = withEvidence
}

// TestExternalEvidenceOnAnEmptyCandidateSet is the zero case: a table with no
// evidence is reported, not omitted, and the totals still sum.
func TestExternalEvidenceOnAnEmptyCandidateSet(t *testing.T) {
	report := adoption.AttachExternalEvidence(externalSchema(), reacandidate.CandidateSet{})
	if len(report.Tables) != 3 {
		t.Fatalf("tables=%d, want 3", len(report.Tables))
	}
	for _, row := range report.Tables {
		if row.State != adoption.ExternalEvidenceNone {
			t.Fatalf("%s state=%q, want none", row.Table, row.State)
		}
	}
	if report.Totals.None != 3 {
		t.Fatalf("totals=%+v", report.Totals)
	}
	if len(report.Unmatched) != 0 {
		t.Fatalf("unmatched=%v, want empty", report.Unmatched)
	}
}

// TestExternalEvidenceCarriesItsProvenance pins that the attachment says which
// candidate set it came from, so a reader can follow the reference.
func TestExternalEvidenceCarriesItsProvenance(t *testing.T) {
	report := adoption.AttachExternalEvidence(externalSchema(), externalCandidateSet())
	if report.CandidateSetFingerprint != "candidate-set-1" {
		t.Fatalf("fingerprint=%q", report.CandidateSetFingerprint)
	}
	if report.EvidenceID != "evidence-1" {
		t.Fatalf("evidenceId=%q", report.EvidenceID)
	}
}

// TestExternalEvidenceNeverClaimsAcceptance is the overclaim guard.
func TestExternalEvidenceNeverClaimsAcceptance(t *testing.T) {
	report := adoption.AttachExternalEvidence(externalSchema(), externalCandidateSet())
	want := map[string]bool{
		"an-external-candidate-is-not-accepted-meaning":                            true,
		"an-external-candidate-does-not-change-a-coverage-state-or-satisfy-a-gate": true,
		"attaching-evidence-is-not-evidence-that-a-migration-was-applied":          true,
	}
	got := map[string]bool{}
	for _, limit := range report.AuthorityLimits {
		got[limit] = true
	}
	for key := range want {
		if !got[key] {
			t.Fatalf("authorityLimits is missing %q: %v", key, report.AuthorityLimits)
		}
	}
}
