package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The capability value-type usage test: a capability's input, output and
// effect name a value type the World declares (data or a type), and the Source
// Index carries each token as a RoleUsage reference of that subject. The
// member kind is resolved where the World is available — data first, then
// type, the order the validation uses (semanticValueTypeExists) — because the
// token's text cannot say which one it names (#7248, updated by this change).
//
// Before this indexing, renaming a data missed the capability tokens that
// consume it: the plan's occurrences held the effect rule's references but not
// the capability's own input/output/effect, and a back-reference from the data
// never showed the capability at all.
//
// The fixture follows the shipped example's shape
// (examples/first-integration/semantic/warehouse/pick.tei).
const capabilityTypeSource = `namespace warehouse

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

effect-rule warehouse.pick.moves_stock {
    on capability warehouse.pick.confirm
    stage after-commit
    effect update warehouse.stock
    via capability warehouse.stock.consume
    on-failure compensate
}

capability warehouse.stock.consume {
    input item warehouse.stock
    output warehouse.stock
    effect update warehouse.stock
}
`

func capabilityTypeWorkspace(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	semantic := filepath.Join(root, "semantic", "warehouse")
	if err := os.MkdirAll(semantic, 0o755); err != nil {
		t.Fatalf("mkdir the semantic dir: %v", err)
	}
	manifest := "workspace: capability-type-usage\nformatVersion: 1\nsources:\n  - semantic\n"
	if err := os.WriteFile(filepath.Join(root, "tei.workspace.yaml"), []byte(manifest), 0o644); err != nil {
		t.Fatalf("write the manifest: %v", err)
	}
	if err := os.WriteFile(filepath.Join(semantic, "pick.tei"), []byte(capabilityTypeSource), 0o644); err != nil {
		t.Fatalf("write the source: %v", err)
	}
	return root
}

// capabilityTypeTarget finds the nth 0-based line whose trimmed text starts
// with trimmedPrefix, and the character column of token on it, so the tests do
// not pin hand-counted positions.
func capabilityTypeTarget(t *testing.T, source, trimmedPrefix, token string, nth int) (foundLine, character int) {
	t.Helper()
	line := 0
	seen := 0
	for _, text := range strings.SplitAfter(source, "\n") {
		trimmed := strings.TrimSpace(text)
		if strings.HasPrefix(trimmed, trimmedPrefix) {
			idx := strings.Index(trimmed, token)
			if idx < 0 {
				t.Fatalf("line %q lost its token %q", trimmedPrefix, token)
			}
			if seen == nth {
				return line, idx + (len(text) - len(trimmed))
			}
			seen++
		}
		line++
	}
	t.Fatalf("the fixture lost the line %q (nth=%d)", trimmedPrefix, nth)
	return 0, 0
}

// Back-reference: from the data's declaration, textDocument/references lists
// the capability's input, output and effect tokens. The effect rule's data
// effect lands here too — it was indexed in #8177.
func TestReferencesFromTheDataIncludeTheCapabilityTokens(t *testing.T) {
	root := capabilityTypeWorkspace(t)
	rel := "semantic/warehouse/pick.tei"
	uri := fileURI(filepath.Join(root, filepath.FromSlash(rel)))
	s := &server{workspace: root, docs: map[string]*document{}}

	line, character := capabilityTypeTarget(t, capabilityTypeSource, "data Pick", "Pick", 0)
	params := mustJSON(t, map[string]any{
		"textDocument": map[string]any{"uri": uri},
		"position":     map[string]any{"line": line, "character": character + 2},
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
	// The data's declaration, the capability's input, output and effect
	// tokens: four places the identifier is written in this fixture.
	if len(list) != 4 {
		t.Fatalf("references = %d locations, want the declaration and the capability's three tokens: %+v",
			len(list), list)
	}
}

// The rename plan for the data carries the capability's input, output and
// effect tokens as occurrences with role usage, and every usage range selects
// the identifier in the source bytes.
func TestRenamePlanForTheDataIncludesTheCapabilityTokens(t *testing.T) {
	root := capabilityTypeWorkspace(t)
	rel := "semantic/warehouse/pick.tei"
	uri := fileURI(filepath.Join(root, filepath.FromSlash(rel)))
	s := &server{workspace: root, docs: map[string]*document{}}

	line, character := capabilityTypeTarget(t, capabilityTypeSource, "data Pick", "Pick", 0)
	params := mustJSON(t, map[string]any{
		"textDocument": map[string]any{"uri": uri},
		"position":     map[string]any{"line": line, "character": character + 2},
		"newName":      "warehouse.picked",
	})
	result, err := s.rename(params)
	if err != nil {
		t.Fatalf("rename from the data's declaration: %v", err)
	}
	shaped, ok := result.(renamePlanResult)
	if !ok {
		t.Fatalf("rename answered %T", result)
	}
	if shaped.Subject.ID != "warehouse.pick" {
		t.Fatalf("subject = %v, want warehouse.pick", shaped.Subject.ID)
	}
	if len(shaped.Occurrences) != 4 {
		t.Fatalf("occurrences = %d, want the declaration and the capability's three tokens: %+v",
			len(shaped.Occurrences), shaped.Occurrences)
	}
	for _, occurrence := range shaped.Occurrences {
		if occurrence.Role != "usage" {
			continue
		}
		if occurrence.Text != "warehouse.pick" {
			t.Fatalf("usage text = %q, want the identifier", occurrence.Text)
		}
		gotStart, ok := s.byteOffsetAtPosition([]byte(capabilityTypeSource), occurrence.Range.Start.Line, occurrence.Range.Start.Character)
		if !ok {
			t.Fatalf("occurrence start does not decode")
		}
		gotEnd, ok := s.byteOffsetAtPosition([]byte(capabilityTypeSource), occurrence.Range.End.Line, occurrence.Range.End.Character)
		if !ok {
			t.Fatalf("occurrence end does not decode")
		}
		if got := string([]byte(capabilityTypeSource)[gotStart:gotEnd]); got != "warehouse.pick" {
			t.Fatalf("the occurrence range selects %q, want the identifier", got)
		}
	}
}

// A cursor on the capability's input token reaches the data subject: the
// resolution ran against the World, so starting the rename from the
// capability's own token answers about the data it names, not about the
// capability.
func TestRenameFromTheCapabilityTokenReachesTheData(t *testing.T) {
	root := capabilityTypeWorkspace(t)
	rel := "semantic/warehouse/pick.tei"
	uri := fileURI(filepath.Join(root, filepath.FromSlash(rel)))
	s := &server{workspace: root, docs: map[string]*document{}}

	// The capability's input line: `input pick warehouse.pick`.
	line, character := capabilityTypeTarget(t, capabilityTypeSource, "input pick warehouse.pick", "warehouse.pick", 0)
	params := mustJSON(t, map[string]any{
		"textDocument": map[string]any{"uri": uri},
		"position":     map[string]any{"line": line, "character": character + 5},
		"newName":      "warehouse.picked",
	})
	result, err := s.rename(params)
	if err != nil {
		t.Fatalf("rename from the capability's input token: %v", err)
	}
	shaped, ok := result.(renamePlanResult)
	if !ok {
		t.Fatalf("rename answered %T", result)
	}
	if shaped.Subject.ID != "warehouse.pick" {
		t.Fatalf("subject = %v, want the data the token names", shaped.Subject.ID)
	}
	if shaped.Subject.Kind != "semantic-data" {
		t.Fatalf("subject kind = %v, want semantic-data", shaped.Subject.Kind)
	}
	if len(shaped.Occurrences) != 4 {
		t.Fatalf("occurrences = %d, want the same plan the declaration cursor answers: %+v",
			len(shaped.Occurrences), shaped.Occurrences)
	}
}
