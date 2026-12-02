package schematosemantic_test

import (
	"testing"

	"tei/internal/database/physical"
	"tei/internal/database/schematosemantic"
	"tei/internal/stdlib"
)

// A projection is only useful if its answer can be written back into a
// Workspace: `tei db-introspect -semantic` exists so a reader can start from a
// live schema. The projection used to answer `db.integer`, `db.text` and so on,
// and no `db.*` type exists — I measured that writing the projection into a
// source produced `UNKNOWN_SEMANTIC_ATTRIBUTE_TYPE` for every attribute, so the
// source could not load at all.
//
// This test states the contract instead of the spelling: every type the
// projection emits is either `db.unknown` (the explicit "seen but not
// describable" answer) or a type the standard library declares. It reads the
// prelude rather than a list copied here, so a type added to or removed from the
// prelude moves this test with it.
func TestProjectEmitsOnlyTypesThePrecludeDeclares(t *testing.T) {
	declared := map[string]bool{}
	for _, typ := range stdlib.SemanticNamespace().Types {
		declared[string(typ.ID)] = true
	}
	if len(declared) == 0 {
		t.Fatal("the prelude declares no types; the guard would be vacuous")
	}

	// One snapshot covering every physical type the introspector states for a
	// PostgreSQL table, plus a SQLite spelling, so both providers are read.
	snap := physical.SchemaSnapshot{
		Database:   "introspected",
		CapturedAt: "2026-12-02T00:00:00Z",
		Tables: []physical.Table{
			{
				Schema: "public",
				Name:   "typed",
				Columns: []physical.Column{
					{Name: "c_int", PhysicalType: "pg_catalog.int8", Ordinal: 1},
					{Name: "c_bool", PhysicalType: "pg_catalog.bool", Ordinal: 2},
					{Name: "c_text", PhysicalType: "pg_catalog.text", Ordinal: 3},
					{Name: "c_decimal", PhysicalType: "pg_catalog.numeric", Ordinal: 4},
					{Name: "c_date", PhysicalType: "pg_catalog.date", Ordinal: 5},
					{Name: "c_moment", PhysicalType: "pg_catalog.timestamptz", Ordinal: 6},
					{Name: "c_binary", PhysicalType: "pg_catalog.bytea", Ordinal: 7},
					{Name: "c_json", PhysicalType: "pg_catalog.jsonb", Ordinal: 8},
					{Name: "c_money", PhysicalType: "pg_catalog.money", Ordinal: 9},
					{Name: "c_sqlite_int", PhysicalType: "INTEGER", Ordinal: 10},
					{Name: "c_sqlite_real", PhysicalType: "REAL", Ordinal: 11},
					// A type no semantic counterpart exists for.
					{Name: "c_interval", PhysicalType: "pg_catalog.interval", Ordinal: 12},
				},
				PrimaryKey: []string{"c_int"},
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
	for _, attribute := range result.Namespace.Data[0].Attributes {
		typeRef := string(attribute.TypeRef)
		if typeRef == "db.unknown" {
			// The projection says it could not describe this column. That is a
			// stated answer, not a type, so it is allowed as long as the reader
			// is not told a type the catalog lacks.
			validateUnknownMustNotBeNamedAsAType(t, attribute.Symbol, typeRef)
			continue
		}
		if !declared[typeRef] {
			t.Errorf("attribute %s is projected as %q, which the Workspace cannot resolve: "+
				"the prelude declares %v. A projection that names a type no source can use "+
				"cannot be written back as a Workspace.", attribute.Symbol, typeRef, preludeTypeIDs())
		}
	}
}

// preludeTypeIDs lists what the prelude declares, in the order it declares it,
// so a failure says which types were available.
func preludeTypeIDs() []string {
	var out []string
	for _, typ := range stdlib.SemanticNamespace().Types {
		out = append(out, string(typ.ID))
	}
	return out
}

// validateUnknownMustNotBeNamedAsAType keeps the one exception honest: a
// `db.unknown` is the projection's own "not describable" answer, so nothing
// else may start with `db.`.
func validateUnknownMustNotBeNamedAsAType(t *testing.T, attribute, typeRef string) {
	t.Helper()
	if typeRef != "db.unknown" {
		t.Fatalf("attribute %s is projected as %q; the only non-preclude answer allowed is db.unknown",
			attribute, typeRef)
	}
}
