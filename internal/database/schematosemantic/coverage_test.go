package schematosemantic_test

import (
	"strings"
	"testing"

	"tei/internal/database/persistence"
	"tei/internal/database/physical"
	"tei/internal/database/schematosemantic"
	"tei/internal/environment"
)

// The expectations below are written from the round-trip question, not from
// the implementation: a reverse engineering is faithful for a column when the
// provider's own realization policy would write that column's physical type
// back. A model that maps a database column to a storage type which would
// rebuild a different column is wrong even though it "has" the attribute.

// pgSnapshot mirrors what PostgreSQL introspection actually produces: types
// are namespace-qualified, and a table can carry a primary key, a unique
// constraint, a foreign key and an index at once.
func pgSnapshot() physical.SchemaSnapshot {
	return physical.SchemaSnapshot{
		Database: "sales_core",
		Tables: []physical.Table{
			{
				Schema: "public", Name: "orders", Kind: physical.TableKindTable,
				Columns: []physical.Column{
					{Name: "order_id", PhysicalType: "pg_catalog.int8", Nullable: false, Ordinal: 1},
					{Name: "customer_id", PhysicalType: "pg_catalog.int8", Nullable: false, Ordinal: 2},
					{Name: "status", PhysicalType: "pg_catalog.text", Nullable: true, Ordinal: 3},
					{Name: "total", PhysicalType: "pg_catalog.numeric(12,3)", Nullable: true, Ordinal: 4},
					{Name: "ordered_on", PhysicalType: "pg_catalog.date", Nullable: false, Ordinal: 5},
					{Name: "audited", PhysicalType: "pg_catalog.bool", Nullable: true, Ordinal: 6},
				},
				PrimaryKey:        []string{"order_id"},
				UniqueConstraints: []physical.UniqueConstraint{{Name: "orders_order_id_key", Columns: []string{"order_id"}}},
				Indexes:           []physical.Index{{Name: "orders_customer_idx", Keys: []physical.IndexKey{physical.ColumnIndexKey("customer_id")}}},
			},
			{
				Schema: "public", Name: "customers", Kind: physical.TableKindTable,
				Columns: []physical.Column{
					{Name: "customer_id", PhysicalType: "pg_catalog.int8", Nullable: false, Ordinal: 1},
					{Name: "name", PhysicalType: "pg_catalog.varchar", Nullable: false, Ordinal: 2},
					{Name: "created_at", PhysicalType: "pg_catalog.timestamptz", Nullable: false, Ordinal: 3},
				},
				PrimaryKey: []string{"customer_id"},
			},
		},
	}
}

func TestCoverageReadsNamespaceQualifiedPhysicalTypes(t *testing.T) {
	// This is the case that matters: a real catalog reports "pg_catalog.int8",
	// and a reverse engineering that only understands bare "int8" would report
	// every column of every real database as unmapped.
	report := schematosemantic.AssessCoverage(pgSnapshot(), schematosemantic.CoverageOptions{
		Provider: environment.ProviderPostgres,
	})

	// The report is partial, and the two reasons are stated: a boolean column
	// has no declared persistence storage type, and the candidate model has no
	// index declaration. Neither is a mapping bug; both are real limits of the
	// target model, and a report that said "complete" would hide them.
	if report.Status != schematosemantic.CoveragePartial {
		t.Fatalf("status=%q, want partial; gaps=%#v", report.Status, report.Gaps)
	}
	if report.TablesObserved != 2 {
		t.Fatalf("tablesObserved=%d", report.TablesObserved)
	}
	if report.ColumnsObserved != 9 {
		t.Fatalf("columnsObserved=%d, want 9 (6 orders + 3 customers)", report.ColumnsObserved)
	}
	if report.ConstraintsObserved != 3 {
		t.Fatalf("constraintsObserved=%d, want 3 (2 primary keys, 1 unique)", report.ConstraintsObserved)
	}
	if report.IndexesObserved != 1 {
		t.Fatalf("indexesObserved=%d", report.IndexesObserved)
	}
	// The only round-trip failure is the boolean column, which has no declared
	// persistence storage type. The decimal column round-trips because the
	// declared width (12,3) is carried, not dropped.
	if report.RoundTripFailures != 1 {
		t.Fatalf("roundTripFailures=%d, want 1 (the boolean column): %#v", report.RoundTripFailures, report.ColumnTypes)
	}
	// The index is named as a gap because the candidate model has no index
	// declaration. That is a real loss, so the report must not hide it.
	var indexGaps, columnGaps int
	for _, gap := range report.Gaps {
		switch gap.Kind {
		case schematosemantic.ObjectIndex:
			indexGaps++
		case schematosemantic.ObjectColumn:
			columnGaps++
		}
	}
	if indexGaps != 1 || columnGaps != 1 {
		t.Fatalf("gaps=%#v; want one index gap and the one column with no storage type", report.Gaps)
	}

	// Every column declares the storage type that would rebuild it.
	byColumn := map[string]schematosemantic.ColumnTypeMapping{}
	for _, mapping := range report.ColumnTypes {
		byColumn[mapping.Table+"."+mapping.Column] = mapping
	}
	want := map[string]persistence.StorageType{
		"public.orders.order_id":      persistence.StorageInt64,
		"public.orders.status":        persistence.StorageText,
		"public.orders.total":         persistence.StorageDecimal,
		"public.orders.ordered_on":    persistence.StorageDate,
		"public.customers.name":       persistence.StorageVarchar,
		"public.customers.created_at": persistence.StorageDateTimeTZ,
	}
	for column, storage := range want {
		mapping, ok := byColumn[column]
		if !ok {
			t.Fatalf("%s was not mapped; got %#v", column, report.ColumnTypes)
		}
		if mapping.Storage != storage {
			t.Errorf("%s storage=%q, want %q", column, mapping.Storage, storage)
		}
		if !mapping.RoundTrips {
			t.Errorf("%s does not round-trip: %s", column, mapping.Reason)
		}
	}

	// A boolean column reaches the candidate model as db.boolean even though
	// the persistence vocabulary has no boolean storage type. That is a real
	// asymmetry, and the report must say so rather than call it mapped.
	audited, ok := byColumn["public.orders.audited"]
	if !ok {
		t.Fatal("the boolean column was dropped from the report")
	}
	if audited.Storage != "" || audited.RoundTrips {
		t.Fatalf("boolean column=%#v; there is no declared storage type for it", audited)
	}
	if !strings.Contains(audited.Reason, "pg_catalog.bool") {
		t.Fatalf("the reason does not name the physical type: %s", audited.Reason)
	}
}

func TestCoverageReportsUnmappedColumnAsGap(t *testing.T) {
	snapshot := physical.SchemaSnapshot{
		Database: "sales_core",
		Tables: []physical.Table{{
			Schema: "public", Name: "events", Kind: physical.TableKindTable,
			Columns: []physical.Column{
				{Name: "payload", PhysicalType: "pg_catalog.jsonb", Nullable: true},
				{Name: "location", PhysicalType: "public.geometry", Nullable: true},
			},
		}},
	}
	report := schematosemantic.AssessCoverage(snapshot, schematosemantic.CoverageOptions{
		Provider: environment.ProviderPostgres,
	})
	if report.Status != schematosemantic.CoveragePartial {
		t.Fatalf("status=%q", report.Status)
	}
	var mapped, unmapped int
	for _, mapping := range report.ColumnTypes {
		if mapping.Storage == "" {
			unmapped++
		} else {
			mapped++
		}
	}
	if mapped != 1 || unmapped != 1 {
		t.Fatalf("mapped=%d unmapped=%d: %#v", mapped, unmapped, report.ColumnTypes)
	}
	var found bool
	for _, gap := range report.Gaps {
		if gap.Kind == schematosemantic.ObjectColumn && gap.Object == "public.events.location" {
			found = true
			if !strings.Contains(gap.Reason, "public.geometry") {
				t.Fatalf("the gap does not name the type it could not read: %s", gap.Reason)
			}
		}
	}
	if !found {
		t.Fatalf("the unmapped column is not listed as a gap: %#v", report.Gaps)
	}
}

func TestCoverageRoundTripFailureIsReportedWithBothTypes(t *testing.T) {
	// int2 is a real PostgreSQL type but the persistence vocabulary only
	// declares int64, so a model of this column would rebuild int8 and change
	// the column's range. That has to be visible.
	snapshot := physical.SchemaSnapshot{
		Database: "sales_core",
		Tables: []physical.Table{{
			Schema: "public", Name: "items", Kind: physical.TableKindTable,
			Columns: []physical.Column{{Name: "rank", PhysicalType: "pg_catalog.int2", Nullable: false}},
		}},
	}
	report := schematosemantic.AssessCoverage(snapshot, schematosemantic.CoverageOptions{
		Provider: environment.ProviderPostgres,
	})
	if report.RoundTripFailures == 0 {
		t.Fatalf("an int2 column round-tripped to int8 without being reported: %#v", report.ColumnTypes)
	}
	mapping := report.ColumnTypes[0]
	if mapping.RoundTrips {
		t.Fatal("int2 was reported as round-tripping")
	}
	if mapping.RealizedPhysicalType != "pg_catalog.int8" {
		t.Fatalf("realized=%q", mapping.RealizedPhysicalType)
	}
	if !strings.Contains(mapping.Reason, "pg_catalog.int2") || !strings.Contains(mapping.Reason, "pg_catalog.int8") {
		t.Fatalf("the reason does not state both types: %s", mapping.Reason)
	}
}

func TestCoverageWithoutProviderDoesNotClaimRoundTrip(t *testing.T) {
	report := schematosemantic.AssessCoverage(pgSnapshot(), schematosemantic.CoverageOptions{})
	if report.RoundTripFailures == 0 {
		t.Fatal("no provider was selected, so no column can claim a verified round trip")
	}
	// The gap is not a bug in the schema; it is the missing check. The report
	// says the check was not carried.
	var stated bool
	for _, text := range report.NotCarried {
		if strings.Contains(text, "round-trip") {
			stated = true
		}
	}
	if !stated {
		t.Fatalf("notCarried=%#v", report.NotCarried)
	}
}

func TestCoverageOfEmptySchemaIsEmptyNotComplete(t *testing.T) {
	report := schematosemantic.AssessCoverage(
		physical.SchemaSnapshot{Database: "sales_core"},
		schematosemantic.CoverageOptions{Provider: environment.ProviderPostgres})
	if report.Status != schematosemantic.CoverageEmpty {
		t.Fatalf("status=%q, want empty: nothing was observed, which is not the same as complete", report.Status)
	}
	if report.TablesObserved != 0 || len(report.ColumnTypes) != 0 {
		t.Fatalf("report=%#v", report)
	}
}

func TestCoverageTableWithoutColumnsIsAGap(t *testing.T) {
	snapshot := physical.SchemaSnapshot{
		Database: "sales_core",
		Tables: []physical.Table{{
			Schema: "public", Name: "empty", Kind: physical.TableKindTable,
		}},
	}
	report := schematosemantic.AssessCoverage(snapshot, schematosemantic.CoverageOptions{
		Provider: environment.ProviderPostgres,
	})
	if report.Status != schematosemantic.CoveragePartial {
		t.Fatalf("status=%q", report.Status)
	}
	if len(report.Gaps) != 1 || report.Gaps[0].Kind != schematosemantic.ObjectTable || report.Gaps[0].Object != "public.empty" {
		t.Fatalf("gaps=%#v", report.Gaps)
	}
}

// The manifest of what the report does not answer is part of the answer. A
// complete coverage must still say that accepted meaning, business keys and
// stored values were not read.
func TestCoverageStatesWhatItDoesNotEstablish(t *testing.T) {
	report := schematosemantic.AssessCoverage(pgSnapshot(), schematosemantic.CoverageOptions{
		Provider: environment.ProviderPostgres,
	})
	joined := strings.Join(report.NotCarried, "\n")
	for _, must := range []string{"accepted meaning", "business key", "values"} {
		if !strings.Contains(joined, must) {
			t.Errorf("notCarried does not mention %q:\n%s", must, joined)
		}
	}
}

func TestCoverageVocabularyListsEveryAcceptedValue(t *testing.T) {
	for _, status := range schematosemantic.CoverageStatuses {
		if !status.Valid() {
			t.Errorf("CoverageStatuses lists %q but Valid() rejects it", status)
		}
	}
	for _, bad := range []schematosemantic.CoverageStatus{"", "Complete", "done"} {
		if bad.Valid() {
			t.Errorf("Valid() accepted status %q", bad)
		}
	}
	for _, kind := range schematosemantic.SchemaObjectKinds {
		if !kind.Valid() {
			t.Errorf("SchemaObjectKinds lists %q but Valid() rejects it", kind)
		}
	}
	for _, bad := range []schematosemantic.SchemaObjectKind{"", "Table", "relation"} {
		if bad.Valid() {
			t.Errorf("Valid() accepted object kind %q", bad)
		}
	}
}

// A declared decimal width is part of the column. A reverse engineering that
// drops it produces a mapping that rebuilds numeric instead of numeric(12,3),
// so the report must carry the width and pass only when the provider rebuilds
// the same width.
func TestCoverageCarriesDeclaredDecimalWidth(t *testing.T) {
	for _, tc := range []struct {
		name         string
		physicalType string
		roundTrips   bool
		realized     string
	}{
		{"with width", "pg_catalog.numeric(12,3)", true, "pg_catalog.numeric(12,3)"},
		{"bare decimal", "pg_catalog.numeric", true, "pg_catalog.numeric"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			snapshot := physical.SchemaSnapshot{
				Database: "sales_core",
				Tables: []physical.Table{{
					Schema: "public", Name: "lines", Kind: physical.TableKindTable,
					Columns: []physical.Column{{Name: "amount", PhysicalType: tc.physicalType, Nullable: false}},
				}},
			}
			report := schematosemantic.AssessCoverage(snapshot, schematosemantic.CoverageOptions{
				Provider: environment.ProviderPostgres,
			})
			mapping := report.ColumnTypes[0]
			if mapping.Storage != persistence.StorageDecimal {
				t.Fatalf("storage=%q", mapping.Storage)
			}
			if mapping.RoundTrips != tc.roundTrips {
				t.Fatalf("roundTrips=%v, want %v (reason %s)", mapping.RoundTrips, tc.roundTrips, mapping.Reason)
			}
			if mapping.RealizedPhysicalType != tc.realized {
				t.Fatalf("realized=%q, want %q", mapping.RealizedPhysicalType, tc.realized)
			}
			if tc.physicalType == "pg_catalog.numeric(12,3)" {
				if mapping.Precision == nil || *mapping.Precision != 12 {
					t.Fatalf("precision=%v", mapping.Precision)
				}
				if mapping.Scale == nil || *mapping.Scale != 3 {
					t.Fatalf("scale=%v", mapping.Scale)
				}
			} else if mapping.Precision != nil || mapping.Scale != nil {
				t.Fatalf("a bare decimal invented a width: precision=%v scale=%v", mapping.Precision, mapping.Scale)
			}
		})
	}
}

// The report counts the constraints it observed so a reader can compare the
// observed structure with what the candidate model carries. A count that
// counted nothing would make the comparison meaningless.
func TestCoverageCountsObservedConstraints(t *testing.T) {
	snapshot := physical.SchemaSnapshot{
		Database: "sales_core",
		Tables: []physical.Table{
			{
				Schema: "public", Name: "customers", Kind: physical.TableKindTable,
				Columns:    []physical.Column{{Name: "customer_id", PhysicalType: "pg_catalog.int8", Nullable: false}},
				PrimaryKey: []string{"customer_id"},
			},
			{
				Schema: "public", Name: "orders", Kind: physical.TableKindTable,
				Columns: []physical.Column{
					{Name: "order_id", PhysicalType: "pg_catalog.int8", Nullable: false},
					{Name: "customer_id", PhysicalType: "pg_catalog.int8", Nullable: false},
					{Name: "external_id", PhysicalType: "pg_catalog.varchar", Nullable: true},
				},
				PrimaryKey:        []string{"order_id"},
				UniqueConstraints: []physical.UniqueConstraint{{Name: "orders_external_id_key", Columns: []string{"external_id"}}},
				ForeignKeys: []physical.ForeignKey{{
					Name: "orders_customer_fk", Columns: []string{"customer_id"},
					ReferencedSchema: "public", ReferencedTable: "customers", ReferencedColumns: []string{"customer_id"},
				}},
			},
		},
	}
	report := schematosemantic.AssessCoverage(snapshot, schematosemantic.CoverageOptions{
		Provider: environment.ProviderPostgres,
	})
	// Two primary keys, one unique constraint and one foreign key.
	if report.ConstraintsObserved != 4 {
		t.Fatalf("constraintsObserved=%d, want 4", report.ConstraintsObserved)
	}
	// The report also names the constraint kinds it knows about, so a reader
	// can tell which family a gap belongs to.
	for _, kind := range []schematosemantic.SchemaObjectKind{
		schematosemantic.ObjectTable, schematosemantic.ObjectColumn,
		schematosemantic.ObjectConstraint, schematosemantic.ObjectIndex,
	} {
		if !kind.Valid() {
			t.Errorf("object kind %q is not accepted", kind)
		}
	}
}
