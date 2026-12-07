package schematosemantic_test

import (
	"strings"
	"testing"

	"tei/internal/database/physical"
	"tei/internal/database/schematosemantic"
)

// sqliteShapedForeignKeySnapshot is the shape a provider that reports no
// referenced schema produces: SQLite's catalog reader states an empty
// ReferencedSchema, so the foreign key names the table only.
//
// The tables live in the "main" schema, which is what SQLite's own catalog
// reports.
func sqliteShapedForeignKeySnapshot() physical.SchemaSnapshot {
	return physical.SchemaSnapshot{
		Database:   "legacy",
		CapturedAt: "2026-12-06T00:00:00Z",
		Tables: []physical.Table{
			{
				Schema: "main",
				Name:   "parent",
				Columns: []physical.Column{
					{Name: "id", PhysicalType: "INTEGER", Nullable: false, Ordinal: 1},
					{Name: "label", PhysicalType: "TEXT", Nullable: true, Ordinal: 2},
				},
				PrimaryKey: []string{"id"},
			},
			{
				Schema: "main",
				Name:   "child",
				Columns: []physical.Column{
					{Name: "id", PhysicalType: "INTEGER", Nullable: false, Ordinal: 1},
					{Name: "parent_id", PhysicalType: "INTEGER", Nullable: false, Ordinal: 2},
				},
				PrimaryKey: []string{"id"},
				ForeignKeys: []physical.ForeignKey{
					{
						Name:              "child_parent_id_fkey",
						Columns:           []string{"parent_id"},
						ReferencedTable:   "parent",
						ReferencedSchema:  "",
						ReferencedColumns: []string{"id"},
					},
				},
			},
		},
	}
}

// TestProjectNamesTheResolvedTargetAttributeOfAForeignKey fixes the rule the
// projection follows for a foreign key whose referenced schema the provider
// does not report.
//
// The expected values are written by hand from the snapshot above: the parent
// table's attribute is `main_parent_id` because that is the rule the
// projection names every attribute with (the qualified table name plus the
// column), and the relation's key has to name THAT attribute. Naming it from
// the raw foreign-key fields instead produced `parents_id` — an attribute no
// Data carries — which is why the rendered source could not be read back.
func TestProjectNamesTheResolvedTargetAttributeOfAForeignKey(t *testing.T) {
	result, err := schematosemantic.Project(sqliteShapedForeignKeySnapshot(), schematosemantic.DefaultOptions())
	if err != nil {
		t.Fatal(err)
	}

	// The parent Data carries the attribute the relation key must name.
	var parentAttributeID string
	for _, data := range result.Namespace.Data {
		if data.Symbol != "parent" {
			continue
		}
		for _, attribute := range data.Attributes {
			if attribute.Symbol == "id" {
				parentAttributeID = string(attribute.ID)
			}
		}
	}
	if parentAttributeID != "main_parent_id" {
		t.Fatalf("the parent attribute id=%q, want main_parent_id", parentAttributeID)
	}

	childFound := false
	for _, data := range result.Namespace.Data {
		if data.Symbol != "child" {
			continue
		}
		childFound = true
		if len(data.Relations) != 1 {
			t.Fatalf("relations=%#v", data.Relations)
		}
		relation := data.Relations[0]
		if len(relation.Keys) != 1 {
			t.Fatalf("relation keys=%#v", relation.Keys)
		}
		if string(relation.Keys[0].TargetAttribute) != "main_parent_id" {
			t.Fatalf("target attribute=%q, want main_parent_id", relation.Keys[0].TargetAttribute)
		}
		if string(relation.Keys[0].SourceAttribute) != "main_child_parent_id" {
			t.Fatalf("source attribute=%q, want main_child_parent_id", relation.Keys[0].SourceAttribute)
		}
		if string(relation.Target) != "main_parent" {
			t.Fatalf("relation target=%q, want main_parent", relation.Target)
		}
	}
	if !childFound {
		t.Fatal("the child Data was not projected")
	}
}

// TestProjectDoesNotCallAValidForeignKeyDangling fixes the other half of the
// same rule: a foreign key that names a table the catalog HAS is not a
// dangling one.
//
// The lookup used the raw referenced fields, which spell ".parent" when the
// provider reports no referenced schema. No snapshot holds that name, so every
// valid foreign key was reported as dangling — and the message named a table
// the database does not have.
func TestProjectDoesNotCallAValidForeignKeyDangling(t *testing.T) {
	result, err := schematosemantic.Project(sqliteShapedForeignKeySnapshot(), schematosemantic.DefaultOptions())
	if err != nil {
		t.Fatal(err)
	}
	for _, diagnostic := range result.Diagnostics {
		if diagnostic.Code == "dangling-foreign-key" {
			t.Fatalf("a valid foreign key was reported as dangling: %+v", diagnostic)
		}
		if strings.Contains(diagnostic.Message, ".parent") {
			t.Fatalf("a diagnostic names a table the database does not have: %+v", diagnostic)
		}
	}
}

// TestProjectStillReportsAForeignKeyToAMissingTable keeps the diagnostic that
// has a meaning: a foreign key whose target the catalog does not hold.
func TestProjectStillReportsAForeignKeyToAMissingTable(t *testing.T) {
	snapshot := sqliteShapedForeignKeySnapshot()
	// Point the child at a table that is not in the catalog.
	snapshot.Tables[1].ForeignKeys[0].ReferencedTable = "missing_parent"

	result, err := schematosemantic.Project(snapshot, schematosemantic.DefaultOptions())
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, diagnostic := range result.Diagnostics {
		if diagnostic.Code == "dangling-foreign-key" {
			found = true
			if !strings.Contains(diagnostic.Message, "missing_parent") {
				t.Fatalf("the diagnostic does not name the missing table: %+v", diagnostic)
			}
			if strings.Contains(diagnostic.Message, ".missing_parent") {
				t.Fatalf("the diagnostic names a table with an empty schema: %+v", diagnostic)
			}
		}
	}
	if !found {
		t.Fatal("a foreign key to a table the catalog does not hold was not reported")
	}
}
