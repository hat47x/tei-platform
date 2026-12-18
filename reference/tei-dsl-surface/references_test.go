package dslsurface

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"
)

func TestValidateReferencesAcceptsFullFixtures(t *testing.T) {
	for _, fixture := range [][]string{
		{filepath.Join("fixtures", "sales.order.dsl"), filepath.Join("fixtures", "sales.validation.dsl")},
		{filepath.Join("fixtures", "scopes.demo.dsl")},
		{filepath.Join("fixtures", "members.demo.dsl")},
	} {
		w := lowerFiles(t, fixture...)
		if diags := ValidateReferences(w); len(diags) > 0 {
			t.Fatalf("%v: %v", fixture, diags)
		}
	}
}

func TestValidateReferencesFindsUnknownRelationTarget(t *testing.T) {
	w, err := lowerSource(t, `namespace sales
data OrderLine
  relation parent to sales.missing many
  attribute quantity std.integer
`)
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	diags := ValidateReferences(w)
	if len(diags) != 1 || diags[0].Code != "E_RELATION_TARGET" || !strings.Contains(diags[0].Message, "sales.missing") {
		t.Fatalf("diags = %v", diags)
	}
}

func TestValidateReferencesFindsUnknownType(t *testing.T) {
	w, err := lowerSource(t, `namespace sales
data OrderLine
  attribute quantity type sales.missing_type
`)
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	diags := ValidateReferences(w)
	if len(diags) != 1 || diags[0].Code != "E_TYPE_UNKNOWN" || !strings.Contains(diags[0].Message, "sales.missing_type") {
		t.Fatalf("diags = %v", diags)
	}
}

func TestValidateReferencesLeavesRulesToTheProductLoader(t *testing.T) {
	// A rules-only source is a partial view: its Data may be declared in a
	// source this caller did not pass, so the surface does not invent the
	// missing Data and does not report the rule.
	w, err := lowerSource(t, `namespace sales
rule sales.order_line.quantity_positive:
  sales.order_line.quantity is positive
`)
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	if diags := ValidateReferences(w); len(diags) > 0 {
		t.Fatalf("diags = %v", diags)
	}
}

func TestShellCheckReferences(t *testing.T) {
	w := lowerFiles(t, filepath.Join("fixtures", "sales.order.dsl"), filepath.Join("fixtures", "sales.validation.dsl"))
	var out bytes.Buffer
	sh := &Shell{Workspace: w, Out: &out, Rows: Rows{}}
	if code, err := sh.Execute(":check-references"); err != nil || code != ShellOK {
		t.Fatalf("code=%d err=%v", code, err)
	}
	if !strings.Contains(out.String(), "ok references") {
		t.Fatalf("out = %s", out.String())
	}

	w, err := lowerSource(t, `namespace sales
data OrderLine
  relation parent to sales.missing many
  attribute quantity std.integer
`)
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	out.Reset()
	sh = &Shell{Workspace: w, Out: &out, Rows: Rows{}}
	if code, err := sh.Execute(":check-references"); err != nil || code != ShellFalse {
		t.Fatalf("code=%d err=%v", code, err)
	}
	if !strings.Contains(out.String(), "reference violation E_RELATION_TARGET") {
		t.Fatalf("out = %s", out.String())
	}
}
