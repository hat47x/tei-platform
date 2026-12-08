package realization

import (
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/database/migration"
	"tei/internal/database/persistence"
	"tei/internal/database/physical"
	"tei/internal/database/providers/postgres"
	"tei/internal/database/schemadiff"
	"tei/internal/environment"
	"tei/internal/ir"
	"tei/internal/semantic"
)

// varcharMapping is one varchar column whose mapping states no width, so a test
// can say what the derivation added.
func varcharMapping() persistence.Mapping {
	return persistence.Mapping{
		ID:           "school_core.student",
		Database:     "school_core",
		SemanticData: "school.student",
		Table:        "public.students",
		Columns: []persistence.ColumnMapping{{
			Attribute: "school.student.code", Column: "code",
			Storage: persistence.StorageVarchar, Nullability: persistence.Required,
		}},
	}
}

func attributeWithLength(id core.CanonicalID, length *int) semantic.Attribute {
	return semantic.Attribute{ID: id, Symbol: "code", TypeRef: "std.text", MaxLength: length}
}

// A declared maximum length on the meaning reaches the physical column, and
// from there the rendered DDL. This is the wiring `tei desired-schema` needs:
// the mapping states the column, the attribute states the length.
func TestSemanticMaxLengthReachesTheRenderedVarcharDDL(t *testing.T) {
	index := map[core.CanonicalID]semantic.Attribute{
		"school.student.code": attributeWithLength("school.student.code", widthPtr(20)),
	}
	mappings := WithSemanticVarcharWidths([]persistence.Mapping{varcharMapping()}, index)
	if got := mappings[0].Columns[0].MaxLength; got == nil || *got != 20 {
		t.Fatalf("derived maxLength=%v, want 20", got)
	}

	snapshot, err := persistence.RealizeDesired(mappings, "school_core", postgres.RealizationPolicy{})
	if err != nil {
		t.Fatalf("realize: %v", err)
	}
	if got := snapshot.Tables[0].Columns[0].PhysicalType; got != "pg_catalog.varchar(20)" {
		t.Fatalf("physical type=%q, want pg_catalog.varchar(20)", got)
	}

	empty := physical.SchemaSnapshot{Database: snapshot.Database}
	diff, err := schemadiff.Compare(snapshot.Normalize(), empty.Normalize())
	if err != nil {
		t.Fatal(err)
	}
	statements, err := migration.Render(environment.ProviderPostgres, diff)
	if err != nil {
		t.Fatal(err)
	}
	if joined := strings.Join(statements, "\n"); !strings.Contains(joined, "pg_catalog.varchar(20)") {
		t.Fatalf("rendered DDL lost the derived width:\n%s", joined)
	}
}

// A mapping that states its own width keeps it. The mapping is the
// database-owned decision; a derivation that replaced it would make the
// mapping's own statement unreadable.
func TestDerivationDoesNotOverwriteAMappingWidth(t *testing.T) {
	mapping := varcharMapping()
	mapping.Columns[0].MaxLength = widthPtr(8)
	index := map[core.CanonicalID]semantic.Attribute{
		"school.student.code": attributeWithLength("school.student.code", widthPtr(20)),
	}
	got := WithSemanticVarcharWidths([]persistence.Mapping{mapping}, index)
	if value := got[0].Columns[0].MaxLength; value == nil || *value != 8 {
		t.Fatalf("maxLength=%v, want the mapping's own 8", value)
	}
}

// An attribute with no declared length adds none. "The Source stated nothing" is
// not "the Source stated unbounded", and a reader must not turn one into the
// other.
func TestDerivationAddsNoWidthWithoutADeclaration(t *testing.T) {
	index := map[core.CanonicalID]semantic.Attribute{
		"school.student.code": attributeWithLength("school.student.code", nil),
	}
	got := WithSemanticVarcharWidths([]persistence.Mapping{varcharMapping()}, index)
	if value := got[0].Columns[0].MaxLength; value != nil {
		t.Fatalf("an undeclared length became %v", *value)
	}
	// Nor does an unindexed attribute invent one.
	missing := WithSemanticVarcharWidths([]persistence.Mapping{varcharMapping()}, map[core.CanonicalID]semantic.Attribute{})
	if value := missing[0].Columns[0].MaxLength; value != nil {
		t.Fatalf("an unindexed attribute became %v", *value)
	}
}

// A width is a varchar question only. A text column that maps to an attribute
// with a declared length must not gain a varchar width, because a text column
// carries no width and the declaration is about characters, not the column.
func TestDerivationLeavesNonVarcharColumnsAlone(t *testing.T) {
	mapping := varcharMapping()
	mapping.Columns[0].Storage = persistence.StorageText
	index := map[core.CanonicalID]semantic.Attribute{
		"school.student.code": attributeWithLength("school.student.code", widthPtr(20)),
	}
	got := WithSemanticVarcharWidths([]persistence.Mapping{mapping}, index)
	if value := got[0].Columns[0].MaxLength; value != nil {
		t.Fatalf("a text column gained a varchar width %v", *value)
	}
}

// The derivation returns copies: it must not mutate the caller's mappings, or a
// second realization of the same World would see widths it never derived.
func TestDerivationDoesNotMutateTheInput(t *testing.T) {
	original := varcharMapping()
	input := []persistence.Mapping{original}
	index := map[core.CanonicalID]semantic.Attribute{
		"school.student.code": attributeWithLength("school.student.code", widthPtr(20)),
	}
	_ = WithSemanticVarcharWidths(input, index)
	if value := input[0].Columns[0].MaxLength; value != nil {
		t.Fatalf("the input mapping was mutated to %v", *value)
	}
}

// SemanticAttributeIndex finds attributes across namespaces, which is what makes
// the derivation independent of how the Source is split into files.
func TestSemanticAttributeIndexFindsEveryAttribute(t *testing.T) {
	world := ir.World{Semantics: []semantic.Namespace{{
		ID: "school",
		Data: []semantic.Data{{
			ID: "school.student",
			Attributes: []semantic.Attribute{
				{ID: "school.student.code", Symbol: "code", TypeRef: "std.text", MaxLength: widthPtr(20)},
			},
		}},
	}}}
	index := SemanticAttributeIndex(world)
	if _, ok := index["school.student.code"]; !ok {
		t.Fatalf("the declared attribute was not indexed: %v", index)
	}
}
