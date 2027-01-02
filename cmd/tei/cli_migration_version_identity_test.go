package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/database/migration"
	"tei/internal/workspace"
)

// Migration IDs are unique per database only. A bare ID that two databases
// declare is refused, never resolved to the first one (#4128).
func TestMigrationVersionDeclaredByTwoDatabasesIsNotPicked(t *testing.T) {
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS("../../reference/workspace")); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, "databases", "master-data", "migrations", "20260826_001", "migration.tei")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	declaration := "migration 20260826_001 {\n    database master_data\n    recovery forward-fix\n\n    schema sql postgres {\n        SELECT 1;\n    }\n}\n"
	if err := os.WriteFile(path, []byte(declaration), 0o644); err != nil {
		t.Fatal(err)
	}
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if def, ok := declaredMigration(loaded, "20260826_001"); ok {
		t.Fatalf("bare ID picked %s", def.Database)
	}
	message := noDeclaredMigrationMessage(loaded, "20260826_001")
	if !strings.Contains(message, "master_data/20260826_001, sales_core/20260826_001") {
		t.Fatal(message)
	}
	for _, database := range []string{"sales_core", "master_data"} {
		def, ok := declaredMigration(loaded, database+"/20260826_001")
		if !ok || string(def.Database) != database || def.ID != "20260826_001" {
			t.Fatalf("%s: ok=%v %s/%s", database, ok, def.Database, def.ID)
		}
	}
	if _, ok := declaredMigration(loaded, "unknown/20260826_001"); ok {
		t.Fatal("unknown database resolved")
	}
	suggested := noDeclaredMigrationMessage(loaded, "20990101_001")
	if !strings.HasSuffix(suggested, "declared migrations: master_data/20260826_001, sales_core/20260826_001") {
		t.Fatal(suggested)
	}
	// A declared ID containing "/" can spell another database/ID. It stays
	// valid; a request both answer is refused, and every name offered works.
	for i := range loaded.World.Migrations {
		if loaded.World.Migrations[i].Database == "sales_core" {
			loaded.World.Migrations[i].ID = "master_data/20260826_001"
		}
	}
	if def, ok := declaredMigration(loaded, "master_data/20260826_001"); ok {
		t.Fatalf("a crossing name picked %s", def.Database)
	}
	message = noDeclaredMigrationMessage(loaded, "master_data/20260826_001")
	_, offered, _ := strings.Cut(message, "name one: ")
	for _, name := range strings.Split(offered, ", ") {
		if _, ok := declaredMigration(loaded, name); !ok {
			t.Fatalf("offered name %q does not work: %s", name, message)
		}
	}
	// Two databases share an ID and a third declaration spells one of their
	// qualified names: that one cannot be named, and is not offered as if it could.
	third := loaded.World.Migrations[0]
	third.Database, third.ID = "other", "sales_core/20260826_001"
	loaded.World.Migrations = []migration.Definition{
		{Database: "sales_core", ID: "20260826_001"}, {Database: "master_data", ID: "20260826_001"}, third,
	}
	message = noDeclaredMigrationMessage(loaded, "20260826_001")
	if !strings.Contains(message, "name one: master_data/20260826_001; no -version value names sales_core/20260826_001 alone") {
		t.Fatal(message)
	}
	// When none of the matches can be named, nothing is offered.
	fourth := third
	fourth.ID = "master_data/20260826_001"
	loaded.World.Migrations = append(loaded.World.Migrations, fourth)
	message = noDeclaredMigrationMessage(loaded, "20260826_001")
	if strings.Contains(message, "name one") || !strings.Contains(message, "no -version value names master_data/20260826_001, sales_core/20260826_001 alone") {
		t.Fatal(message)
	}
}
