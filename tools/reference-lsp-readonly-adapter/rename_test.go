package main

import (
	"encoding/json"
	"path/filepath"
	"slices"
	"testing"

	"tei/internal/sourceindex"
)

// renameTarget finds where the reference Workspace writes an attribute that
// the Source Index covers with a declaration and two usages, so the tests do
// not hard-code line numbers.
const renameTargetText = "lineNumber"

// renameTargetURI is the Source the declaration lives in.
func renameTargetURI(t *testing.T) string {
	t.Helper()
	return fileURI(filepath.Join(workspaceRoot(t), "semantic", "sales", "order.tei"))
}

// TestPrepareRenameAnswersTheIdentifierRange checks prepareRename names the
// text that would be renamed, so an editor can show it before a person types.
func TestPrepareRenameAnswersTheIdentifierRange(t *testing.T) {
	s := &server{workspace: workspaceRoot(t), docs: map[string]*document{}}
	params := mustJSON(t, map[string]any{
		"textDocument": map[string]any{"uri": renameTargetURI(t)},
		"position":     map[string]any{"line": 21, "character": 14},
	})
	result, err := s.prepareRename(params)
	if err != nil {
		t.Fatalf("prepareRename: %v", err)
	}
	if result == nil {
		t.Fatal("prepareRename answered null for a declared attribute")
	}
	shaped, ok := result.(map[string]any)
	if !ok {
		t.Fatalf("prepareRename answered %T, want a range with a placeholder", result)
	}
	if shaped["placeholder"] != renameTargetText {
		t.Fatalf("the placeholder is %v, want %q", shaped["placeholder"], renameTargetText)
	}
}

// The cursor may sit on a use that follows the declaration in the same file.
// An editor renames at the range it is given, so that range must hold the cursor.
func TestPrepareRenameAnswersTheOccurrenceUnderTheCursor(t *testing.T) {
	s := &server{workspace: workspaceRoot(t), docs: map[string]*document{}}
	index, _, err := s.loadIndexFor("semantic/sales/order.tei")
	if err != nil {
		t.Fatal(err)
	}
	for _, use := range index.References {
		if use.Role != sourceindex.RoleUsage || !slices.ContainsFunc(index.References, func(ref sourceindex.Reference) bool {
			return ref.Role == sourceindex.RoleDefinition && ref.Subject == use.Subject && ref.ArtifactPath == use.ArtifactPath
		}) {
			continue
		}
		cursor := map[string]any{"line": use.Range.Start.Line - 1, "character": use.Range.Start.Column - 1}
		result, err := s.prepareRename(mustJSON(t, map[string]any{
			"textDocument": map[string]any{"uri": fileURI(filepath.Join(workspaceRoot(t), filepath.FromSlash(use.ArtifactPath)))},
			"position":     cursor,
		}))
		if err != nil || result == nil {
			t.Fatalf("prepareRename at %s %v = %v, %v", use.ArtifactPath, cursor, result, err)
		}
		raw, _ := json.Marshal(result)
		var got struct {
			Range struct{ Start lspPosition }
		}
		if err := json.Unmarshal(raw, &got); err != nil {
			t.Fatal(err)
		}
		if got.Range.Start.Line != use.Range.Start.Line-1 || got.Range.Start.Character != use.Range.Start.Column-1 {
			t.Fatalf("%s: the cursor is at %v, the answered range is %s", use.Subject.ID, cursor, raw)
		}
		return
	}
	t.Fatal("the reference Workspace has no file that declares and uses one subject")
}

// TestPrepareRenameAnswersNullOutsideARecognisedSubject checks the protocol's
// null: a rename is not valid where nothing recognised sits.
func TestPrepareRenameAnswersNullOutsideARecognisedSubject(t *testing.T) {
	s := &server{workspace: workspaceRoot(t), docs: map[string]*document{}}
	params := mustJSON(t, map[string]any{
		"textDocument": map[string]any{"uri": renameTargetURI(t)},
		// Line 0 is `namespace sales`, which is not a subject occurrence.
		"position": map[string]any{"line": 0, "character": 4},
	})
	result, err := s.prepareRename(params)
	if err != nil {
		t.Fatalf("prepareRename: %v", err)
	}
	if result != nil {
		t.Fatalf("prepareRename answered %v, want null", result)
	}
}

// TestRenameAnswersAPlanNotAWorkspaceEdit checks the core promise: the answer
// is a plan the caller can read, and it is never a WorkspaceEdit for the
// editor to apply.
func TestRenameAnswersAPlanNotAWorkspaceEdit(t *testing.T) {
	s := &server{workspace: workspaceRoot(t), docs: map[string]*document{}}
	params := mustJSON(t, map[string]any{
		"textDocument": map[string]any{"uri": renameTargetURI(t)},
		"position":     map[string]any{"line": 21, "character": 14},
		"newName":      "lineNo",
	})
	result, err := s.rename(params)
	if err != nil {
		t.Fatalf("rename: %v", err)
	}
	// A WorkspaceEdit would be applied by the editor. This adapter must not
	// produce one, because applying a rename is the acceptance the plan says
	// is still needed. The check is on the serialized answer, so the shape is
	// what reaches the editor rather than what the struct happens to hold.
	encoded, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(encoded, &decoded); err != nil {
		t.Fatal(err)
	}
	if _, isEdit := decoded["changes"]; isEdit {
		t.Fatal("the rename answered with WorkspaceEdit.changes; the adapter must not apply a rename")
	}
	if _, isEdit := decoded["documentChanges"]; isEdit {
		t.Fatal("the rename answered with WorkspaceEdit.documentChanges; the adapter must not apply a rename")
	}
	plan, ok := result.(renamePlanResult)
	if !ok {
		t.Fatalf("the rename answered %T, want a plan", result)
	}
	if plan.Subject.ID != "sales.order_line.line_number" {
		t.Fatalf("the plan is about %s", plan.Subject.ID)
	}
	if plan.Declared != renameTargetText {
		t.Fatalf("the declared spelling is %q", plan.Declared)
	}
	if len(plan.Occurrences) < 2 {
		t.Fatalf("the plan has %d occurrences, want more than one", len(plan.Occurrences))
	}
	if len(plan.Limits) == 0 {
		t.Fatal("the plan carries no authority limits")
	}
}

// TestRenameReportsUncoveredPlacesOnTheReferenceWorkspace checks the plan says
// it is partial when the reference Workspace has places the Source Index does
// not list. The reference Workspace writes the attribute in a persistence
// mapping the index does not model as a subject reference.
func TestRenameReportsUncoveredPlacesOnTheReferenceWorkspace(t *testing.T) {
	s := &server{workspace: workspaceRoot(t), docs: map[string]*document{}}
	params := mustJSON(t, map[string]any{
		"textDocument": map[string]any{"uri": renameTargetURI(t)},
		"position":     map[string]any{"line": 21, "character": 14},
		"newName":      "lineNo",
	})
	result, err := s.rename(params)
	if err != nil {
		t.Fatalf("rename: %v", err)
	}
	plan := result.(renamePlanResult)
	if plan.Complete {
		t.Fatalf("the plan claims to be complete, but the reference Workspace has uncovered places")
	}
	if len(plan.Uncovered) == 0 {
		t.Fatal("the plan does not name the places the Source Index does not list")
	}
	for _, occurrence := range plan.Occurrences {
		for _, missing := range plan.Uncovered {
			if occurrence.URI == missing.URI &&
				occurrence.Range.Start.Line == missing.Range.Start.Line &&
				occurrence.Range.Start.Character == missing.Range.Start.Character {
				t.Fatalf("the place %s:%d is both covered and uncovered",
					missing.URI, missing.Range.Start.Line)
			}
		}
	}
}

// TestRenameRefusesAnInvalidNewName checks the protocol's error: a name that
// cannot be an identifier is an error, not an empty plan.
func TestRenameRefusesAnInvalidNewName(t *testing.T) {
	s := &server{workspace: workspaceRoot(t), docs: map[string]*document{}}
	for _, name := range []string{"", "   ", "line No", "lineNo!"} {
		params := mustJSON(t, map[string]any{
			"textDocument": map[string]any{"uri": renameTargetURI(t)},
			"position":     map[string]any{"line": 21, "character": 14},
			"newName":      name,
		})
		if _, err := s.rename(params); err == nil {
			t.Fatalf("the new identifier %q was accepted", name)
		}
	}
}

// TestRenamePlanCarriesTheLimitsAsJSON checks the limits survive a round trip
// through JSON, so a consumer that forwards the answer cannot drop them.
func TestRenamePlanCarriesTheLimitsAsJSON(t *testing.T) {
	s := &server{workspace: workspaceRoot(t), docs: map[string]*document{}}
	params := mustJSON(t, map[string]any{
		"textDocument": map[string]any{"uri": renameTargetURI(t)},
		"position":     map[string]any{"line": 21, "character": 14},
		"newName":      "lineNo",
	})
	result, err := s.rename(params)
	if err != nil {
		t.Fatalf("rename: %v", err)
	}
	encoded, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	var decoded struct {
		Limits []string `json:"authorityLimits"`
	}
	if err := json.Unmarshal(encoded, &decoded); err != nil {
		t.Fatal(err)
	}
	if len(decoded.Limits) == 0 {
		t.Fatal("the limits did not survive the JSON round trip")
	}
}
