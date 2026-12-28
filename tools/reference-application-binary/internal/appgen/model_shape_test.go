package appgen

import (
	"context"
	"database/sql"
	"slices"
	"testing"

	_ "modernc.org/sqlite"
)

// A composite foreign key that leaves out the referenced columns reads as the
// one that names the primary key in its order, and no other.
func TestModelShapeReadsACompositeForeignKey(t *testing.T) {
	read := func(references string) []ShapeRow {
		db, err := sql.Open("sqlite", ":memory:")
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		db.SetMaxOpenConns(1)
		if _, err := db.Exec("CREATE TABLE p (b, a, PRIMARY KEY (a, b)); CREATE TABLE c (x, y, FOREIGN KEY (x, y) REFERENCES " + references + ");"); err != nil {
			t.Fatal(err)
		}
		rows, err := readShape(context.Background(), db)
		if err != nil {
			t.Fatal(err)
		}
		return rows
	}
	omitted := read("p")
	if named := read("p (a, b)"); !slices.Equal(omitted, named) {
		t.Fatalf("omitted %q, named %q", omitted, named)
	}
	if swapped := read("p (b, a)"); slices.Equal(omitted, swapped) {
		t.Fatalf("another order reads the same: %q", swapped)
	}
}
