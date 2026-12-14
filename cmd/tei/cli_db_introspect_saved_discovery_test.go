package main

import (
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	_ "modernc.org/sqlite"

	"tei/internal/database/schematosemantic"
)

// The saved-snapshot input of db-introspect was implemented (#7243) but the
// help did not name it, and the saved path passed os.Stdout straight through
// while ignoring -snapshot-out and -database: an external developer who saved
// an observation could not discover the re-read, and one who added
// -snapshot-out could believe a file had been written when the saved path had
// ignored it (#6961, owner report 2026-12-10). These expectations run the real
// binary so argv, stdout, stderr and the exit code are the contract.

// writeSavedSnapshotDatabase creates the legacy database the snapshot is taken
// from, the same tables the snapshot tests use.
func writeSavedSnapshotDatabase(t *testing.T) string {
	t.Helper()
	dsn := filepath.Join(t.TempDir(), "legacy.db")
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`
		CREATE TABLE customers (
			customer_id INTEGER PRIMARY KEY,
			customer_name TEXT NOT NULL
		);
		CREATE TABLE orders (
			order_id INTEGER PRIMARY KEY,
			customer_id INTEGER NOT NULL REFERENCES customers(customer_id),
			total NUMERIC
		);
	`); err != nil {
		t.Fatal(err)
	}
	return dsn
}

// savedSnapshotFixture produces the snapshot file the saved path re-reads, and
// pins on the way: the live read writes it through -snapshot-out, so the
// fixture also proves the live path honors that flag.
func savedSnapshotFixture(t *testing.T, binary string) (snapshotPath string) {
	t.Helper()
	dsn := writeSavedSnapshotDatabase(t)
	snapshotPath = filepath.Join(t.TempDir(), "observed.json")
	got := runCLIProcessWithStreams(t, binary,
		"db-introspect", "-provider", "sqlite", "-dsn", dsn,
		"-snapshot-out", snapshotPath)
	if got.code != 0 || got.stderr != "" {
		t.Fatalf("snapshot capture: exit=%d stdout=%q stderr=%q",
			got.code, got.stdout, got.stderr)
	}
	if _, err := os.Stat(snapshotPath); err != nil {
		t.Fatalf("-snapshot-out wrote no file: %v", err)
	}
	return snapshotPath
}

// TestDBIntrospectHelpNamesTheSavedSnapshotInput makes the re-read
// discoverable: the help must name -observed and the conditions the saved
// path applies, because a caller who saved an observation cannot otherwise
// learn that the command reads it back without a database connection.
func TestDBIntrospectHelpNamesTheSavedSnapshotInput(t *testing.T) {
	binary := sharedCLIBinary(t)
	out, code := runCLIProcess(t, binary, "db-introspect", "-h")
	if code != 0 {
		t.Fatalf("db-introspect -h exit=%d", code)
	}
	help := string(out)
	for _, want := range []string{
		"-observed",
		"requires -semantic or -semantic-source",
		"refuses -snapshot-out",
		"-provider and -dsn",
	} {
		if !strings.Contains(help, want) {
			t.Errorf("db-introspect -h does not state %q; a saved observation cannot be discovered", want)
		}
	}
}

// TestDBIntrospectSavedSnapshotAnswersOnStdout proves the re-read works end to
// end through the real binary: the saved file is read without any database
// connection and the semantic projection answers on stdout with the
// saved-snapshot provenance.
func TestDBIntrospectSavedSnapshotAnswersOnStdout(t *testing.T) {
	binary := sharedCLIBinary(t)
	snapshotPath := savedSnapshotFixture(t, binary)

	got := runCLIProcessWithStreams(t, binary,
		"db-introspect", "-observed", snapshotPath, "-semantic")
	if got.code != 0 {
		t.Fatalf("exit=%d stdout=%q stderr=%q", got.code, got.stdout, got.stderr)
	}
	if got.stderr != "" {
		t.Fatalf("a successful answer must leave stderr empty, got %q", got.stderr)
	}
	// The saved path answers with the bare projection document (dispatched but
	// absent from the discovery catalog, no envelope): provenance and namespace
	// sit at the top level, and the provenance names the saved file rather than
	// a live introspection.
	var projection struct {
		Provenance struct {
			Source string `json:"source"`
		} `json:"provenance"`
		Namespace struct {
			ID string `json:"id"`
		} `json:"namespace"`
	}
	if err := json.Unmarshal([]byte(got.stdout), &projection); err != nil {
		t.Fatalf("stdout is not one JSON document: %v (%q)", err, got.stdout)
	}
	if projection.Provenance.Source != schematosemantic.SavedSnapshotSource {
		t.Fatalf("provenance.source=%q, want %q",
			projection.Provenance.Source, schematosemantic.SavedSnapshotSource)
	}
	if projection.Namespace.ID == "" {
		t.Fatalf("the projection carries no namespace: %q", got.stdout)
	}
}

// TestDBIntrospectSavedSnapshotRefusesSnapshotOut closes the false-claim gap:
// the saved path writes to stdout only, so naming -snapshot-out there must be
// refused before a caller believes a file was written.
func TestDBIntrospectSavedSnapshotRefusesSnapshotOut(t *testing.T) {
	binary := sharedCLIBinary(t)
	snapshotPath := savedSnapshotFixture(t, binary)
	outPath := filepath.Join(t.TempDir(), "never-written.json")

	got := runCLIProcessWithStreams(t, binary,
		"db-introspect", "-observed", snapshotPath, "-semantic",
		"-snapshot-out", outPath)
	if got.code != 2 {
		t.Fatalf("exit=%d (want 2) stdout=%q stderr=%q", got.code, got.stdout, got.stderr)
	}
	if !strings.Contains(got.stderr, "-snapshot-out") {
		t.Fatalf("the refusal does not name -snapshot-out: stderr=%q", got.stderr)
	}
	if len(got.stdout) != 0 {
		t.Fatalf("the refusal wrote to stdout: %q", got.stdout)
	}
	if _, err := os.Stat(outPath); !os.IsNotExist(err) {
		t.Fatalf("-snapshot-out was ignored but the file exists anyway: %v", err)
	}
}

// TestDBIntrospectSavedSnapshotRefusesDatabase keeps the saved provenance: the
// saved path must not re-attribute the observation's origin to a Database
// definition the caller names afterward.
func TestDBIntrospectSavedSnapshotRefusesDatabase(t *testing.T) {
	binary := sharedCLIBinary(t)
	snapshotPath := savedSnapshotFixture(t, binary)

	got := runCLIProcessWithStreams(t, binary,
		"db-introspect", "-observed", snapshotPath, "-semantic",
		"-database", "sales_core")
	if got.code != 2 {
		t.Fatalf("exit=%d (want 2) stdout=%q stderr=%q", got.code, got.stdout, got.stderr)
	}
	if !strings.Contains(got.stderr, "-database") {
		t.Fatalf("the refusal does not name -database: stderr=%q", got.stderr)
	}
	if len(got.stdout) != 0 {
		t.Fatalf("the refusal wrote to stdout: %q", got.stdout)
	}
}
