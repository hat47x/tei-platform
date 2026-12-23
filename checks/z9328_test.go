package main

import (
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"
)

// expectation: a plan is either refused with a reason, or its statements run on
// the database it was made for and the unmapped parts are still there.
func TestR445PlanRuns(t *testing.T) {
	db, err := sql.Open("pgx", os.Getenv("R445_DSN"))
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	id := `{"name":"order_id","physicalType":"pg_catalog.int8","nullable":false,"ordinal":1}`
	code := func(typ, null, def string) string {
		if def != "" {
			b, _ := json.Marshal(def)
			def = `,"default":` + string(b)
		}
		return `{"name":"code","physicalType":"pg_catalog.` + typ + `","nullable":` + null + def + `,"ordinal":2}`
	}
	leg := `{"name":"legacy","physicalType":"pg_catalog.text","nullable":true,"ordinal":3}`
	tab := func(cols, rest string) string {
		return `{"schema":"public","name":"orders","kind":"table","columns":[` + cols + `],"primaryKey":["order_id"]` + rest + `}`
	}
	for _, tc := range []struct{ name, ddl, snap, keep string }{
		{"varchar default kept over type change", `CREATE TABLE orders(order_id int8 PRIMARY KEY, code varchar(9) DEFAULT 'N/A')`,
			tab(id+","+code("varchar(9)", "true", "'N/A'::character varying"), ""), `SELECT count(*)=1 FROM pg_attrdef`},
		{"char default kept over type change", `CREATE TABLE orders(order_id int8 PRIMARY KEY, code char(8) DEFAULT '')`,
			tab(id+","+code("bpchar(8)", "true", "''::bpchar"), ""), `SELECT count(*)=1 FROM pg_attrdef`},
		{"int default kept over type change", `CREATE TABLE orders(order_id int8 PRIMARY KEY, code int4 DEFAULT 0)`,
			tab(id+","+code("int4", "true", "0"), ""), `SELECT count(*)=1 FROM pg_attrdef`},
		{"identity-like default on key", `CREATE SEQUENCE s; CREATE TABLE orders(order_id int8 PRIMARY KEY DEFAULT nextval('s'), code text NOT NULL)`,
			tab(`{"name":"order_id","physicalType":"pg_catalog.int8","nullable":false,"default":"nextval('s'::regclass)","ordinal":1},`+code("text", "false", ""), ""), `SELECT count(*)=1 FROM pg_attrdef`},
		{"unmapped column in the primary key", `CREATE TABLE orders(order_id int8, code text NOT NULL, legacy text, PRIMARY KEY(order_id, legacy))`,
			strings.Replace(tab(id+","+code("text", "false", "")+`,{"name":"legacy","physicalType":"pg_catalog.text","nullable":false,"ordinal":3}`, ""), `"primaryKey":["order_id"]`, `"primaryKey":["order_id","legacy"]`, 1),
			`SELECT count(*)=2 FROM information_schema.key_column_usage WHERE table_name='orders'`},
		{"kept foreign key needs a dropped unique", `CREATE TABLE orders(order_id int8 PRIMARY KEY, code text NOT NULL CONSTRAINT u_code UNIQUE, legacy text CONSTRAINT f_leg REFERENCES orders(code))`,
			tab(id+","+code("text", "false", "")+","+leg, `,"uniqueConstraints":[{"name":"u_code","columns":["code"]}],"foreignKeys":[{"name":"f_leg","columns":["legacy"],"referencedSchema":"public","referencedTable":"orders","referencedColumns":["code"]}]`),
			`SELECT count(*)=1 FROM pg_constraint WHERE conname='f_leg'`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := db.Exec(`DROP SCHEMA public CASCADE; CREATE SCHEMA public; ` + tc.ddl); err != nil {
				t.Fatal(err)
			}
			plan := filepath.Join(t.TempDir(), "p.json")
			code, _, errOut := ownershipCLI(t, ownershipPlanArgs(ownershipWorkspace(t, "managed-here"), ownershipSnapshot(t, tc.snap), "-plan-out", plan)...)
			t.Logf("code=%d stderr=%s", code, errOut)
			if code != 0 {
				t.Log("REFUSED")
				return
			}
			raw, _ := os.ReadFile(plan)
			var p struct {
				Realizations []struct{ Statements []string }
			}
			if err := json.Unmarshal(raw, &p); err != nil {
				t.Fatalf("%v %s", err, raw)
			}
			tx, _ := db.Begin()
			defer tx.Rollback()
			for _, r := range p.Realizations {
				for _, s := range r.Statements {
					_, err := tx.Exec(s)
					t.Logf("%s => %v", s, err)
					if err != nil {
						t.Errorf("the plan does not run")
						return
					}
				}
			}
			var ok bool
			if err := tx.QueryRow(tc.keep).Scan(&ok); err != nil || !ok {
				t.Errorf("what the plan said it kept is gone (%v)", err)
			}
		})
	}
}
