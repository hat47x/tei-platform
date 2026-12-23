package targetgen_test

import (
	"encoding/json"
	"net/url"
	"strings"
	"testing"
)

// An empty key or empty displayed version does not identify a current row or
// a read version. The Host refuses both, so the screen does not offer an
// operation material that can only be rejected. A real generated application
// reads the text values from PostgreSQL; the shape stays the generated one.
func TestTheGeneratedScreenDoesNotOfferEmptyKeyOrVersionMaterial(t *testing.T) {
	for _, tc := range []struct {
		name, key, version string
		changes            []string
	}{
		{
			name: "empty-key", key: "", version: "3",
			changes: []string{
				`alter table public.order_lines alter column order_line_id type text using order_line_id::text`,
				`update public.order_lines set order_line_id = '' where order_line_id = '3'`,
			},
		},
		{
			name: "empty-version", key: "3", version: "",
			changes: []string{
				`alter table public.order_lines alter column row_version type text using row_version::text`,
				`update public.order_lines set row_version = '' where order_line_id = 3`,
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db := realReaderDatabase(t)
			versionedLineTables(t, db)
			if _, err := db.Exec(`update public.order_lines set unit_price = 5, row_version = 3 where order_line_id = 3`); err != nil {
				t.Fatal(err)
			}
			root := screenOperationMaterialWorkspace(t)
			host := startDeclaredHost(t, db, root)
			app := startScreenOperationMaterialApp(t, root, host.URL)
			for _, statement := range tc.changes {
				if _, err := db.Exec(statement); err != nil {
					t.Fatalf("%s: %v", statement, err)
				}
			}
			selected, err := json.Marshal(map[string]string{"sales.order_line.order_line_id": tc.key})
			if err != nil {
				t.Fatal(err)
			}
			page, status := getScreen(t, "http://"+app+"/?order_id=1001&selected="+url.QueryEscape(string(selected)))
			if status != 200 {
				t.Fatalf("the selected page answered %d: %s", status, page)
			}
			if !strings.Contains(page, `data-screen-selected`) {
				t.Fatalf("the page did not select the row with key %q version %q (page bytes=%d)", tc.key, tc.version, len(page))
			}
			if strings.Contains(page, `<form class="operation"`) {
				t.Fatalf("the screen offered operation material for an empty key or version (key=%q version=%q)", tc.key, tc.version)
			}
		})
	}
}
