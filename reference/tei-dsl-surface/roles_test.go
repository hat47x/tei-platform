package dslsurface

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A product example table is a use of the Data as records; the binding records
// that use beside the rules it expects, and the whole loaded Workspace passes
// the shape check.
func TestWorkspaceExamplesGetAnExampleRole(t *testing.T) {
	w, err := LoadWorkspace(filepath.Join("..", "..", "testdata", "model-test-cases", "example-agreement"), "cases")
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	found := 0
	for _, binding := range w.Roles {
		if binding.Role == RoleExample && binding.Subject == "cases.order_line" {
			found++
			if !hasKeyPrefix(binding.Keys, "rule:") {
				t.Fatalf("example binding = %+v", binding)
			}
		}
	}
	if found != 2 {
		t.Fatalf("example bindings = %d, want 2 (two tables)", found)
	}
	wantMarks := []struct {
		line int
		file string
	}{{6, "semantic/cases/examples.tei.md"}, {12, "semantic/cases/examples.tei.md"}}
	seen := 0
	for _, binding := range w.Roles {
		if binding.Role != RoleExample || binding.Subject != "cases.order_line" {
			continue
		}
		if binding.Source.Line != wantMarks[seen].line || binding.Source.File != wantMarks[seen].file || binding.Source.Col != 1 || binding.Source.Origin != "product-loader" || binding.Source.Span.Start == 0 || binding.Source.Span.End <= binding.Source.Span.Start {
			t.Fatalf("example role %d source=%+v want %s:%d:1 product-loader", seen, binding.Source, wantMarks[seen].file, wantMarks[seen].line)
		}
		seen++
	}
	if diags := ValidateRoles(w); len(diags) > 0 {
		t.Fatalf("loaded Workspace roles: %v", diags)
	}
}

func TestValidateRolesRefusesAnExampleWithoutExpectations(t *testing.T) {
	w := lowerFiles(t, filepath.Join("fixtures", "sales.demo.dsl"))
	w.Roles = append(w.Roles, RoleBinding{Subject: "sales.order_line", Role: RoleExample})
	diags := ValidateRoles(w)
	if len(diags) != 1 || diags[0].Code != "E_ROLE_SHAPE" || !strings.Contains(diags[0].Message, "rule:<rule>") {
		t.Fatalf("diags = %v", diags)
	}
}

func TestShellShowsLoadedWorkspaceExampleRole(t *testing.T) {
	w, err := LoadWorkspace(filepath.Join("..", "..", "testdata", "model-test-cases", "example-agreement"), "cases")
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	var out bytes.Buffer
	sh := &Shell{Workspace: w, Out: &out, Rows: Rows{}}
	if _, err := sh.Execute(":show roles"); err != nil {
		t.Fatalf("show roles: %v", err)
	}
	if !strings.Contains(out.String(), "cases.order_line\texample\trule:") {
		t.Fatalf("example role line missing:\n%s", out.String())
	}
}

// A Markdown file source carries its examples with its definitions: lowering
// attaches the tables as data plus their example role.
func TestLowerMarkdownAttachesExamplesAndRoles(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("fixtures", "examples", "order-examples.tei.md"))
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	w, err := LowerMarkdown("inline", string(b))
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	if len(w.Examples) != 1 {
		t.Fatalf("examples = %d", len(w.Examples))
	}
	found := false
	for _, binding := range w.Roles {
		if binding.Role == RoleExample && binding.Subject == "sales.order_line" {
			found = true
			if binding.Source.Origin != "reader" || binding.Source.File != "inline" || binding.Source.Line != 14 {
				t.Fatalf("file-lowered example locator=%+v", binding.Source)
			}
			if !hasKeyPrefix(binding.Keys, "rule:") {
				t.Fatalf("example binding = %+v", binding)
			}
		}
	}
	if !found {
		t.Fatalf("no example role: %+v", w.Roles)
	}
	if diags := ValidateRoles(w); len(diags) > 0 {
		t.Fatalf("roles: %v", diags)
	}
	var out bytes.Buffer
	sh := &Shell{Workspace: w, Out: &out, Rows: Rows{}}
	if code, err := sh.Execute(":check-examples"); err != nil || code != ShellOK {
		t.Fatalf("code=%d err=%v", code, err)
	}
	if !strings.Contains(out.String(), "ok 3 checks") {
		t.Fatalf("out = %s", out.String())
	}
}

func TestShellShowExamples(t *testing.T) {
	w, err := LoadWorkspace(filepath.Join("..", "..", "testdata", "model-test-cases", "example-agreement"), "cases")
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	var out bytes.Buffer
	sh := &Shell{Workspace: w, Out: &out, Rows: Rows{}}
	if code, err := sh.Execute(":show examples"); err != nil || code != ShellOK {
		t.Fatalf("code=%d err=%v", code, err)
	}
	if strings.Count(out.String(), "example data=cases.order_line") != 2 {
		t.Fatalf("out = %s", out.String())
	}
}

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
