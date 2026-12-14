package sqlite_test

import (
	"strings"
	"testing"

	"tei/internal/database/physical"
	"tei/internal/database/providers/sqlite"
	"tei/internal/database/schemadiff"
)

// The same desired physical model must mean the same thing to every provider,
// so the SQLite renderer reads the delete action through the same vocabulary the
// PostgreSQL one does: an unstated policy and an observed no-action both render
// no clause.
func TestSQLiteCarriesTheDeleteAction(t *testing.T) {
	clauseFor := func(t *testing.T, action string) (string, error) {
		t.Helper()
		diff := schemadiff.Diff{
			Database: "sales_core",
			Changes: []schemadiff.Change{
				{Kind: schemadiff.CreateTable, Table: "child", PrimaryKey: []string{"id"}},
				{Kind: schemadiff.AddColumn, Table: "child", Column: &physical.Column{Name: "id", PhysicalType: "int8"}},
				{Kind: schemadiff.AddColumn, Table: "child", Column: &physical.Column{Name: "parent_id", PhysicalType: "int8"}},
				{Kind: schemadiff.AddForeignKey, Table: "child", ForeignKey: &physical.ForeignKey{
					Name: "child_parent_fk", Columns: []string{"parent_id"},
					ReferencedTable: "parent", ReferencedColumns: []string{"id"},
					OnDelete: action,
				}},
			},
		}
		statements, err := sqlite.RenderMigrationSQL(diff)
		if err != nil {
			return "", err
		}
		return strings.Join(statements, "\n"), nil
	}

	// cascade and restrict reach the clause.
	statements, err := clauseFor(t, physical.OnDeleteCascade)
	if err != nil {
		t.Fatalf("cascade: %v", err)
	}
	if !strings.Contains(statements, "ON DELETE CASCADE") {
		t.Fatalf("cascade did not reach the clause: %s", statements)
	}
	statements, err = clauseFor(t, physical.OnDeleteRestrict)
	if err != nil {
		t.Fatalf("restrict: %v", err)
	}
	if !strings.Contains(statements, "ON DELETE RESTRICT") {
		t.Fatalf("restrict did not reach the clause: %s", statements)
	}

	// An unstated policy and an observed no-action are the same enforcement and
	// both render no clause.
	for _, action := range []string{"", physical.OnDeleteNoAction} {
		statements, err = clauseFor(t, action)
		if err != nil {
			t.Fatalf("action %q: %v", action, err)
		}
		if strings.Contains(statements, "ON DELETE") {
			t.Fatalf("action %q rendered a clause: %s", action, statements)
		}
	}

	// A database action the declaration language does not offer is refused by
	// name, not rendered as no action.
	for _, action := range []string{physical.OnDeleteSetNull, physical.OnDeleteSetDefault} {
		if _, err := clauseFor(t, action); err == nil {
			t.Fatalf("action %q was rendered", action)
		}
	}
	// preserve cannot be carried by an enforcing key and is named.
	if _, err := clauseFor(t, "preserve"); err == nil {
		t.Fatal("preserve was rendered")
	} else if !strings.Contains(err.Error(), "preserve") {
		t.Fatalf("the refusal does not name the policy: %v", err)
	}
}
