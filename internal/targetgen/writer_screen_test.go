package targetgen_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/targetgen"
)

// Cases T1 to T5 of plan/design/WEB_READ_WRITE_API_ADAPTER_DESIGN.md §3.1. They
// check the generation only: which screen offers the update for a given pair of
// readers and an explicit writer. A is sales_core, B is a copy of it.
func TestAnExplicitWriterIsOfferedOnlyFromItsOwnDatabase(t *testing.T) {
	const (
		operation = "order_entry.update.sales.order_line"
		a         = "sales_core/sales_core.order_line/find_by_order/sql/postgres"
		aFromDay  = "sales_core/sales_core.order_line/find_by_order_from_day/sql/postgres"
		b         = "sales_copy/sales_copy.order_line/find_by_order/sql/postgres"
		form      = `{ID: "` + operation + `"`
	)
	root := screenOperationMaterialWorkspace(t)
	copyDatabaseDefinition(t, root)

	for _, tc := range []struct {
		name, list, detail, writer string
		noOperation                bool
		forms                      int
		refused                    string
	}{
		{name: "T1 same database", list: a, detail: a, writer: "sales_core", forms: 2},
		{name: "T1b another read of the same database", list: a, detail: aFromDay, writer: "sales_core", forms: 1},
		{name: "T2 detail from another database", list: a, detail: b, writer: "sales_core", forms: 1},
		{name: "T3 read-only detail", list: a, detail: b, noOperation: true},
		{name: "T4 list from another database", list: b, writer: "sales_core", refused: "same database definition"},
		{name: "T4 list and detail from another database", list: b, detail: b, writer: "sales_core", refused: "same database definition"},
		{name: "T4 list from another database, detail from the writer's", list: b, detail: a, writer: "sales_core", refused: "same database definition"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			options := targetgen.Options{Root: root, ReaderID: tc.list, DetailReaderID: tc.detail}
			if tc.detail != "" {
				options.DetailInputFromRow = map[string]string{"order_id": "sales.order_line.order_header"}
				if tc.detail == aFromDay {
					options.DetailInputFromRow["ordered_on"] = "sales.order_line.shipped_on"
				}
			}
			if !tc.noOperation {
				options.OperationIDs = []string{operation}
				options.Writer = "development/sales/" + tc.writer + ".order_line"
			}
			app, err := targetgen.Generate(options)
			if tc.refused != "" {
				if err == nil || !strings.Contains(err.Error(), tc.refused) {
					t.Fatalf("got %v, want a refusal with %q", err, tc.refused)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			source := map[string]string{}
			for _, file := range app.Files {
				source[file.Path] = string(file.Content)
			}
			if got := strings.Count(source["app.go"], form); got != tc.forms {
				t.Errorf("%d screens offer the update, want %d", got, tc.forms)
			}
			if !strings.Contains(source["app.go"], `"/detail"`) {
				t.Error("the detail screen is gone")
			}
			if _, routed := source["operation.go"]; routed == tc.noOperation {
				t.Errorf("operation route present = %t", routed)
			}
		})
	}
}

// T5: without a selection nothing about a writer reaches the generated Source.
func TestWithoutAWriterTheOperationSourceDoesNotMentionOne(t *testing.T) {
	root := screenOperationMaterialWorkspace(t)
	for _, writer := range []string{"", "development/sales/sales_core.order_line"} {
		app, err := targetgen.Generate(targetgen.Options{
			Root: root, ReaderID: "sales_core/sales_core.order_line/find_by_order/sql/postgres",
			OperationIDs: []string{"order_entry.update.sales.order_line"}, Writer: writer,
		})
		if err != nil {
			t.Fatal(err)
		}
		for _, file := range app.Files {
			if file.Path == "operation.go" && strings.Contains(string(file.Content), "opWriter") != (writer != "") {
				t.Errorf("writer %q: operation.go mentions a writer = %t", writer, writer == "")
			}
		}
	}
}

// copyDatabaseDefinition adds sales_copy, the same tables and reads under
// another database definition.
func copyDatabaseDefinition(t *testing.T, root string) {
	t.Helper()
	from, to := filepath.Join(root, "databases", "sales-core"), filepath.Join(root, "databases", "sales-copy")
	if err := os.MkdirAll(to, 0o755); err != nil {
		t.Fatal(err)
	}
	copyTree(t, from, to)
	for _, unused := range []string{"migrations", "migration-provider.tei"} {
		if err := os.RemoveAll(filepath.Join(to, unused)); err != nil {
			t.Fatal(err)
		}
	}
	err := filepath.WalkDir(to, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		content, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(path, []byte(strings.ReplaceAll(string(content), "sales_core", "sales_copy")), 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
}
