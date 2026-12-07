package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"tei/internal/database/physical"
)

// The observation that plan-migration reads must name the Database definition
// the plan is made for. Without -database an ad-hoc introspection can only
// stamp the provider name, and plan-migration then refuses it:
//
//	schema database mismatch: desired sales_core actual postgres
//
// naming the definition is what makes the handoff possible.
func TestDBIntrospectStampsTheDatabaseDefinition(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "observed.json")
	binary := buildCLIForTest(t)
	dsn := "file:" + filepath.Join(dir, "probe.db")
	run := exec.Command(binary, "db-introspect", "-provider", "sqlite", "-dsn", dsn,
		"-database", "sales_core", "-snapshot-out", outPath)
	if output, err := run.CombinedOutput(); err != nil {
		t.Fatalf("db-introspect: %v\n%s", err, output)
	}
	raw, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("db-introspect wrote no snapshot: %v", err)
	}
	// The file starts with "{" — a shell redirection would have written a
	// byte order mark and plan-migration would refuse it.
	if len(raw) == 0 || raw[0] != '{' {
		t.Fatalf("the snapshot does not begin with a JSON object: %q", string(raw[:1]))
	}
	var snapshot physical.SchemaSnapshot
	if err := json.Unmarshal(raw, &snapshot); err != nil {
		t.Fatalf("the snapshot is not a SchemaSnapshot: %v", err)
	}
	if string(snapshot.Database) != "sales_core" {
		t.Fatalf("the snapshot names database %q, want sales_core", snapshot.Database)
	}
	// An unnamed observation keeps the provider stamp, which is what an ad-hoc
	// introspection of an unnamed database can honestly say.
	unnamed := filepath.Join(dir, "unnamed.json")
	run = exec.Command(binary, "db-introspect", "-provider", "sqlite", "-dsn", dsn, "-snapshot-out", unnamed)
	if output, err := run.CombinedOutput(); err != nil {
		t.Fatalf("db-introspect without -database: %v\n%s", err, output)
	}
	raw, err = os.ReadFile(unnamed)
	if err != nil {
		t.Fatal(err)
	}
	var unnamedSnapshot physical.SchemaSnapshot
	if err := json.Unmarshal(raw, &unnamedSnapshot); err != nil {
		t.Fatal(err)
	}
	if string(unnamedSnapshot.Database) != "sqlite" {
		t.Fatalf("an unnamed observation named %q, want the provider stamp sqlite", unnamedSnapshot.Database)
	}
}

// buildCLIForTest builds the command's own binary, because the handoff this
// test checks is two invocations of the product binary.
func buildCLIForTest(t *testing.T) string {
	t.Helper()
	binary := filepath.Join(t.TempDir(), "tei-introspect-test")
	if os.PathSeparator == '\\' {
		binary += ".exe"
	}
	build := exec.Command("go", "build", "-o", binary, ".")
	build.Dir = "."
	build.Env = append(os.Environ(), "GOFLAGS=", "GOWORK=off", "GOTOOLCHAIN=local")
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build the CLI: %v\n%s", err, output)
	}
	return binary
}
