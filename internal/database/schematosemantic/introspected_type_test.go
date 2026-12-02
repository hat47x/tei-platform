package schematosemantic_test

import (
	"testing"

	"tei/internal/database/physical"
	"tei/internal/database/schematosemantic"
)

// The introspector states the column type the server itself reported. For
// PostgreSQL that is a schema-qualified name, so `tei db-introspect -semantic`
// used to answer `db.unknown` for every column of every table: I measured a live
// table with ten columns of ten different types and all ten came back unknown.
//
// The unit test above passes bare spellings (`int`, `text`, `numeric`), which is
// why nothing caught it. This test passes the exact strings the PostgreSQL
// introspector produces — read out of `tei db-introspect` against a real table
// I created, not invented — so the qualified form is what is exercised.
func TestProjectReadsTheTypesTheIntrospectorStates(t *testing.T) {
	// These are the physical types `tei db-introspect -provider postgres`
	// returned for a table declared with one column of each type.
	columns := []physical.Column{
		{Name: "a_int8", PhysicalType: "pg_catalog.int8", Ordinal: 1},
		{Name: "a_int4", PhysicalType: "pg_catalog.int4", Ordinal: 2},
		{Name: "a_bool", PhysicalType: "pg_catalog.bool", Ordinal: 3},
		{Name: "a_text", PhysicalType: "pg_catalog.text", Ordinal: 4},
		{Name: "a_varchar", PhysicalType: "pg_catalog.varchar", Ordinal: 5},
		{Name: "a_numeric", PhysicalType: "pg_catalog.numeric", Ordinal: 6},
		{Name: "a_date", PhysicalType: "pg_catalog.date", Ordinal: 7},
		{Name: "a_timestamptz", PhysicalType: "pg_catalog.timestamptz", Ordinal: 8},
		{Name: "a_bytea", PhysicalType: "pg_catalog.bytea", Ordinal: 9},
		{Name: "a_jsonb", PhysicalType: "pg_catalog.jsonb", Ordinal: 10},
	}
	// The answer is a type the standard library declares, because that is the
	// only set of types a Workspace source can name. `jsonb` maps to `std.json`,
	// which the prelude declares as well.
	expected := []string{
		"std.integer", "std.integer", "std.boolean", "std.text", "std.text",
		"std.decimal", "std.date", "std.datetime", "std.binary", "std.json",
	}

	snap := physical.SchemaSnapshot{
		Database:    "introspected",
		CapturedAt:  "2026-12-02T00:00:00Z",
		Fingerprint: "fp-introspected",
		Tables: []physical.Table{
			{
				Schema:     "public",
				Name:       "typed",
				Columns:    columns,
				PrimaryKey: []string{"a_int8"},
			},
		},
	}

	result, err := schematosemantic.Project(snap, schematosemantic.DefaultOptions())
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Namespace.Data) != 1 {
		t.Fatalf("data count=%d", len(result.Namespace.Data))
	}
	attributes := result.Namespace.Data[0].Attributes
	if len(attributes) != len(expected) {
		t.Fatalf("attributes=%d, want %d", len(attributes), len(expected))
	}
	for i, want := range expected {
		if got := string(attributes[i].TypeRef); got != want {
			t.Errorf("column %s (physical %q) projected as %q, want %q",
				columns[i].Name, columns[i].PhysicalType, got, want)
		}
	}
}
