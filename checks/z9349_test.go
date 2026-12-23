package main

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// expectation, written first: an empty key is reported for char(3) exactly as
// for varchar(3), and a filled key is not.
func TestR445CheckRowsCLI(t *testing.T) {
	dsn := os.Getenv("TEI_COMMAND_STORE_PG_DSN")
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	run := func(typ, key string) (int, string) {
		if _, err := db.Exec(`drop table if exists public.r445; create table public.r445 (k ` + typ + `, s varchar(9)); insert into public.r445 values ('` + key + `','x'),('CD','y')`); err != nil {
			t.Fatal(err)
		}
		dir, model := t.TempDir(), filepath.Join(t.TempDir(), "m.json")
		os.WriteFile(filepath.Join(dir, "b.tei"), []byte("persist sales_core.bound {\n    database sales_core\n    semantic sales.bound\n    table public.r445\n\n    column sales.bound.k -> k storage varchar required\n    column sales.bound.s -> s storage varchar required\n\n    primary-key sales.bound.k\n}\n"), 0o600)
		os.WriteFile(model, []byte(`{"schemaVersion":"tei.three-element.model/v0","effect":"read-only","modelId":"b","name":"B","dataElements":[{"id":"sales.bound","name":"B","attributes":[{"id":"sales.bound.k","name":"K","type":"text"},{"id":"sales.bound.s","name":"S","type":"text"}]}]}`), 0o600)
		var out bytes.Buffer
		code, err := runThreeElementCommand([]string{"check-rows", "-model", model, "-persist", dir, "-rows-dsn", dsn}, &out)
		if err != nil {
			t.Fatal(err)
		}
		var e struct{ Result map[string]any }
		if err := json.Unmarshal(out.Bytes(), &e); err != nil {
			t.Fatal(err)
		}
		b, _ := json.Marshal(map[string]any{"violated": e.Result["violated"], "satisfied": e.Result["satisfied"], "findings": e.Result["findings"]})
		return code, string(b)
	}
	for _, key := range []string{"", "AB"} {
		cc, char := run("char(3)", key)
		vc, varchar := run("varchar(3)", key)
		t.Logf("key %q char: exit %d %s", key, cc, char)
		if cc != vc || char != varchar {
			t.Errorf("key %q differs; varchar: exit %d %s", key, vc, varchar)
		}
	}
}
