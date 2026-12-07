package workspace_test

import (
	"os"
	"path/filepath"
	"testing"

	"tei/internal/workspace"
)

// writeFileForProjectionTest writes one file under root, creating directories.
// The other helpers with this shape live in internal test files with build
// tags, so this one stands alone.
func writeFileForProjectionTest(t *testing.T, root, slashPath, body string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(slashPath))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// A loaded Workspace's message tables project into the leaf shape the resolver
// declares: the sheet, the language columns with their delegation, and the
// messages with their texts. The file path and the source ranges are dropped,
// because a display does not need where a text came from.
func TestProjectMessageTablesCarriesTheDisplayShape(t *testing.T) {
	root := t.TempDir()
	writeFileForProjectionTest(t, root, "tei.workspace.yaml",
		"workspace: projection_test\nformatVersion: 1\nsources:\n  - semantic\nlanguages:\n  - tei.authoring/v1\n")
	writeFileForProjectionTest(t, root, "semantic/sales/messages.tei.md",
		"# メッセージ\n\n"+
			"<!-- tei: messages sales.messages editable=text@ja refresh=1h -->\n"+
			"| id | kind | text@ja | text@en |\n"+
			"| --- | --- | --- | --- |\n"+
			"| sales.out_of_stock | rejected | 在庫が{shortage}個足りません | {shortage} item(s) short |\n")
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatalf("the Workspace did not load: %v", err)
	}
	tables := loaded.ProjectMessageTables()
	if len(tables) != 1 {
		t.Fatalf("tables=%d, want 1", len(tables))
	}
	projected := tables[0]
	if projected.Sheet != "sales.messages" {
		t.Fatalf("sheet=%q", projected.Sheet)
	}
	if len(projected.Languages) != 2 {
		t.Fatalf("languages=%d, want 2", len(projected.Languages))
	}
	if !projected.Languages[0].Editable || projected.Languages[0].Tag != "ja" {
		t.Fatalf("ja column=%+v, want delegated", projected.Languages[0])
	}
	if projected.Languages[1].Editable {
		t.Fatal("the en column is not delegated")
	}
	if len(projected.Messages) != 1 {
		t.Fatalf("messages=%d, want 1", len(projected.Messages))
	}
	message := projected.Messages[0]
	if message.ID != "sales.out_of_stock" || message.Kind != "rejected" {
		t.Fatalf("message=%+v", message)
	}
	if message.Texts["ja"] != "在庫が{shortage}個足りません" {
		t.Fatalf("ja text=%q", message.Texts["ja"])
	}
	if message.Texts["en"] != "{shortage} item(s) short" {
		t.Fatalf("en text=%q", message.Texts["en"])
	}
	// An empty Workspace projects to no tables, not to one empty table: "no
	// message table" stays distinguishable from "a table with nothing in it".
	empty := t.TempDir()
	writeFileForProjectionTest(t, empty, "tei.workspace.yaml",
		"workspace: empty_projection\nformatVersion: 1\nsources:\n  - semantic\nlanguages:\n  - tei.authoring/v1\n")
	loadedEmpty, err := workspace.Load(empty)
	if err != nil {
		t.Fatalf("the empty Workspace did not load: %v", err)
	}
	if tables := loadedEmpty.ProjectMessageTables(); len(tables) != 0 {
		t.Fatalf("empty workspace projected %d tables, want 0", len(tables))
	}
}
