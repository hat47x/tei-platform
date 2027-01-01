package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tei/tools/reference-application-binary/internal/appgen"
)

// A declaration may carry an instruction step: prose the caller must act on.
// The generated application has no notion of it — it runs schema, data and
// verify steps — so generation must ignore the prose without losing the steps
// it does carry, and without putting the prose into generated code.
func TestGenerationIgnoresAnInstructionStep(t *testing.T) {
	ws := l5SQLiteWorkspace(t)
	versions := filepath.Join(ws, "databases", "sales-core", "migrations")
	id := "20261213_050"
	l5WriteMigration(t, versions, id, `CREATE TABLE IF NOT EXISTS orders (id TEXT PRIMARY KEY);`)
	// Add the instruction step to the version the generator reads.
	path := filepath.Join(versions, id, "migration.tei")
	body := "migration " + id + " {\n    database sales_core\n    recovery forward-fix\n\n" +
		"    schema sql sqlite {\n        CREATE TABLE IF NOT EXISTS orders (id TEXT PRIMARY KEY);\n    }\n\n" +
		"    instruction {\n        re-introspect database and compare with desired physical schema\n    }\n}\n"
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatalf("write the version with an instruction: %v", err)
	}

	model, err := appgen.ExtractModel(ws, "order_entry")
	if err != nil {
		t.Fatalf("extract model from a declaration with an instruction: %v", err)
	}
	var found bool
	for _, migration := range model.Migrations {
		if migration.ID == id {
			found = true
			if strings.TrimSpace(migration.SchemaSQL) == "" {
				t.Fatalf("the schema step was lost while ignoring the instruction: %#v", migration)
			}
			if strings.Contains(migration.SchemaSQL, "re-introspect") ||
				strings.Contains(migration.DataSQL, "re-introspect") ||
				strings.Contains(migration.VerifySQL, "re-introspect") {
				t.Fatalf("the instruction prose leaked into a step: %#v", migration)
			}
		}
	}
	if !found {
		t.Fatalf("the version with an instruction was not carried into the model")
	}

	out := t.TempDir()
	if _, err := appgen.Generate(model, out); err != nil {
		t.Fatalf("generate from a declaration with an instruction: %v", err)
	}
	generated, err := os.ReadFile(filepath.Join(out, "migrations.go"))
	if err != nil {
		t.Fatalf("read the generated migrations: %v", err)
	}
	if strings.Contains(string(generated), "re-introspect") || strings.Contains(string(generated), "instruction") {
		t.Fatalf("generated code carries the instruction prose:\n%s", generated)
	}
	if !strings.Contains(string(generated), "CREATE TABLE IF NOT EXISTS orders") {
		t.Fatalf("generated code lost the schema step the declaration names:\n%s", generated)
	}
}
