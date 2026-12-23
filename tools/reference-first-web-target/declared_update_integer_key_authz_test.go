//go:build !tei_order_only && !tei_repair_only

package main

import (
	"bytes"
	"context"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"tei/internal/sourceindex"
	"tei/internal/workspace"
)

// The label code is stored as int64 here, so "1" and "01" are one row. A rule
// for that row authorizes it in either spelling, and no other row.
func TestTheNormalHostAuthorizesOneIntegerKeyInEverySpelling(t *testing.T) {
	db := normalStartDB(t)
	normalStartLineTables(t, db)
	root := shelfWorkspace(t, shelfShape{})
	mapping := filepath.Join(root, "databases", "sales-core", "persistence", "shelf-label.tei")
	raw, err := os.ReadFile(mapping)
	if err != nil {
		t.Fatal(err)
	}
	const before = "label_code -> label_code storage varchar"
	if strings.Count(string(raw), before) != 1 {
		t.Fatalf("the mapping does not hold %q once", before)
	}
	if err := os.WriteFile(mapping, []byte(strings.Replace(string(raw), before, "label_code -> label_code storage int64", 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = db.Exec(`drop table if exists public.shelf_labels`) })
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	index, err := workspace.BuildSourceIndex(root, loaded)
	if err != nil {
		t.Fatal(err)
	}
	revision := sourceindex.ModelRevision(index)
	for _, trial := range []struct {
		name, grant, key, rows string
		status                 int
	}{
		{"rule 1, key 1", "1", "1", "1:approved:2 10:draft:1", http.StatusOK},
		{"rule 1, key 01", "1", "01", "1:approved:2 10:draft:1", http.StatusOK},
		{"rule 1, key 10", "1", "10", "1:draft:1 10:draft:1", http.StatusForbidden},
		{"rule 1, key 010", "1", "010", "1:draft:1 10:draft:1", http.StatusForbidden},
	} {
		t.Run(trial.name, func(t *testing.T) {
			for _, statement := range []string{
				`drop table if exists public.shelf_labels`,
				`create table public.shelf_labels (label_code bigint primary key, status varchar not null, row_version bigint not null)`,
				`insert into public.shelf_labels values (1,'draft',1), (10,'draft',1)`,
			} {
				if _, err := db.Exec(statement); err != nil {
					t.Fatal(err)
				}
			}
			configPath, authzPath, sessionKey, csrfIssuer := shelfConfig(t, root)
			appendRule(t, authzPath, "ORDER_EDITOR", shelfOperation, shelfResource+trial.grant)
			address := freeLoopbackAddress(t)
			t.Setenv("TEI_WEB_READ_PG_DSN", os.Getenv("TEI_TEST_POSTGRES_DSN"))
			ctx, cancel := context.WithCancel(context.Background())
			done := make(chan error, 1)
			go func() {
				done <- runCombinedWebTargetWithHost(ctx, webHostWiring{}, []string{
					"-workspace", root, "-application", "order_entry",
					"-baseline-id", testBaselineID, "-baseline-revision", testBaselineRevision,
					"-target-revision", testTargetRevision, "-listen", address,
					"-legacy-users", legacyFixturePath(t, "users.json"),
					"-legacy-authorization", authzPath,
					"-serve-read-from-db",
					"-declared-update-config", configPath,
				})
			}()
			defer func() {
				cancel()
				select {
				case <-done:
				case <-time.After(10 * time.Second):
					t.Error("the Host did not stop")
				}
			}()
			var stderr bytes.Buffer
			waitHTTPWithStderr(t, "http://"+address+"/healthz", 25*time.Second, &stderr)
			got := shelfPost(t, "http://"+address+"/shelf-labels/approve", sessionKey, csrfIssuer, "editor",
				map[string]any{"label_code": trial.key, "expectedVersion": "1", "workspaceRevision": revision})
			var rows string
			if err := db.QueryRow(`select string_agg(label_code || ':' || status || ':' || row_version, ' ' order by label_code) from public.shelf_labels`).Scan(&rows); err != nil {
				t.Fatal(err)
			}
			t.Logf("OBS %s: status=%d code=%s rows=%s", trial.name, got.status, got.answer.Code, rows)
			if got.status != trial.status || rows != trial.rows {
				t.Errorf("status=%d rows=%q, want %d %q (%s)", got.status, rows, trial.status, trial.rows, got.raw)
			}
		})
	}
}
