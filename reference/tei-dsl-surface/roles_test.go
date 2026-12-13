package dslsurface

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"
)

func TestValidateRolesAcceptsEveryFixture(t *testing.T) {
	for _, fixture := range []string{
		filepath.Join("fixtures", "sales.demo.dsl"),
		filepath.Join("fixtures", "sales.validation.dsl"),
		filepath.Join("fixtures", "scopes.demo.dsl"),
		filepath.Join("fixtures", "aggregates2.demo.dsl"),
		filepath.Join("fixtures", "members.demo.dsl"),
		filepath.Join("fixtures", "groups.demo.dsl"),
	} {
		w := lowerFiles(t, fixture)
		if diags := ValidateRoles(w); len(diags) > 0 {
			t.Fatalf("%s: %v", fixture, diags)
		}
	}
}

func TestValidateRolesRefusesAHalfShape(t *testing.T) {
	w := lowerFiles(t, filepath.Join("fixtures", "sales.demo.dsl"))
	w.Roles = append(w.Roles,
		RoleBinding{Subject: "sales.order_line", Role: RoleData, Keys: []string{"relation"}},
		RoleBinding{Subject: "sales.non_negative", Role: RoleImplementation, Keys: nil},
	)
	diags := ValidateRoles(w)
	if len(diags) != 2 {
		t.Fatalf("diags = %v", diags)
	}
	for _, d := range diags {
		if d.Code != "E_ROLE_SHAPE" {
			t.Fatalf("diags = %v", diags)
		}
	}
	if !strings.Contains(diags[0].Message, "lacks an attribute") {
		t.Fatalf("first diagnostic = %s", diags[0].Message)
	}
	if !strings.Contains(diags[1].Message, "use:<implementation>") {
		t.Fatalf("second diagnostic = %s", diags[1].Message)
	}
}

func TestValidateRolesRefusesANonCanonicalSubject(t *testing.T) {
	w := lowerFiles(t, filepath.Join("fixtures", "sales.demo.dsl"))
	w.Roles = append(w.Roles, RoleBinding{Subject: "NotCanonical", Role: RoleType})
	diags := ValidateRoles(w)
	if len(diags) != 1 || diags[0].Code != "E_ROLE_SUBJECT" {
		t.Fatalf("diags = %v", diags)
	}
}

func TestShellCheckRoles(t *testing.T) {
	w := lowerFiles(t, filepath.Join("fixtures", "sales.demo.dsl"))
	var out bytes.Buffer
	sh := &Shell{Workspace: w, Out: &out, Rows: Rows{}}
	code, err := sh.Execute(":check-roles")
	if err != nil || code != ShellOK {
		t.Fatalf("code=%d err=%v", code, err)
	}
	if !strings.Contains(out.String(), "ok ") || !strings.Contains(out.String(), "role binding(s)") {
		t.Fatalf("out = %s", out.String())
	}
}

func TestShellCheckRolesReportsViolations(t *testing.T) {
	w := lowerFiles(t, filepath.Join("fixtures", "sales.demo.dsl"))
	w.Roles = append(w.Roles, RoleBinding{Subject: "sales.order_line", Role: RoleRule, Keys: []string{"attribute"}})
	var out bytes.Buffer
	sh := &Shell{Workspace: w, Out: &out, Rows: Rows{}}
	code, err := sh.Execute(":check-roles")
	if err != nil || code != ShellFalse {
		t.Fatalf("code=%d err=%v", code, err)
	}
	if !strings.Contains(out.String(), "role violation E_ROLE_SHAPE") || !strings.Contains(out.String(), "1 role violation(s)") {
		t.Fatalf("out = %s", out.String())
	}
}
