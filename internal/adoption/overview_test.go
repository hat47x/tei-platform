package adoption_test

import (
	"testing"

	"tei/internal/adoption"
	"tei/internal/core"
	"tei/internal/database"
	"tei/internal/database/persistence"
	"tei/internal/database/physical"
	"tei/internal/ir"
	"tei/internal/semantic"
)

// The fixture describes a legacy system with three observed databases:
//
//	sales_core   declared managed-here  -> planned
//	reporting    declared read-elsewhere -> unmanaged (ownership is not ours)
//	shadow       not declared at all   -> unmanaged
//
// Within sales_core, customers is adopted and orders is not, so the overview has
// a non-zero adopted and not-adopted count to report.

func overviewWorld() ir.World {
	return ir.World{
		Databases: []database.Database{
			{ID: "sales_core", Kind: "relational", Ownership: database.OwnershipManagedHere},
			{ID: "reporting", Kind: "relational", Ownership: "read-elsewhere"},
		},
		Semantics: []semantic.Namespace{{
			ID: "sales",
			Data: []semantic.Data{{
				ID: "public_customers", Symbol: "Customers",
				CandidateKeys: []semantic.CandidateKey{{ID: "public_customers_key"}},
			}},
		}},
		Persistence: []persistence.Mapping{
			{
				ID: "sales_core.customers", Database: "sales_core", SemanticData: "public_customers",
				Table: "public.customers",
				Columns: []persistence.ColumnMapping{
					{Attribute: "public_customers_id", Column: "id", Storage: persistence.StorageInt64, Nullability: persistence.Required},
				},
			},
		},
	}
}

func overviewSnapshot(databaseID string, tables ...string) physical.SchemaSnapshot {
	out := physical.SchemaSnapshot{Database: core.CanonicalID(databaseID)}
	for _, name := range tables {
		out.Tables = append(out.Tables, physical.Table{
			Schema: "public", Name: name, Kind: physical.TableKindTable,
			Columns:    []physical.Column{{Name: "id", PhysicalType: "int8", Ordinal: 1}},
			PrimaryKey: []string{"id"},
		})
	}
	return out
}

// TestOverviewSchemaVersionIsTheWireValue pins the literal.
func TestOverviewSchemaVersionIsTheWireValue(t *testing.T) {
	if adoption.OverviewSchemaVersion != "tei.adoption.overview/v0" {
		t.Fatalf("OverviewSchemaVersion=%q, want the published wire value",
			adoption.OverviewSchemaVersion)
	}
}

// TestOverviewKeepsDatabasesSeparate is the point of the report: a table name
// does not identify an object across databases, so counts are never merged into
// one table list.
func TestOverviewKeepsDatabasesSeparate(t *testing.T) {
	overview := adoption.BuildOverview(overviewWorld(), []physical.SchemaSnapshot{
		overviewSnapshot("sales_core", "customers", "orders"),
		overviewSnapshot("reporting", "daily_totals"),
		overviewSnapshot("shadow", "unknown_table"),
	})

	if len(overview.Databases) != 1 {
		t.Fatalf("planned databases=%d, want 1 (sales_core)", len(overview.Databases))
	}
	sales := overview.Databases[0]
	if sales.Database != "sales_core" {
		t.Fatalf("database=%q", sales.Database)
	}
	if sales.Tables != 2 {
		t.Fatalf("tables=%d, want 2", sales.Tables)
	}
	// customers is adopted, orders is not.
	if sales.Adopted != 1 {
		t.Fatalf("adopted=%d, want 1", sales.Adopted)
	}
	if sales.NotAdopted != 1 {
		t.Fatalf("notAdopted=%d, want 1", sales.NotAdopted)
	}
}

// TestOverviewReportsUnmanagedDatabasesInsteadOfDropping is the coexistence
// rule: a database outside the managed set is reported with its size, and its
// tables are excluded from the totals so TEI does not look responsible for them.
func TestOverviewReportsUnmanagedDatabasesInsteadOfDropping(t *testing.T) {
	overview := adoption.BuildOverview(overviewWorld(), []physical.SchemaSnapshot{
		overviewSnapshot("sales_core", "customers", "orders"),
		overviewSnapshot("reporting", "daily_totals"),
		overviewSnapshot("shadow", "unknown_table"),
	})

	if len(overview.Unmanaged) != 2 {
		t.Fatalf("unmanaged=%+v, want 2", overview.Unmanaged)
	}
	byID := map[core.CanonicalID]adoption.UnmanagedDatabase{}
	for _, entry := range overview.Unmanaged {
		byID[entry.Database] = entry
	}
	// reporting is declared, but its ownership is not managed here.
	reporting := byID["reporting"]
	if reporting.Tables != 1 {
		t.Fatalf("reporting tables=%d, want 1", reporting.Tables)
	}
	found := false
	for _, reason := range reporting.Reasons {
		if reason == "the-workspace-declares-this-database-with-an-ownership-this-report-does-not-manage" {
			found = true
		}
	}
	if !found {
		t.Fatalf("reporting reasons=%v, want the ownership reason", reporting.Reasons)
	}
	// shadow is not declared at all.
	shadow := byID["shadow"]
	if shadow.Tables != 1 {
		t.Fatalf("shadow tables=%d, want 1", shadow.Tables)
	}
	found = false
	for _, reason := range shadow.Reasons {
		if reason == "the-workspace-does-not-declare-this-database" {
			found = true
		}
	}
	if !found {
		t.Fatalf("shadow reasons=%v, want the undeclared reason", shadow.Reasons)
	}

	// Their tables must not be counted as TEI's "not adopted".
	if overview.Totals.Tables != 2 {
		t.Fatalf("totals.tables=%d, want 2 (only the managed database)", overview.Totals.Tables)
	}
	if overview.Totals.NotAdopted != 1 {
		t.Fatalf("totals.notAdopted=%d, want 1", overview.Totals.NotAdopted)
	}
}

// TestOverviewTotalsSumToDatabases keeps the counts honest.
func TestOverviewTotalsSumToDatabases(t *testing.T) {
	overview := adoption.BuildOverview(overviewWorld(), []physical.SchemaSnapshot{
		overviewSnapshot("sales_core", "customers", "orders", "audit_log"),
	})
	totals := overview.Totals
	if totals.Databases != len(overview.Databases) {
		t.Fatalf("totals.databases=%d but %d summaries", totals.Databases, len(overview.Databases))
	}
	var tables, adopted, notAdopted int
	for _, summary := range overview.Databases {
		tables += summary.Tables
		adopted += summary.Adopted
		notAdopted += summary.NotAdopted
	}
	if totals.Tables != tables || totals.Adopted != adopted || totals.NotAdopted != notAdopted {
		t.Fatalf("totals=%+v does not sum the summaries (tables=%d adopted=%d notAdopted=%d)",
			totals, tables, adopted, notAdopted)
	}
	// Every observed table is either adopted or not.
	if totals.Adopted+totals.NotAdopted != totals.Tables {
		t.Fatalf("adopted(%d)+notAdopted(%d) != tables(%d)",
			totals.Adopted, totals.NotAdopted, totals.Tables)
	}
}

// TestOverviewOnNoObservations is the zero case.
func TestOverviewOnNoObservations(t *testing.T) {
	overview := adoption.BuildOverview(overviewWorld(), nil)
	if overview.Databases == nil {
		t.Fatal("databases is nil; an empty overview must still be a list")
	}
	if len(overview.Databases) != 0 {
		t.Fatalf("databases=%d, want 0", len(overview.Databases))
	}
	if overview.Totals != (adoption.OverviewTotals{}) {
		t.Fatalf("totals=%+v, want zero", overview.Totals)
	}
	if len(overview.AuthorityLimits) == 0 {
		t.Fatal("authorityLimits is empty")
	}
}

// TestOverviewNeverClaimsSystemMigrationStatus is the overclaim guard: a
// per-database count must not read as a system-wide migration status.
func TestOverviewNeverClaimsSystemMigrationStatus(t *testing.T) {
	overview := adoption.BuildOverview(overviewWorld(), []physical.SchemaSnapshot{
		overviewSnapshot("sales_core", "customers"),
	})
	want := map[string]bool{
		"a-per-database-count-is-not-a-system-migration-status":                                 true,
		"databases-are-not-merged-because-a-table-name-does-not-identify-an-object-across-them": true,
		"an-unmanaged-database-is-coexistence-not-a-failure":                                    true,
		"an-overview-is-not-evidence-that-any-migration-was-applied":                            true,
	}
	got := map[string]bool{}
	for _, limit := range overview.AuthorityLimits {
		got[limit] = true
	}
	for key := range want {
		if !got[key] {
			t.Fatalf("authorityLimits is missing %q: %v", key, overview.AuthorityLimits)
		}
	}
}
