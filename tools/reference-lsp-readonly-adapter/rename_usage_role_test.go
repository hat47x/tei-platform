package main

import (
	"path/filepath"
	"testing"
)

// The Source Index carries a declaration and every use of a subject since the
// usage anchors were introduced (#6862/#7218/#7239/#7248/#7253). A rename plan
// must show which of its occurrences is the declaration and which are uses,
// because the two are written differently (the author's own spelling against
// the qualified identity) and a person deciding the rename reads them
// differently. These tests exercise the rename entry through a USAGE cursor
// position, not the declaration the earlier tests use.
//
// The cursor sits on `attribute sales.order_line.quantity` inside the
// validation body — one of the usage anchors. The expectation is written from
// the plan's contract: the usage carries role "usage", the declaration carries
// role "definition", and both are in the same plan because they are the same
// subject.
func TestRenameFromAUsageCursorListsTheDeclarationAndTheUses(t *testing.T) {
	s := &server{workspace: workspaceRoot(t), docs: map[string]*document{}}
	validationURI := fileURI(filepath.Join(workspaceRoot(t), "semantic", "sales", "validation.tei"))

	// Line 4 (0-based 3), character 14 is the start of
	// `sales.order_line.quantity` in the validation body.
	params := mustJSON(t, map[string]any{
		"textDocument": map[string]any{"uri": validationURI},
		"position":     map[string]any{"line": 3, "character": 14},
		"newName":      "orderedQuantity",
	})
	result, err := s.rename(params)
	if err != nil {
		t.Fatalf("rename from a usage cursor: %v", err)
	}
	shaped, ok := result.(renamePlanResult)
	if !ok {
		t.Fatalf("rename answered %T, want a plan", result)
	}
	if shaped.Subject.ID != "sales.order_line.quantity" {
		t.Fatalf("subject = %v, want sales.order_line.quantity", shaped.Subject)
	}

	var definitions, usages int
	for _, occurrence := range shaped.Occurrences {
		switch occurrence.Role {
		case "definition":
			definitions++
		case "usage":
			usages++
		}
	}
	if definitions != 1 {
		t.Fatalf("the plan carries %d declarations, want exactly one: %+v",
			definitions, shaped.Occurrences)
	}
	if usages == 0 {
		t.Fatalf("the plan carries no usages, though the validation body reads this attribute: %+v",
			shaped.Occurrences)
	}
	// Every usage occurrence sits in the validation file, because that is the
	// only source in the reference Workspace that reads this attribute through
	// an indexed usage anchor.
	for _, occurrence := range shaped.Occurrences {
		if occurrence.Role != "usage" {
			continue
		}
		if occurrence.URI != validationURI {
			t.Fatalf("a usage occurrence names another Source %s", occurrence.URI)
		}
	}
	if shaped.Complete {
		t.Fatalf("the plan claims to be complete, though the reference Workspace has uncovered places")
	}
	if len(shaped.Limits) == 0 {
		t.Fatal("the plan carries no authority limits")
	}
}

// The declaration cursor and the usage cursor must answer about the SAME
// subject: two cursors on one declaration/usage pair are two views of one
// subject, not two subjects that happen to share a name.
func TestRenameFromDeclarationAndUsageCursorsAgreeOnTheSubject(t *testing.T) {
	s := &server{workspace: workspaceRoot(t), docs: map[string]*document{}}
	orderURI := renameTargetURI(t)
	validationURI := fileURI(filepath.Join(workspaceRoot(t), "semantic", "sales", "validation.tei"))

	fromDeclaration, err := s.rename(mustJSON(t, map[string]any{
		"textDocument": map[string]any{"uri": orderURI},
		// Line 24 (0-based 23) is `attribute quantity type std.decimal`;
		// character 14 is the start of `quantity`.
		"position": map[string]any{"line": 23, "character": 14},
		"newName":  "orderedQuantity",
	}))
	if err != nil {
		t.Fatalf("rename from the declaration cursor: %v", err)
	}
	fromUsage, err := s.rename(mustJSON(t, map[string]any{
		"textDocument": map[string]any{"uri": validationURI},
		"position":     map[string]any{"line": 3, "character": 14},
		"newName":      "orderedQuantity",
	}))
	if err != nil {
		t.Fatalf("rename from the usage cursor: %v", err)
	}
	declaredPlan, ok := fromDeclaration.(renamePlanResult)
	if !ok {
		t.Fatalf("declaration cursor answered %T", fromDeclaration)
	}
	usagePlan, ok := fromUsage.(renamePlanResult)
	if !ok {
		t.Fatalf("usage cursor answered %T", fromUsage)
	}
	if declaredPlan.Subject != usagePlan.Subject {
		t.Fatalf("two cursors on one declaration/usage pair answered different subjects: %v vs %v",
			declaredPlan.Subject, usagePlan.Subject)
	}
	if len(declaredPlan.Occurrences) != len(usagePlan.Occurrences) {
		t.Fatalf("the same subject answered %d occurrences from the declaration cursor and %d from the usage cursor",
			len(declaredPlan.Occurrences), len(usagePlan.Occurrences))
	}
}
