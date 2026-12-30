package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"tei/internal/operations"
	"tei/internal/workspace"
)

// displayAndBusinessSources is one Workspace that holds the display texts, a
// tax value, a connection item and a tax rule side by side.
var displayAndBusinessSources = map[string]string{
	"tei.workspace.yaml": "workspace: display_business\nformatVersion: 1\nsources:\n  - semantic\nlanguages:\n  - tei.authoring/v1\n",
	"semantic/messages.tei.md": "<!-- tei: messages shop.messages -->\n" +
		"| id | kind | text@ja | text@en |\n" +
		"| --- | --- | --- | --- |\n" +
		"| shop.over_limit | rejected | 合計{amount}円は上限を超えています | The total of JPY {amount} is over the limit |\n",
	"semantic/settings.tei.md": "<!-- tei: settings shop.tax_rate -->\n" +
		"| setting | type | required | initial |\n" +
		"| --- | --- | --- | --- |\n" +
		"| standard | std.decimal | yes | 0.10 |\n" +
		"\n" +
		"<!-- tei: settings shop.connection owner=environment refresh=restart -->\n" +
		"| setting | type | required | initial | secret |\n" +
		"| --- | --- | --- | --- | --- |\n" +
		"| tax.endpoint | std.text | yes | | no |\n",
	"semantic/tax.tei.md": "```tei\nnamespace shop\n\noperator shop.tax_class:\n  takes jurisdiction: text\n```\n" +
		"\n" +
		"<!-- tei: decision of shop.tax_class unique answers text -->\n" +
		"| jurisdiction | answer |\n" +
		"| --- | --- |\n" +
		"| \"A\" | \"standard\" |\n" +
		"| \"B\" | \"reduced\" |\n",
}

// observeDisplayAndBusiness writes the sources with one replacement and returns
// what each read-only projection states.
func observeDisplayAndBusiness(t *testing.T, file, old, replacement string) map[string]string {
	t.Helper()
	root := t.TempDir()
	for name, content := range displayAndBusinessSources {
		if name == file {
			if strings.Count(content, old) != 1 {
				t.Fatalf("%q occurs %d times in %s, want 1", old, strings.Count(content, old), file)
			}
			content = strings.Replace(content, old, replacement, 1)
		}
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	world, err := json.Marshal(loaded.World)
	if err != nil {
		t.Fatal(err)
	}
	validated, err := operations.ValidateWorkspace(root)
	if err != nil {
		t.Fatal(err)
	}
	var findings strings.Builder
	for _, finding := range validated.Diagnostics {
		fmt.Fprintln(&findings, finding.Diagnostic.Severity, finding.Diagnostic.Code, finding.Diagnostic.Message)
	}
	var messages, settings, decisions, decision bytes.Buffer
	if code, err := messagesJSON(&messages, root, "", 0); code != 0 || err != nil {
		t.Fatalf("messages: exit=%d err=%v", code, err)
	}
	if code, err := settingsSheetsJSON(&settings, root, "", 0); code != 0 || err != nil {
		t.Fatalf("settings-sheets: exit=%d err=%v", code, err)
	}
	if err := runDecisionsCommand(root, "", "json", &decisions); err != nil {
		t.Fatalf("decisions: %v", err)
	}
	if err := runDecideCommand(root, "shop.tax_class", "jurisdiction=B", nil, "text", &decision); err != nil {
		t.Fatalf("decide: %v", err)
	}
	return map[string]string{
		"messages": messages.String(), "settings-sheets": settings.String(),
		"decisions": decisions.String(), "decide": decision.String(), "world": string(world), "validate": findings.String(),
	}
}

// Each kind of change moves its own projections and no other, so a reviewer can
// tell a display change from a business one (#5856). The rows also pin limits:
// a currency name rewritten inside a text moves only the messages, validate
// says the same for every row, one decide input misses a changed row it does not match, and
// no row moves the World, so an unchanged World is not evidence that a tax rule
// is unchanged.
func TestDisplayAndBusinessChangesMoveDifferentProjections(t *testing.T) {
	before := observeDisplayAndBusiness(t, "", "", "")
	for _, change := range []struct{ name, file, old, replacement, moves string }{
		{"display text", "semantic/messages.tei.md", "is over the limit", "exceeds the limit", "messages"},
		{"display language missing", "semantic/messages.tei.md", "The total of JPY {amount} is over the limit", "", "messages"},
		{"currency name inside a text", "semantic/messages.tei.md", "JPY {amount}", "USD {amount}", "messages"},
		{"tax value", "semantic/settings.tei.md", "0.10", "0.08", "settings-sheets"},
		{"connection item", "semantic/settings.tei.md", "tax.endpoint", "tax.endpoint_v2", "settings-sheets"},
		{"tax rule", "semantic/tax.tei.md", "\"reduced\"", "\"standard\"", "decisions decide"},
		{"tax rule for another input", "semantic/tax.tei.md", "\"A\" | \"standard\"", "\"A\" | \"reduced\"", "decisions"},
	} {
		t.Run(change.name, func(t *testing.T) {
			after := observeDisplayAndBusiness(t, change.file, change.old, change.replacement)
			for projection := range before {
				if moved := before[projection] != after[projection]; moved != slices.Contains(strings.Fields(change.moves), projection) {
					t.Errorf("%s moved=%v, want only %s to move", projection, moved, change.moves)
				}
			}
		})
	}
}
