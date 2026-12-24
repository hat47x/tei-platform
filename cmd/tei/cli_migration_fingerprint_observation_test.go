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
	run := func(args ...string) cliProcessStreams {
		t.Helper()
		return runCLIProcessWithStreams(t, binary, append([]string{"migration-fingerprint", "-workspace", workspace, "-database", "sales_core"}, args...)...)
	}

	write("sales_core")
	want, err := migration.ObservationFingerprint(physical.SchemaSnapshot{Database: "sales_core", Tables: []physical.Table{{Schema: "public", Name: "orders", Kind: physical.TableKindTable}}})
	if err != nil {
		t.Fatal(err)
	}
	if got := run("-actual", observed); got.code != 0 || got.stdout != `based-on "`+want+"\"\n" {
		t.Fatalf("exit %d: %s%s", got.code, got.stdout, got.stderr)
	}
	if got := run("-actual", observed, "-version", "20260826_001"); got.code != 2 || !strings.Contains(got.stderr, "one of -version or -actual") {
		t.Fatalf("two questions at once: exit %d: %s%s", got.code, got.stdout, got.stderr)
	}
	write("billing")
	if got := run("-actual", observed); got.code != 2 || !strings.Contains(got.stderr, `"billing"`) {
		t.Fatalf("an observation of another database: exit %d: %s%s", got.code, got.stdout, got.stderr)
	}
}
