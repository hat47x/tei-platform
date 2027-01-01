package operations

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"tei/internal/sourceindex"
)

// Two databases may declare the same migration ID. The bare ID stays refused;
// "database/ID" names one of them (#4128).
func TestInspectSameMigrationIDInTwoDatabases(t *testing.T) {
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS("../../reference/workspace")); err != nil {
		t.Fatal(err)
	}
	write := func(path, content string) {
		t.Helper()
		full := filepath.Join(root, filepath.FromSlash(path))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	database, err := os.ReadFile(filepath.Join(root, "databases", "master-data", "database.tei"))
	if err != nil {
		t.Fatal(err)
	}
	write("databases/master-data/database.tei", strings.Replace(string(database), "external-observed", "managed-here", 1))
	write("databases/master-data/migrations/20260826_001/migration.tei",
		"migration 20260826_001 {\n    database master_data\n    recovery forward-fix\n\n    schema sql postgres {\n        SELECT 1;\n    }\n\n    verify sql postgres {\n        SELECT 0;\n    }\n}\n")

	var refused *InspectionError
	_, err = InspectSubject(root, sourceindex.Subject{Kind: "migration", ID: "20260826_001"})
	if !errors.As(err, &refused) || refused.Code != InspectionAmbiguous {
		t.Fatalf("bare id: %v", err)
	}
	for _, id := range []string{"sales_core/20260826_001", "master_data/20260826_001"} {
		subject := sourceindex.Subject{Kind: "migration", ID: id}
		got, err := InspectSubject(root, subject)
		if err != nil {
			t.Fatalf("%s: %v", id, err)
		}
		if err := ValidateInspectionProjection(subject, got); err != nil {
			t.Fatalf("%s: %v", id, err)
		}
		if len(got.Sources.References) != 1 || got.Sources.References[0].Subject.ID != id {
			t.Fatalf("%s: %+v", id, got.Sources.References)
		}
	}
}

// The two forms name one declaration: only the answered id differs. An unknown
// database or migration is not found.
func TestInspectQualifiedMigrationIsTheSameDeclaration(t *testing.T) {
	read := func(id string) map[string]any {
		t.Helper()
		got, err := InspectSubject("../../reference/workspace", sourceindex.Subject{Kind: "migration", ID: id})
		if err != nil {
			t.Fatalf("%s: %v", id, err)
		}
		var canonical map[string]any
		if err := json.Unmarshal(got.Canonical, &canonical); err != nil {
			t.Fatal(err)
		}
		if canonical["id"] != id || canonical["database"] != "sales_core" {
			t.Fatalf("%s: %v", id, canonical)
		}
		delete(canonical, "id")
		return canonical
	}
	if bare, qualified := read("20260826_001"), read("sales_core/20260826_001"); !reflect.DeepEqual(bare, qualified) {
		t.Fatalf("different declarations: %v / %v", bare, qualified)
	}
	for _, id := range []string{"unknown/20260826_001", "sales_core/unknown", "master_data/20260826_001"} {
		var refused *InspectionError
		_, err := InspectSubject("../../reference/workspace", sourceindex.Subject{Kind: "migration", ID: id})
		if !errors.As(err, &refused) || refused.Code != InspectionNotFound {
			t.Fatalf("%s: %v", id, err)
		}
	}
}
