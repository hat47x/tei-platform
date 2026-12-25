package studiohost_test

import (
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/driver"
	"tei/internal/operations"
	"tei/internal/standardadapter"
	"tei/internal/studiohost"
	"tei/internal/workspace"
)

// Review only: the create entrance Studio calls, one input at a time, against real PostgreSQL.
// "nullable" has optional columns and the table takes NULL. "required" declares every column required and the table is NOT NULL.
func TestReview05ValueTable(t *testing.T) {
	for _, null := range []string{"optional", "required"} {
		t.Run(null, func(t *testing.T) { review05(t, null) })
	}
}

func review05(t *testing.T, null string) {
	source, err := filepath.Abs(filepath.Join("..", "..", "reference", "model-driven-pattern", "workspace"))
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(t.TempDir(), "workspace")
	if err := os.CopyFS(root, os.DirFS(source)); err != nil {
		t.Fatal(err)
	}
	edit := func(path string, pairs ...string) {
		path = filepath.Join(root, filepath.FromSlash(path))
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		text := string(raw)
		for i := 0; i < len(pairs); i += 2 {
			if strings.Count(text, pairs[i]) != 1 {
				t.Fatalf("%s: %q appears %d times", path, pairs[i], strings.Count(text, pairs[i]))
			}
			text = strings.Replace(text, pairs[i], pairs[i+1], 1)
		}
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	edit("semantic/school/student.tei", "    attribute status type std.code\n", "    attribute status type std.code\n    attribute heldOn type std.date\n    attribute seenAt type std.datetime\n    attribute active type std.boolean\n    attribute weight type std.decimal\n")
	edit("databases/school-core/persistence/student.tei",
		"class_id -> class_id storage int64 required", "class_id -> class_id storage int64 "+null,
		"score -> score storage decimal required", "score -> score storage decimal "+null,
		"status -> status storage varchar required\n", "status -> status storage varchar "+null+"\n"+
			"    column school.student.held_on -> held_on storage date "+null+"\n"+
			"    column school.student.seen_at -> seen_at storage datetime-tz "+null+"\n"+
			"    column school.student.active -> active storage boolean "+null+"\n"+
			"    column school.student.weight -> weight storage decimal(12,3) "+null+"\n")
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	form, err := operations.BuildOperationForm(loaded.World, "roster", "roster.create.school.student")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range form.Fields {
		t.Logf("REVIEW %s field %s required=%v", null, f.Attribute, f.Required)
	}
	if _, err := operations.BuildOperationContract(loaded.World, "roster", "roster.create.school.student"); err != nil {
		t.Fatal(err)
	}
	dsn := os.Getenv("TEI_CREATE_PG_DSN")
	if dsn == "" {
		t.Skip("no DSN")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	not := ""
	if null == "required" {
		not = " NOT NULL"
	}
	if _, err := db.Exec(`DROP TABLE IF EXISTS public.school_students`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`CREATE TABLE public.school_students (student_id bigint PRIMARY KEY, class_id bigint` + not + `, full_name text NOT NULL, score numeric` + not + `, status text` + not + `, held_on date` + not + `, seen_at timestamptz` + not + `, active boolean` + not + `, weight numeric(12,3)` + not + `)`); err != nil {
		t.Fatal(err)
	}
	adapter, err := standardadapter.New(loaded.World, db, standardadapter.PostgresDialect(), "school_core")
	if err != nil {
		t.Fatal(err)
	}
	host, err := studiohost.NewReadOnly([]string{root})
	if err != nil {
		t.Fatal(err)
	}
	host.Execution = studiohost.DriverExecutionService{Resolver: driver.NewResolver(loaded.World), Adapters: singleAdapter{adapter: adapter}}
	try := func(label, column string, value any, omit bool) {
		if _, err := db.Exec(`TRUNCATE public.school_students`); err != nil {
			t.Fatal(err)
		}
		in := map[string]any{"student_id": "1", "class_id": "3", "full_name": "A", "score": "5", "status": "open", "held_on": "2026-12-25", "seen_at": "2026-12-25T09:00:00+09:00", "active": "true", "weight": "1.5"}
		if omit {
			delete(in, column)
		} else if column != "" {
			in[column] = value
		}
		sent := map[string]any{}
		for k, v := range in {
			sent["school.student."+k] = v
		}
		got := host.ExecuteDerivedOperation("workspace-1", "roster", "roster.create.school.student", sent)
		stored := "(no row)"
		if column == "" {
			column = "student_id"
		}
		if err := db.QueryRow(`SELECT coalesce('['||` + column + `::text||']', 'NULL') FROM public.school_students`).Scan(&stored); err != nil && err != sql.ErrNoRows {
			t.Fatal(err)
		}
		if got.Failure != nil {
			t.Logf("REVIEW %s | %s %s | %s unknown=%v | %s | %.110s", null, column, label, got.Failure.Code, got.Failure.EffectUnknown, stored, got.Failure.Message)
			return
		}
		t.Logf("REVIEW %s | %s %s | %s | %s", null, column, label, got.Value.Outcome, stored)
	}
	try("all-filled", "", nil, false)
	raw := func(kind, v string) string {
		var out string
		if err := db.QueryRow(`SELECT (`+"$1::text)::"+kind+`::text`, v).Scan(&out); err != nil {
			return "refused"
		}
		return "[" + out + "]"
	}
	for _, v := range []string{"5", "+5", "-5", "-0", ".5", "5.", " 5 ", "1e3", "1E-2", "1.2345", "1.2355", "0.0004", "999999999.999", "999999999.9996", "1000000000", "1e400", "1e-400", "1_000", "0x10", "0x1p4", "1,000", "\uff15", "NaN", "Infinity", "-", "."} {
		try("="+v+" pg="+raw("numeric(12,3)", v), "weight", v, false)
		try("="+v+" pg="+raw("numeric", v), "score", v, false)
	}
	for _, v := range []string{"5", "+5", "-0", " 5 ", "1_000", "0x10", "5.0", "\uff15"} {
		try("="+v+" pg="+raw("bigint", v), "class_id", v, false)
	}
	for _, v := range []string{"2026-12-25T09:00:00+15:59", "2026-12-25T09:00:00+16:00", "0001-01-01T00:00:00+09:00", "0001-01-01T09:00:00+09:00", "9999-12-31T23:59:59-09:00", "2026-12-25T09:00:00.1234567Z", "2026-12-25T23:59:60Z", "2026-12-25t09:00:00z"} {
		try("="+v+" pg="+raw("timestamptz", v), "seen_at", v, false)
	}
	for _, v := range []string{"true", "TRUE", " true ", "t", "1", "yes"} {
		try("="+v+" pg="+raw("boolean", v), "active", v, false)
	}
}
