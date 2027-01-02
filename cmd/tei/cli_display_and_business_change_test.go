package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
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

// Each kind of change replaces one value in its own projections and leaves
// every other byte of every projection alone, so a reviewer can tell a display
// change from a business one (#5856). The rows also pin limits: a currency name
// rewritten inside a text moves only the messages, validate says the same for
// every row, one decide input misses a changed row it does not match, and no
// row moves the World, so an unchanged World is not evidence that a tax rule is
// unchanged.
func TestDisplayAndBusinessChangesMoveDifferentProjections(t *testing.T) {
	// moves gives, for each projection that moves, the value it states before
	// and the value it must state after.
	type moves map[string][2]string
	before := observeDisplayAndBusiness(t, "", "", "")
	for _, change := range []struct {
		name, file, old, replacement string
		moves                        moves
	}{
		{"display text", "semantic/messages.tei.md", "is over the limit", "exceeds the limit", moves{
			"messages": {`"en": "The total of JPY {amount} is over the limit"`, `"en": "The total of JPY {amount} exceeds the limit"`}}},
		{"display language missing", "semantic/messages.tei.md", "The total of JPY {amount} is over the limit", "", moves{
			"messages": {`"en": "The total of JPY {amount} is over the limit",` + "\n              ", ""}}},
		{"currency name inside a text", "semantic/messages.tei.md", "JPY {amount}", "USD {amount}", moves{
			"messages": {`"en": "The total of JPY {amount} is over the limit"`, `"en": "The total of USD {amount} is over the limit"`}}},
		{"tax value", "semantic/settings.tei.md", "0.10", "0.08", moves{
			"settings-sheets": {`"initial": "0.10"`, `"initial": "0.08"`}}},
		{"connection item", "semantic/settings.tei.md", "tax.endpoint", "tax.endpoint_v2", moves{
			"settings-sheets": {`"name": "tax.endpoint"`, `"name": "tax.endpoint_v2"`}}},
		{"tax rule", "semantic/tax.tei.md", `"reduced"`, `"standard"`, moves{
			"decisions": {`"answer": "\"reduced\""`, `"answer": "\"standard\""`},
			"decide":    {`answer "reduced"`, `answer "standard"`}}},
		{"tax rule for another input", "semantic/tax.tei.md", `"A" | "standard"`, `"A" | "reduced"`, moves{
			"decisions": {`"answer": "\"standard\""`, `"answer": "\"reduced\""`}}},
	} {
		t.Run(change.name, func(t *testing.T) {
			after := observeDisplayAndBusiness(t, change.file, change.old, change.replacement)
			for projection, want := range before {
				if value, ok := change.moves[projection]; ok {
					if strings.Count(want, value[0]) != 1 {
						t.Fatalf("%s states %s %d times before the change, want 1", projection, value[0], strings.Count(want, value[0]))
					}
					want = strings.Replace(want, value[0], value[1], 1)
				}
				if after[projection] != want {
					t.Errorf("%s after the change:\n%s\nwant:\n%s", projection, after[projection], want)
				}
			}
		})
	}
}
