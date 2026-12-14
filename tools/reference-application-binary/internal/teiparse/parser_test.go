package teiparse

import (
	"os"
	"path/filepath"
	"testing"
)

func TestParseWorldReferenceWorkspace(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	root := filepath.Join(wd, "..", "..", "..", "..", "reference", "workspace")
	world, err := ParseWorld(root)
	if err != nil {
		t.Fatalf("parse world: %v", err)
	}
	t.Logf("databases=%d migrations=%d", len(world.Databases), len(world.Migrations))
	for _, db := range world.Databases {
		t.Logf("database name=%q kind=%q", db.Name, db.Kind)
	}
	for _, m := range world.Migrations {
		t.Logf("migration id=%q database=%q schema=%d data=%d verify=%d", m.ID, m.Database, len(m.SchemaSQL), len(m.DataSQL), len(m.VerifySQL))
	}
	if len(world.Databases) == 0 {
		t.Fatalf("expected databases, got 0")
	}
	if len(world.Migrations) == 0 {
		t.Fatalf("expected migrations, got 0")
	}
}

// A verify header carries one of two declarations, and the parser must keep
// them apart: `expect <count>` (a number to compare) and `violations` (a
// returned row is the failure). Neither is inferred from the other.
func TestParseVerifyHeaderKeepsTheTwoDeclarationsApart(t *testing.T) {
	cases := []struct {
		header   string
		dialect  string
		expected string
	}{
		{header: "sqlite {", dialect: "sqlite", expected: ""},
		{header: "postgres expect 0 {", dialect: "postgres", expected: "expect 0"},
		{header: "sqlite violations {", dialect: "sqlite", expected: "violations"},
		{header: "sqlite expect 3 note {", dialect: "sqlite", expected: "expect 3"},
	}
	for _, c := range cases {
		dialect, expectation := parseVerifyHeader(c.header)
		if dialect != c.dialect || expectation != c.expected {
			t.Fatalf("header %q parsed as dialect=%q declaration=%q, want %q/%q",
				c.header, dialect, expectation, c.dialect, c.expected)
		}
	}
}

// The two declarations are exclusive: a header that names both is not a check
// the generated migrate can run, so the parser keeps only what it can read.
func TestParseVerifyHeaderDoesNotMergeBothDeclarations(t *testing.T) {
	_, expectation := parseVerifyHeader("sqlite expect 0 violations {")
	if expectation == "expect 0 violations" || expectation == "violations" {
		t.Fatalf("a header naming both declarations produced %q", expectation)
	}
}
