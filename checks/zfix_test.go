package main

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Expectations written first. A declared name that two objects answer to is
// refused by every command and changes nothing; anything else is reported in
// full, or refused.
func TestR445RepeatedDeclaration(t *testing.T) {
	bin := buildCLIForLifecycle(t)
	dsn := os.Getenv("R445_DSN")
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	run := func(args ...string) (int, string, string) {
		var o, e bytes.Buffer
		c := exec.Command(bin, args...)
		c.Stdout, c.Stderr = &o, &e
		_ = c.Run()
		return c.ProcessState.ExitCode(), o.String(), e.String()
	}
	mapping := func(id, data, table, col string) string {
		return "persist sales_core." + id + " {\n    database sales_core\n    semantic sales." + data + "\n    table public." + table + "\n\n    column sales." + data + ".id -> " + col + "id storage int64 required\n    column sales." + data + ".code -> " + col + "code storage text required\n\n    primary-key sales." + data + ".id\n}\n"
	}
	one := func(table string) map[string]string { return map[string]string{"a": mapping("a", "orders", table, "")} }
	two := map[string]string{"a": mapping("a", "orders", "orders", ""), "b": mapping("b", "lines", "Orders", "x")}
	part := "persist sales_core.PID {\n    database sales_core\n    semantic sales.lines\n    table public.orders\n\n    column sales.lines.code -> xcode storage text required\n}\n"
	split := map[string]string{"a": strings.ReplaceAll(part, "PID", "a"), "b": mapping("b", "orders", "orders", "")}
	splitOther := map[string]string{"a": mapping("a", "orders", "orders", ""), "b": strings.ReplaceAll(part, "PID", "b")}
	base := `(id int8 PRIMARY KEY, code text NOT NULL`
	for _, tc := range []struct {
		name, ddl string
		maps      map[string]string
		refuse    bool
		mention   []string
	}{
		{"two tables, empty database", ``, two, true, []string{"public.orders", "public.Orders"}},
		{"two tables, one in the database", `CREATE TABLE orders` + base + `)`, two, true, []string{"public.orders", "public.Orders"}},
		{"one table in two parts, key last", `CREATE TABLE orders` + base + `, xcode text NOT NULL); INSERT INTO orders VALUES (1, 'a', 'kept?')`, split, true, []string{"public.orders"}},
		{"one table in two parts, key first", `CREATE TABLE orders` + base + `, xcode text NOT NULL); INSERT INTO orders VALUES (1, 'a', 'kept?')`, splitOther, true, []string{"public.orders"}},
		{"one table", `CREATE TABLE orders` + base + `)`, one("orders"), false, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := db.Exec(`DROP SCHEMA IF EXISTS s2 CASCADE; DROP SCHEMA public CASCADE; CREATE SCHEMA public; ` + tc.ddl); err != nil {
				t.Fatal(err)
			}
			root := t.TempDir()
			write := func(p, s string) {
				p = filepath.Join(root, p)
				os.MkdirAll(filepath.Dir(p), 0o755)
				if err := os.WriteFile(p, []byte(s), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			write("tei.workspace.yaml", "workspace: r445\nformatVersion: 1\nsources:\n  - semantic\n  - databases\n")
			for _, d := range []string{"orders", "lines"} {
				write("semantic/sales/"+d+".tei", "namespace sales\n\ndata "+strings.ToUpper(d[:1])+d[1:]+" {\n    candidate-key K"+d+" {\n        field sales."+d+".id\n    }\n    attribute id type std.integer\n    attribute code type std.text\n}\n")
			}
			write("databases/sales-core/database.tei", "database sales_core {\n    kind relational\n    ownership managed-here\n    uses semantic sales\n}\n")
			for n, m := range tc.maps {
				write("databases/sales-core/persistence/"+n+".tei", m)
			}
			vc, vo, ve := run("validate", "-workspace", root)
			t.Logf("validate %d %.300s %.300s", vc, vo, ve)
			c, out, e := run("db-introspect", "-provider", "postgres", "-dsn", dsn, "-database", "sales_core")
			if c != 0 {
				t.Fatalf("introspect %d %s", c, e)
			}
			actual := filepath.Join(t.TempDir(), "actual.json")
			os.WriteFile(actual, []byte(out), 0o600)
			_, dout, de := run("desired-schema", "-workspace", root, "-database", "sales_core", "-provider", "postgres")
			var dm map[string]any
			if err := json.Unmarshal([]byte(dout), &dm); err != nil {
				t.Logf("desired-schema: %.300s", de)
				if tc.refuse {
					t.Fatal("no desired schema")
				}
				t.Log("REFUSED before comparing")
				return
			}
			delete(dm, "mappingCount")
			raw, _ := json.Marshal(dm)
			desired := filepath.Join(t.TempDir(), "desired.json")
			os.WriteFile(desired, raw, 0o600)
			history := filepath.Join(t.TempDir(), "history.json")
			os.WriteFile(history, []byte(`{"database":"sales_core","tool":"native","entries":[]}`), 0o600)
			for _, args := range [][]string{
				{"schema-diff", "-desired", desired, "-actual", actual},
				{"change-classification", "-desired", desired, "-actual", actual},
				{"database-reconcile", "-workspace", root, "-database", "sales_core", "-provider", "postgres", "-actual", actual, "-history", history},
				{"plan-migration", "-workspace", root, "-database", "sales_core", "-provider", "postgres", "-actual", actual, "-version", "1"},
			} {
				c, o, e := run(args...)
				all := o + e
				t.Logf("%s exit=%d stdout=%.260s stderr=%.500s", args[0], c, strings.Join(strings.Fields(o), " "), e)
				if args[0] == "plan-migration" && c == 0 {
					var plan struct {
						Realizations []struct{ Statements []string }
					}
					json.Unmarshal([]byte(o), &plan)
					for _, r := range plan.Realizations {
						for _, s := range r.Statements {
							_, err := db.Exec(s)
							t.Logf("RAN %s -> %v", strings.Join(strings.Fields(s), " "), err)
						}
					}
					var left string
					db.QueryRow(`select coalesce(string_agg(c.relname||'.'||a.attname, ', ' order by c.relname, a.attnum),'(none)') from pg_class c join pg_attribute a on a.attrelid=c.oid and a.attnum>0 and not a.attisdropped where c.relnamespace='public'::regnamespace and c.relkind='r'`).Scan(&left)
					t.Logf("LEFT %s", left)
				}
				if tc.refuse {
					if c == 0 {
						t.Errorf("%s: not refused", args[0])
					}
					for _, m := range tc.mention {
						if !strings.Contains(all, m) && !strings.Contains(all, strings.ReplaceAll(m, `"`, `\"`)) {
							t.Errorf("%s: does not name %s", args[0], m)
						}
					}
					continue
				}
				switch {
				case tc.mention == nil && c != 0 && !strings.Contains(e, "partition observation"):
					t.Errorf("%s: refused an unambiguous declaration", args[0])
				case len(tc.mention) == 1 && tc.mention[0] == "Orders|refuse" && c == 0 && strings.Count(all, "xcode") == 0:
					t.Errorf("%s: says nothing about the second declared table", args[0])
				case len(tc.mention) == 1 && tc.mention[0] == "both" && c == 0 && args[0] == "schema-diff" && strings.Count(o, "drop-column") != 2:
					t.Errorf("%s: %d of 2 undeclared columns reported", args[0], strings.Count(o, "drop-column"))
				}
			}
		})
	}
}
