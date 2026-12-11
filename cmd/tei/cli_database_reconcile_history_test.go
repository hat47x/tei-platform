package main

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// reconcileEntry is one line of the reconcile report's migration history.
type reconcileEntry struct {
	ID                 string `json:"id"`
	State              string `json:"state"`
	RepositoryChecksum string `json:"repositoryChecksum,omitempty"`
	AppliedChecksum    string `json:"appliedChecksum,omitempty"`
	AppliedAt          string `json:"appliedAt,omitempty"`
	Tool               string `json:"tool,omitempty"`
}

// The record the database holds is what the reconcile report reads, so a person
// sees applied, pending and diverged without producing a history file.
//
// The expected states are written from what this test did: it applied one
// declaration, then edited it.
func TestDatabaseReconcileReadsTheRecordFromTheDatabase(t *testing.T) {
	t.Setenv("TEI_PROBE_CREDENTIAL", os.Getenv("TEI_TEST_POSTGRES_DSN"))
	db := realMigrationApplyDatabase(t)
	if _, err := db.Exec(`drop schema public cascade`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`create schema public`); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = db.Exec(`drop schema public cascade`)
		_, _ = db.Exec(`create schema public`)
	})

	dsn := os.Getenv("TEI_TEST_POSTGRES_DSN")
	cli := buildProductCLI(t)

	applied := `migration 20261209_030 {
    database sales_core
    recovery forward-fix

    schema sql postgres {
        CREATE TABLE "public"."report_probe" ("probe_id" text NOT NULL);
    }
}
`
	workspaceRoot := writeDeclarationProbeWorkspace(t, applied)
	runCLI(t, cli, "migration-apply",
		"-workspace", workspaceRoot,
		"-version", "20261209_030",
		"-confirm", "sales_core",
		"-apply", "-dsn", dsn)

	entries := reconcileEntries(t, cli, workspaceRoot, dsn)
	entry := findReconcileEntry(t, entries, "20261209_030")
	if entry.State != "applied" {
		t.Fatalf("the applied declaration reports state %q, want applied", entry.State)
	}
	if entry.AppliedAt == "" {
		t.Fatal("the record carries no applied time")
	}
	if entry.Tool != "native" {
		t.Fatalf("the record names tool %q, want native", entry.Tool)
	}
	if entry.AppliedChecksum == "" {
		t.Fatal("the record carries no checksum")
	}

	// Editing the declaration after it ran is divergence, and the report names
	// both checksums so a reader can see the declaration is not the one that
	// ran.
	edited := `migration 20261209_030 {
    database sales_core
    recovery forward-fix

    schema sql postgres {
        CREATE TABLE "public"."report_probe_edited" ("probe_id" text NOT NULL);
    }
}
`
	entries = reconcileEntries(t, cli, writeDeclarationProbeWorkspace(t, edited), dsn)
	entry = findReconcileEntry(t, entries, "20261209_030")
	if entry.State != "diverged" {
		t.Fatalf("an edited declaration reports state %q, want diverged", entry.State)
	}
	if entry.RepositoryChecksum == "" || entry.AppliedChecksum == "" {
		t.Fatalf("divergence does not name both checksums: %+v", entry)
	}
	if entry.RepositoryChecksum == entry.AppliedChecksum {
		t.Fatal("divergence names the same checksum twice")
	}

	// A declaration the database has never run is pending: the report does not
	// claim it ran just because it is declared.
	freshRoot := writeDeclarationProbeWorkspace(t, `migration 20261209_031 {
    database sales_core
    recovery forward-fix

    schema sql postgres {
        CREATE TABLE "public"."never_ran" ("probe_id" text NOT NULL);
    }
}
`)
	entries = reconcileEntries(t, cli, freshRoot, dsn)
	entry = findReconcileEntry(t, entries, "20261209_031")
	if entry.State != "pending" {
		t.Fatalf("a declared but unrun migration reports %q, want pending", entry.State)
	}
	if entry.AppliedAt != "" || entry.AppliedChecksum != "" {
		t.Fatalf("a pending migration carries applied fields: %+v", entry)
	}
}

// -history and -history-dsn are two sources of one record, so a caller is never
// left guessing which one the report read.
func TestDatabaseReconcileRefusesBothHistorySources(t *testing.T) {
	cli := buildProductCLI(t)
	cmd := exec.Command(cli, "database-reconcile",
		"-workspace", filepath.Join("..", "..", "reference", "workspace"),
		"-database", "sales_core",
		"-provider", "postgres",
		"-actual", writeEmptyObservation(t),
		"-history", "some.jhistory.json",
		"-history-dsn", "postgres://ignored")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	err := cmd.Run()
	if err == nil {
		t.Fatalf("both history sources were accepted: %s", stderr.String())
	}
	if !strings.Contains(stderr.String(), "exclusive") {
		t.Fatalf("the refusal does not say the sources are exclusive: %s", stderr.String())
	}
}

// reconcileEntries runs database-reconcile against the record the database
// holds and returns its migration history entries.
func reconcileEntries(t *testing.T, cli, workspaceRoot, dsn string) []reconcileEntry {
	t.Helper()
	cmd := exec.Command(cli, "database-reconcile",
		"-workspace", workspaceRoot,
		"-database", "sales_core",
		"-provider", "postgres",
		"-actual", writeEmptyObservation(t),
		"-history-dsn", dsn)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("database-reconcile failed: %v\n%s", err, stderr.String())
	}
	var report struct {
		MigrationHistory struct {
			Entries []reconcileEntry `json:"entries"`
		} `json:"migrationHistory"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &report); err != nil {
		t.Fatalf("the report is not JSON: %v\n%s", err, stdout.String())
	}
	return report.MigrationHistory.Entries
}

// findReconcileEntry returns the entry for this migration ID.
func findReconcileEntry(t *testing.T, entries []reconcileEntry, id string) reconcileEntry {
	t.Helper()
	for _, entry := range entries {
		if entry.ID == id {
			return entry
		}
	}
	t.Fatalf("the report carries no entry for %s: %+v", id, entries)
	return reconcileEntry{}
}

// writeEmptyObservation writes a schema snapshot with no table, so the report is
// about the record rather than about schema drift.
func writeEmptyObservation(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "actual.json")
	if err := os.WriteFile(path, []byte(`{"database":"sales_core","tables":[]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}
