package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The effect-rule usage test: an effect rule names a declared capability (its
// trigger, via `on capability <id>`) and the Source Index carries that token as
// a RoleUsage reference of the capability. That makes the back-reference and
// the rename plan see the effect rule's token the same way they see a
// validation body's attribute reference — before this indexing, a cursor on
// the effect rule's token answered null and the plan missed the occurrence.
//
// The fixture follows the shipped example's shape (examples/first-integration)
// with one trigger capability and one effect rule, so the expectations are
// written from declarations a user reads.
const effectRuleSource = `namespace warehouse

data Pick {
    attribute pick_id type std.identifier
}

data Stock {
    attribute item_code type std.code
}

capability warehouse.pick.confirm {
    input pick warehouse.pick
    output warehouse.pick
    effect create warehouse.pick
}

capability warehouse.stock.consume {
    input item warehouse.stock
    output warehouse.stock
    effect update warehouse.stock
}

effect-rule warehouse.pick.moves_stock {
    on capability warehouse.pick.confirm
    stage after-commit
    effect update warehouse.stock
    via capability warehouse.stock.consume
    on-failure compensate
}
`

func effectRuleWorkspace(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	semantic := filepath.Join(root, "semantic", "warehouse")
	if err := os.MkdirAll(semantic, 0o755); err != nil {
		t.Fatalf("mkdir the semantic dir: %v", err)
	}
	manifest := "workspace: effect-rule-usage\nformatVersion: 1\nsources:\n  - semantic\n"
	if err := os.WriteFile(filepath.Join(root, "tei.workspace.yaml"), []byte(manifest), 0o644); err != nil {
		t.Fatalf("write the manifest: %v", err)
	}
	if err := os.WriteFile(filepath.Join(semantic, "pick.tei"), []byte(effectRuleSource), 0o644); err != nil {
		t.Fatalf("write the source: %v", err)
	}
	return root
}

// effectRuleTarget finds the 0-based line and the character column (in the
// server's encoding) of a token on the line that starts with linePrefix, so
// the tests do not pin hand-counted positions.
func effectRuleTarget(t *testing.T, source, linePrefix, token string) (foundLine, character int) {
	t.Helper()
	line := 0
	for _, text := range strings.SplitAfter(source, "\n") {
		if strings.HasPrefix(text, linePrefix) {
			idx := strings.Index(text, token)
			if idx < 0 {
				t.Fatalf("line %q lost its token %q", linePrefix, token)
			}
			return line, idx
		}
		line++
	}
	t.Fatalf("the fixture lost the line %q", linePrefix)
	return 0, 0
}

// Back-reference: from the capability's declaration, textDocument/references
// lists the effect rule's `on capability` token. Before the usage indexing the
// answer held the declaration alone.
func TestReferencesFromTheCapabilityIncludeTheEffectRule(t *testing.T) {
	root := effectRuleWorkspace(t)
	rel := "semantic/warehouse/pick.tei"
	uri := fileURI(filepath.Join(root, filepath.FromSlash(rel)))
	s := &server{workspace: root, docs: map[string]*document{}}

	line, character := effectRuleTarget(t, effectRuleSource, "capability warehouse.pick.confirm", "warehouse.pick.confirm")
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
	if len(list) != 2 {
		t.Fatalf("references = %d locations, want the declaration and the effect rule's usage: %+v",
			len(list), list)
	}
}

// The rename plan for the capability carries the effect rule's token as an
// occurrence with role usage, and its range selects the identifier in the
// source bytes. Starting the rename from the USAGE token reaches the same plan
// as starting from the declaration.
func TestRenamePlanForTheCapabilityIncludesTheEffectRule(t *testing.T) {
	root := effectRuleWorkspace(t)
	rel := "semantic/warehouse/pick.tei"
	uri := fileURI(filepath.Join(root, filepath.FromSlash(rel)))
	s := &server{workspace: root, docs: map[string]*document{}}

	// The cursor sits inside the effect rule's `on capability` token.
	line, character := effectRuleTarget(t, effectRuleSource, "    on capability warehouse.pick.confirm", "warehouse.pick.confirm")
	params := mustJSON(t, map[string]any{
		"textDocument": map[string]any{"uri": uri},
		"position":     map[string]any{"line": line, "character": character + 5},
		"newName":      "warehouse.pick.confirm_v2",
	})
	result, err := s.rename(params)
	if err != nil {
		t.Fatalf("rename from the effect rule's token: %v", err)
	}
	shaped, ok := result.(renamePlanResult)
	if !ok {
		t.Fatalf("rename answered %T", result)
	}
	if shaped.Subject.ID != "warehouse.pick.confirm" {
		t.Fatalf("subject = %v, want warehouse.pick.confirm", shaped.Subject.ID)
	}
	if len(shaped.Occurrences) != 2 {
		t.Fatalf("occurrences = %d, want the declaration and the effect rule's usage: %+v",
			len(shaped.Occurrences), shaped.Occurrences)
	}
	var usages int
	for _, occurrence := range shaped.Occurrences {
		if occurrence.Role != "usage" {
			continue
		}
		usages++
		if occurrence.Text != "warehouse.pick.confirm" {
			t.Fatalf("usage text = %q, want the identifier", occurrence.Text)
		}
		// The usage's range selects the identifier in the source bytes: plan
		// bytes and view bytes are one.
		gotStart, ok := s.byteOffsetAtPosition([]byte(effectRuleSource), occurrence.Range.Start.Line, occurrence.Range.Start.Character)
		if !ok {
			t.Fatalf("occurrence start does not decode")
		}
		gotEnd, ok := s.byteOffsetAtPosition([]byte(effectRuleSource), occurrence.Range.End.Line, occurrence.Range.End.Character)
		if !ok {
			t.Fatalf("occurrence end does not decode")
		}
		if got := string([]byte(effectRuleSource)[gotStart:gotEnd]); got != "warehouse.pick.confirm" {
			t.Fatalf("the occurrence range selects %q, want the identifier", got)
		}
	}
	if usages != 1 {
		t.Fatalf("usage occurrences = %d, want 1", usages)
	}
}
