package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The run-plan usage test: a run plan names a declared capability (its
// `operation <id>`), an attribute (its `key <id>`) and data (its `output <id>`),
// and the Source Index carries each token as a RoleUsage reference of the
// declared subject. The member keyword decides the declared kind, the same way
// internal/validation/runplan.go resolves it, so a cursor on the run plan's
// token reaches the same subject as a cursor on the declaration.
//
// The fixture follows the shipped example's shape
// (examples/legacy-java-adoption/tei/semantic/legacy/order.tei).
const runPlanSource = `namespace legacy

data Order {
    attribute quantity type std.integer
}

validation legacy.order.quantity_positive positive {
    attribute legacy.order.quantity
}

capability legacy.check.quantity_positive {
    input order legacy.order
    output legacy.order
    effect create legacy.order
}

run-plan legacy.check.plan {
    operation legacy.check.quantity_positive
    key legacy.order.quantity
    resume none
}
`

func runPlanWorkspace(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	semantic := filepath.Join(root, "semantic", "legacy")
	if err := os.MkdirAll(semantic, 0o755); err != nil {
		t.Fatalf("mkdir the semantic dir: %v", err)
	}
	manifest := "workspace: run-plan-usage\nformatVersion: 1\nsources:\n  - semantic\n"
	if err := os.WriteFile(filepath.Join(root, "tei.workspace.yaml"), []byte(manifest), 0o644); err != nil {
		t.Fatalf("write the manifest: %v", err)
	}
	if err := os.WriteFile(filepath.Join(semantic, "order.tei"), []byte(runPlanSource), 0o644); err != nil {
		t.Fatalf("write the source: %v", err)
	}
	return root
}

// runPlanTarget finds the 0-based line and character column of the nth token
// occurrence on a line that starts with linePrefix, so the tests do not pin
// hand-counted positions. The nth matters when two members spell the same
// line prefix (the capability's own output and the run plan's output).
func runPlanTarget(t *testing.T, source, linePrefix, token string, nth int) (foundLine, character int) {
	t.Helper()
	line := 0
	seen := 0
	for _, text := range strings.SplitAfter(source, "\n") {
		if strings.HasPrefix(text, linePrefix) {
			idx := strings.Index(text, token)
			if idx < 0 {
				t.Fatalf("line %q lost its token %q", linePrefix, token)
			}
			if seen == nth {
				return line, idx
			}
			seen++
		}
		line++
	}
	t.Fatalf("the fixture lost the line %q (nth=%d)", linePrefix, nth)
	return 0, 0
}

// Back-reference: from the capability's declaration, textDocument/references
// lists the run plan's `operation` token as a usage. Before the usage indexing
// the answer held the declaration (and the validation body's references, if
// any) but not the run plan's.
func TestReferencesFromTheCapabilityIncludeTheRunPlan(t *testing.T) {
	root := runPlanWorkspace(t)
	rel := "semantic/legacy/order.tei"
	uri := fileURI(filepath.Join(root, filepath.FromSlash(rel)))
	s := &server{workspace: root, docs: map[string]*document{}}

	line, character := runPlanTarget(t, runPlanSource, "capability legacy.check.quantity_positive", "legacy.check.quantity_positive", 0)
	params := mustJSON(t, map[string]any{
		"textDocument": map[string]any{"uri": uri},
		"position":     map[string]any{"line": line, "character": character + 10},
		"context":      map[string]any{"includeDeclaration": true},
	})
	locations, err := s.references(params)
	if err != nil {
		t.Fatalf("references: %v", err)
	}
	list, ok := locations.([]map[string]any)
	if !ok {
		t.Fatalf("references answered %T", locations)
	}
	// The declaration and the run plan's operation token. The validation body
	// names an attribute, not this capability, so nothing else lands here.
	if len(list) != 2 {
		t.Fatalf("references = %d locations, want the declaration and the run plan's usage: %+v",
			len(list), list)
	}
}

// The rename plan for the capability carries the run plan's operation token as
// an occurrence with role usage, and its range selects the identifier in the
// source bytes. Starting the rename from the run plan's token reaches the same
// plan as starting from the declaration.
func TestRenamePlanForTheCapabilityIncludesTheRunPlan(t *testing.T) {
	root := runPlanWorkspace(t)
	rel := "semantic/legacy/order.tei"
	uri := fileURI(filepath.Join(root, filepath.FromSlash(rel)))
	s := &server{workspace: root, docs: map[string]*document{}}

	line, character := runPlanTarget(t, runPlanSource, "    operation legacy.check.quantity_positive", "legacy.check.quantity_positive", 0)
	params := mustJSON(t, map[string]any{
		"textDocument": map[string]any{"uri": uri},
		"position":     map[string]any{"line": line, "character": character + 5},
		"newName":      "legacy.check.quantity_positive_v2",
	})
	result, err := s.rename(params)
	if err != nil {
		t.Fatalf("rename from the run plan's token: %v", err)
	}
	shaped, ok := result.(renamePlanResult)
	if !ok {
		t.Fatalf("rename answered %T", result)
	}
	if shaped.Subject.ID != "legacy.check.quantity_positive" {
		t.Fatalf("subject = %v, want legacy.check.quantity_positive", shaped.Subject.ID)
	}
	if len(shaped.Occurrences) != 2 {
		t.Fatalf("occurrences = %d, want the declaration and the run plan's usage: %+v",
			len(shaped.Occurrences), shaped.Occurrences)
	}
	for _, occurrence := range shaped.Occurrences {
		if occurrence.Role != "usage" {
			continue
		}
		if occurrence.Text != "legacy.check.quantity_positive" {
			t.Fatalf("usage text = %q, want the identifier", occurrence.Text)
		}
		// The usage's range selects the identifier in the source bytes: plan
		// bytes and view bytes are one.
		gotStart, ok := s.byteOffsetAtPosition([]byte(runPlanSource), occurrence.Range.Start.Line, occurrence.Range.Start.Character)
		if !ok {
			t.Fatalf("occurrence start does not decode")
		}
		gotEnd, ok := s.byteOffsetAtPosition([]byte(runPlanSource), occurrence.Range.End.Line, occurrence.Range.End.Character)
		if !ok {
			t.Fatalf("occurrence end does not decode")
		}
		if got := string([]byte(runPlanSource)[gotStart:gotEnd]); got != "legacy.check.quantity_positive" {
			t.Fatalf("the occurrence range selects %q, want the identifier", got)
		}
	}
}

// The run plan's key attribute indexes as a usage of the attribute: a cursor
// on the `key <id>` token reaches the attribute subject, and the attribute's
// rename plan carries the run plan's token.
func TestRenamePlanForTheKeyAttributeIncludesTheRunPlan(t *testing.T) {
	root := runPlanWorkspace(t)
	rel := "semantic/legacy/order.tei"
	uri := fileURI(filepath.Join(root, filepath.FromSlash(rel)))
	s := &server{workspace: root, docs: map[string]*document{}}

	line, character := runPlanTarget(t, runPlanSource, "    key legacy.order.quantity", "legacy.order.quantity", 0)
	params := mustJSON(t, map[string]any{
		"textDocument": map[string]any{"uri": uri},
		"position":     map[string]any{"line": line, "character": character + 5},
		"newName":      "legacy.order.ordered_quantity",
	})
	result, err := s.rename(params)
	if err != nil {
		t.Fatalf("rename from the run plan's key token: %v", err)
	}
	shaped, ok := result.(renamePlanResult)
	if !ok {
		t.Fatalf("rename answered %T", result)
	}
	if shaped.Subject.ID != "legacy.order.quantity" {
		t.Fatalf("subject = %v, want legacy.order.quantity", shaped.Subject.ID)
	}
	if len(shaped.Occurrences) != 3 {
		t.Fatalf("occurrences = %d, want the declaration, the validation's usage and the run plan's usage: %+v",
			len(shaped.Occurrences), shaped.Occurrences)
	}
}

// The run plan's output names data: a cursor on the `output <id>` token reaches
// the data subject, and the data's rename plan carries the run plan's token.
// The run plan here declares no output, so the fixture grows one.
func TestRenamePlanForTheOutputDataIncludesTheRunPlan(t *testing.T) {
	source := strings.Replace(runPlanSource,
		"    resume none",
		"    output legacy.order\n    resume none", 1)
	root := runPlanWorkspace(t)
	rel := "semantic/legacy/order.tei"
	// Overwrite the source with the output-carrying variant.
	if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(rel)), []byte(source), 0o644); err != nil {
		t.Fatalf("write the source: %v", err)
	}
	uri := fileURI(filepath.Join(root, filepath.FromSlash(rel)))
	s := &server{workspace: root, docs: map[string]*document{}}

	// The run plan's own output line is the second one spelled this way (the
	// capability's output comes first), so the target is the nth=1 match.
	line, character := runPlanTarget(t, source, "    output legacy.order", "legacy.order", 1)
	params := mustJSON(t, map[string]any{
		"textDocument": map[string]any{"uri": uri},
		"position":     map[string]any{"line": line, "character": character + 5},
		"newName":      "legacy.order.moved",
	})
	result, err := s.rename(params)
	if err != nil {
		t.Fatalf("rename from the run plan's output token: %v", err)
	}
	shaped, ok := result.(renamePlanResult)
	if !ok {
		t.Fatalf("rename answered %T", result)
	}
	if shaped.Subject.ID != "legacy.order" {
		t.Fatalf("subject = %v, want legacy.order", shaped.Subject.ID)
	}
	// The data is named by the run plan's output; the plan carries that usage.
	var runPlanUsages int
	for _, occurrence := range shaped.Occurrences {
		if occurrence.Role != "usage" {
			continue
		}
		gotStart, ok := s.byteOffsetAtPosition([]byte(source), occurrence.Range.Start.Line, occurrence.Range.Start.Character)
		if !ok {
			t.Fatalf("occurrence start does not decode")
		}
		gotEnd, ok := s.byteOffsetAtPosition([]byte(source), occurrence.Range.End.Line, occurrence.Range.End.Character)
		if !ok {
			t.Fatalf("occurrence end does not decode")
		}
		if got := string([]byte(source)[gotStart:gotEnd]); got == "legacy.order" {
			runPlanUsages++
		}
	}
	if runPlanUsages == 0 {
		t.Fatalf("the data's rename plan carries no run-plan usage: %+v", shaped.Occurrences)
	}
}
