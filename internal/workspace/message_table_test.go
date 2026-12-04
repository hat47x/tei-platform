package workspace

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/syntax"
)

// messageTableDocument is the one message document the tests write. It carries
// a design-owned table and a table that delegates the Japanese text.
const messageTableDocument = "# メッセージ\n\n" +
	"<!-- tei: messages sales.design_messages -->\n" +
	"| id | kind | text@ja | text@en |\n" +
	"| --- | --- | --- | --- |\n" +
	"| sales.out_of_stock | rejected | 在庫が{shortage}個足りません | {shortage} item(s) short |\n" +
	"\n" +
	"<!-- tei: messages sales.oper_messages editable=text@ja refresh=1m -->\n" +
	"| id | kind | text@ja | text@en |\n" +
	"| --- | --- | --- | --- |\n" +
	"| sales.conflict | conflict | 他の人が先に更新しました | Someone else updated this first |\n"

// messageTableWorkspace writes a Workspace with the message document.
func messageTableWorkspace(t *testing.T, document string) string {
	t.Helper()
	root := t.TempDir()
	files := map[string]string{
		"tei.workspace.yaml": "workspace: message_table\nformatVersion: 1\nsources:\n  - semantic\nlanguages:\n  - tei.authoring/v1\n",
	}
	if document != "" {
		files["semantic/sales/messages.tei.md"] = document
	}
	for name, content := range files {
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

// A message table is read beside the World, and the delegation each mark states
// is kept.
func TestMessageTablesAreReadBesideTheWorld(t *testing.T) {
	loaded, err := Load(messageTableWorkspace(t, messageTableDocument))
	if err != nil {
		t.Fatal(err)
	}
	if len(loaded.MessageTables) != 2 {
		t.Fatalf("tables=%d, want 2: %+v", len(loaded.MessageTables), loaded.MessageTables)
	}
	bySheet := map[string]MessageTable{}
	for _, table := range loaded.MessageTables {
		bySheet[string(table.Sheet)] = table
	}

	design, ok := bySheet["sales.design_messages"]
	if !ok {
		t.Fatalf("sales.design_messages is missing: %+v", loaded.MessageTables)
	}
	if design.Delegated {
		t.Fatal("a design-owned message table reports a delegated column")
	}
	if design.Refresh != "" {
		t.Fatalf("design refresh=%q, want none", design.Refresh)
	}
	if len(design.Messages) != 1 {
		t.Fatalf("design messages=%d, want 1", len(design.Messages))
	}
	if string(design.Messages[0].ID) != "sales.out_of_stock" || design.Messages[0].Kind != "rejected" {
		t.Fatalf("message=%+v", design.Messages[0])
	}
	if design.Messages[0].Texts["ja"] != "在庫が{shortage}個足りません" {
		t.Fatalf("ja text=%q", design.Messages[0].Texts["ja"])
	}

	oper, ok := bySheet["sales.oper_messages"]
	if !ok {
		t.Fatalf("sales.oper_messages is missing")
	}
	if !oper.Delegated || oper.Refresh != "1m" {
		t.Fatalf("oper delegated=%v refresh=%q", oper.Delegated, oper.Refresh)
	}
	editable := map[string]bool{}
	for _, language := range oper.Languages {
		editable[language.Tag] = language.Editable
	}
	if !editable["ja"] {
		t.Error("text@ja is not editable")
	}
	if editable["en"] {
		t.Error("text@en is editable, but the mark delegated only text@ja")
	}
	if oper.Messages[0].Texts["en"] != "Someone else updated this first" {
		t.Fatalf("en text=%q", oper.Messages[0].Texts["en"])
	}
}

// A message table is not a World definition: its texts do not appear in the
// semantic model.
func TestMessageTablesDoNotEnterTheWorld(t *testing.T) {
	withMessages, err := Load(messageTableWorkspace(t, messageTableDocument))
	if err != nil {
		t.Fatal(err)
	}
	without, err := Load(messageTableWorkspace(t, ""))
	if err != nil {
		t.Fatal(err)
	}
	if len(withMessages.World.Semantics) != len(without.World.Semantics) {
		t.Fatalf("namespaces=%d and %d", len(withMessages.World.Semantics), len(without.World.Semantics))
	}
	for i := range withMessages.World.Semantics {
		if len(withMessages.World.Semantics[i].Validations) != len(without.World.Semantics[i].Validations) {
			t.Fatalf("a message table contributed a validation: %+v", withMessages.World.Semantics[i].Validations)
		}
		if len(withMessages.World.Semantics[i].Data) != len(without.World.Semantics[i].Data) {
			t.Fatalf("a message table contributed Data: %+v", withMessages.World.Semantics[i].Data)
		}
	}
}

// A malformed placeholder stops the Load where it is written, rather than being
// kept and failing at display time.
func TestMessageTableStopsTheLoadOnABadPlaceholder(t *testing.T) {
	broken := strings.Replace(messageTableDocument, "在庫が{shortage}個足りません", "在庫が{shortage個足りません", 1)
	_, err := Load(messageTableWorkspace(t, broken))
	if err == nil {
		t.Fatal("a malformed placeholder was loaded")
	}
	if !strings.Contains(err.Error(), "placeholder") {
		t.Fatalf("error=%q, want it to name the placeholder", err)
	}
}

// A delegated text that drops a placeholder stops the Load: the value the
// placeholder carried would become unreportable.
func TestMessageTableStopsTheLoadWhenDelegationDropsAPlaceholder(t *testing.T) {
	// The English column drops {shortage} and is not the delegated one, but the
	// placeholder contract is one design decision across languages, so the
	// Load refuses it wherever the mismatch is.
	broken := strings.Replace(messageTableDocument,
		"| sales.out_of_stock | rejected | 在庫が{shortage}個足りません | {shortage} item(s) short |",
		"| sales.out_of_stock | rejected | 在庫が{shortage}個足りません | out of stock |", 1)
	_, err := Load(messageTableWorkspace(t, broken))
	if err == nil {
		t.Fatal("a language that drops a placeholder was loaded")
	}
	if !strings.Contains(err.Error(), "different placeholders") {
		t.Fatalf("error=%q", err)
	}
}

// A delegated table that states no refresh stops the Load: the runtime would
// have no stated read time for a value an operator can change.
func TestMessageTableStopsTheLoadWhenDelegationHasNoRefresh(t *testing.T) {
	broken := strings.Replace(messageTableDocument, " editable=text@ja refresh=1m", " editable=text@ja", 1)
	_, err := Load(messageTableWorkspace(t, broken))
	if err == nil {
		t.Fatal("a delegated table with no refresh was loaded")
	}
	if !strings.Contains(err.Error(), "must state refresh=") {
		t.Fatalf("error=%q", err)
	}
}

// The source-level declaration keeps the owner's languages in table order and
// reports which are delegated.
func TestMessageTableKeepsLanguageOrderAndDelegation(t *testing.T) {
	loaded, err := Load(messageTableWorkspace(t, messageTableDocument))
	if err != nil {
		t.Fatal(err)
	}
	for _, table := range loaded.MessageTables {
		if string(table.Sheet) != "sales.oper_messages" {
			continue
		}
		if len(table.Languages) != 2 {
			t.Fatalf("languages=%+v", table.Languages)
		}
		if table.Languages[0].Tag != "ja" || table.Languages[1].Tag != "en" {
			t.Fatalf("languages are not in table order: %+v", table.Languages)
		}
		if !table.Languages[0].Editable || table.Languages[1].Editable {
			t.Fatalf("delegation flags are wrong: %+v", table.Languages)
		}
		// The Refresh is the parser's type, not a string: a caller that acts on
		// it must handle the interval form as well.
		if table.Refresh != syntax.SettingRefresh("1m") {
			t.Fatalf("refresh=%q", table.Refresh)
		}
		return
	}
	t.Fatal("sales.oper_messages was not loaded")
}
