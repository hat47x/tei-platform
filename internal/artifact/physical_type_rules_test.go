package artifact_test

import (
	"strings"
	"testing"

	"tei/internal/artifact"
	"tei/internal/core"
	"tei/internal/database/persistence"
	"tei/internal/database/physical"
	"tei/internal/database/realization"
	"tei/internal/environment"
	"tei/internal/semantic"
)

// measurementColumn is one column the two rules are measured with. The
// declaration is stated here once: both rules read the same Mapping, and the
// expected physical type is decided from the declaration plus the PostgreSQL
// policy — the one rule that keeps — not from either rule's output.
type measurementColumn struct {
	declaration persistence.ColumnMapping
	// expected is the physical type the PostgreSQL policy derives from the
	// declaration. The neutral storage word (int64, varchar, decimal) is not a
	// PostgreSQL type, so a rule that emits it is disagreement, not a type.
	expected string
}

// measurementColumns covers every storage the mapping accepts, with widths
// declared where the declaration carries them.
var measurementColumns = []measurementColumn{
	{declaration: persistence.ColumnMapping{
		Attribute: "sales.order.order_id", Column: "order_id", Storage: persistence.StorageInt64,
	}, expected: "pg_catalog.int8"},
	{declaration: persistence.ColumnMapping{
		Attribute: "sales.order.status", Column: "status", Storage: persistence.StorageVarchar,
		MaxLength: intPtr(100),
	}, expected: "pg_catalog.varchar(100)"},
	{declaration: persistence.ColumnMapping{
		Attribute: "sales.order.note", Column: "note", Storage: persistence.StorageVarchar,
	}, expected: "pg_catalog.varchar"},
	{declaration: persistence.ColumnMapping{
		Attribute: "sales.order.amount", Column: "amount", Storage: persistence.StorageDecimal,
		Precision: intPtr(12), Scale: intPtr(3),
	}, expected: "pg_catalog.numeric(12,3)"},
	{declaration: persistence.ColumnMapping{
		Attribute: "sales.order.bare_amount", Column: "bare_amount", Storage: persistence.StorageDecimal,
	}, expected: "pg_catalog.numeric"},
	{declaration: persistence.ColumnMapping{
		Attribute: "sales.order.memo", Column: "memo", Storage: persistence.StorageText,
	}, expected: "pg_catalog.text"},
	{declaration: persistence.ColumnMapping{
		Attribute: "sales.order.ordered_on", Column: "ordered_on", Storage: persistence.StorageDate,
	}, expected: "pg_catalog.date"},
	{declaration: persistence.ColumnMapping{
		Attribute: "sales.order.recorded_at", Column: "recorded_at", Storage: persistence.StorageDateTimeTZ,
	}, expected: "pg_catalog.timestamptz"},
	{declaration: persistence.ColumnMapping{
		Attribute: "sales.order.payload", Column: "payload", Storage: persistence.StorageJSON,
	}, expected: "pg_catalog.jsonb"},
	{declaration: persistence.ColumnMapping{
		Attribute: "sales.order.settled", Column: "settled", Storage: persistence.StorageBoolean,
	}, expected: "pg_catalog.bool"},
}

func intPtr(n int) *int { return &n }

// measurementMapping builds one table mapping from the measurement columns.
func measurementMapping() persistence.Mapping {
	mapping := persistence.Mapping{
		ID:         "sales.order",
		Database:   "sales_core",
		Table:      "public.orders",
		PrimaryKey: []core.CanonicalID{"sales.order.order_id"},
	}
	for _, column := range measurementColumns {
		mapping.Columns = append(mapping.Columns, column.declaration)
	}
	return mapping
}

// Both rules that decide a physical type from the same Persistence Mapping are
// measured, column by column: the artifact snapshot builder and the
// persistence realization through the PostgreSQL policy.
//
// The expectation is decided from the declaration plus the policy — the one
// rule that keeps. A rule that emits the neutral storage word instead of the
// provider's type has not decided a physical type, and the measurement shows
// exactly which columns disagree and what each side said.
func TestBothPhysicalTypeRulesDecideTheSameTypeForEachColumn(t *testing.T) {
	mapping := measurementMapping()

	// Rule 1: the artifact snapshot builder, through the PostgreSQL policy —
	// the same policy rule 2 asks, so after the unification the two sides read
	// one rule.
	policy, err := realization.PolicyFor(environment.ProviderPostgres)
	if err != nil {
		t.Fatalf("the PostgreSQL realization policy: %v", err)
	}
	artifactSnapshot, err := artifact.TableDefinitionSnapshot(mapping, semantic.Data{}, policy)
	if err != nil {
		t.Fatalf("build the artifact snapshot: %v", err)
	}
	artifactTypes := map[string]string{}
	artifactTable := artifactSnapshot.Tables[0]
	for _, column := range artifactTable.Columns {
		artifactTypes[column.Name] = column.PhysicalType
	}

	// Rule 2: the persistence realization through the provider policy.
	realized, err := realization.RealizeDesired([]persistence.Mapping{mapping},
		"sales_core", environment.ProviderPostgres)
	if err != nil {
		t.Fatalf("realize the same mapping: %v", err)
	}
	realizedTypes := map[string]string{}
	var realizedTable *physical.Table
	for i := range realized.Tables {
		if realized.Tables[i].Name == artifactTable.Name {
			realizedTable = &realized.Tables[i]
		}
	}
	if realizedTable == nil {
		t.Fatalf("the realization holds no table %q: %+v", artifactTable.Name, realized.Tables)
	}
	for _, column := range realizedTable.Columns {
		realizedTypes[column.Name] = column.PhysicalType
	}

	// Column by column: the expected type, and what each rule said.
	var disagreements []string
	for _, measurement := range measurementColumns {
		name := measurement.declaration.Column
		want := measurement.expected
		got1, in1 := artifactTypes[name]
		got2, in2 := realizedTypes[name]
		if got1 != want || got2 != want {
			disagreements = append(disagreements,
				"  "+name+": expected "+want+", artifact rule said "+quoteOrMissing(got1, in1)+
					", persistence rule said "+quoteOrMissing(got2, in2))
		}
	}
	if len(disagreements) != 0 {
		t.Fatalf("the two physical-type rules disagree for %d of %d column(s):\n%s",
			len(disagreements), len(measurementColumns), strings.Join(disagreements, "\n"))
	}
}

// quoteOrMissing renders a value, or states that a rule produced nothing.
func quoteOrMissing(value string, present bool) string {
	if !present {
		return "(no column)"
	}
	if value == "" {
		return "(empty)"
	}
	return "\"" + value + "\""
}
