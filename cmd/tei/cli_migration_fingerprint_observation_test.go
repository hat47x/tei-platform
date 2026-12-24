package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/database/migration"
	"tei/internal/database/physical"
)

// migration-fingerprint -actual prints the based-on line of the observation it is
// given, and refuses an observation of another database or two questions at once.
func TestMigrationFingerprintNamesAnObservation(t *testing.T) {
	binary := buildProductCLI(t)
	workspace := filepath.Join("..", "..", "reference", "workspace")
	observed := filepath.Join(t.TempDir(), "observed.json")
	write := func(database string) {
		t.Helper()
		if err := os.WriteFile(observed, []byte(`{"database":"`+database+`","tables":[{"schema":"public","name":"orders","kind":"table"}]}`), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	run := func(args ...string) (string, int) {
		t.Helper()
		output, code := runCLIProcess(t, binary, append([]string{"migration-fingerprint", "-workspace", workspace, "-database", "sales_core"}, args...)...)
		return string(output), code
	}

	write("sales_core")
	want, err := migration.ObservationFingerprint(physical.SchemaSnapshot{Database: "sales_core", Tables: []physical.Table{{Schema: "public", Name: "orders", Kind: physical.TableKindTable}}})
	if err != nil {
		t.Fatal(err)
	}
	if output, code := run("-actual", observed); code != 0 || output != `based-on "`+want+"\"\n" {
		t.Fatalf("exit %d: %s", code, output)
	}
	if output, code := run("-actual", observed, "-version", "20260826_001"); code != 2 || !strings.Contains(output, "one of -version or -actual") {
		t.Fatalf("two questions at once: exit %d: %s", code, output)
	}
	write("billing")
	if output, code := run("-actual", observed); code != 2 || !strings.Contains(output, `"billing"`) {
		t.Fatalf("an observation of another database: exit %d: %s", code, output)
	}
}
