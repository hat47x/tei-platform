package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// installOrderLinePersistenceColumns adds persistence mappings for columns a
// test's Contract Query returns but the reference Workspace's persistence does
// not store. Validation refuses a query result column the Desired Schema does
// not create (CONTRACT_QUERY_SQL_RESULT_COLUMN_NOT_PERSISTED), so a test that
// adds a column to the Query has to state how it is stored as well.
//
// Each entry is the raw column name and the Semantic attribute it carries. A
// column that already has a mapping is left alone, so calling this twice is
// harmless.
func installOrderLinePersistenceColumns(t *testing.T, root string, columns ...[2]string) {
	t.Helper()
	path := filepath.Join(root, "databases", "sales-core", "persistence", "order-line.tei")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	const anchor = "    primary-key sales.order_line.order_line_id\n"
	if strings.Count(text, anchor) != 1 {
		t.Fatalf("persistence of sales.order_line does not hold %q exactly once", anchor)
	}
	var added strings.Builder
	for _, column := range columns {
		if strings.Contains(text, "-> "+column[0]+" storage") {
			continue
		}
		added.WriteString("    column " + column[1] + " -> " + column[0] + " storage varchar optional\n")
	}
	if added.Len() == 0 {
		return
	}
	edited := strings.Replace(text, anchor, added.String()+anchor, 1)
	if err := os.WriteFile(path, []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}
}
