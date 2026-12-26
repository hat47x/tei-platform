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
	edit("semantic/school/student.tei", "    attribute status type std.code\n", "    attribute status type std.code\n    attribute heldOn type std.date\n    attribute seenAt type std.datetime\n    attribute active type std.boolean\n    attribute weight type std.decimal\n    attribute ratio type std.decimal\n    attribute clock type std.time\n    attribute memo type std.text max-length 3\n    attribute note type std.text max-length 3\n")
	edit("databases/school-core/persistence/student.tei",
		"class_id -> class_id storage int64 required", "class_id -> class_id storage int64 "+null,
		"full_name -> full_name storage varchar required", "full_name -> full_name storage varchar(5) required",
		"score -> score storage decimal required", "score -> score storage decimal "+null,
		"status -> status storage varchar required\n", "status -> status storage varchar "+null+"\n"+
			"    column school.student.held_on -> held_on storage date "+null+"\n"+
			"    column school.student.seen_at -> seen_at storage datetime-tz "+null+"\n"+
			"    column school.student.active -> active storage boolean "+null+"\n"+
			"    column school.student.weight -> weight storage decimal(12,3) "+null+"\n"+
			"    column school.student.ratio -> ratio storage decimal "+null+"\n"+
			"    column school.student.clock -> clock storage varchar "+null+"\n    column school.student.memo -> memo storage varchar "+null+"\n    column school.student.note -> note storage text "+null+"\n")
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
	if _, err := db.Exec(`CREATE TABLE public.school_students (student_id bigint PRIMARY KEY, class_id bigint` + not + `, full_name varchar(5) NOT NULL, score numeric` + not + `, status text` + not + `, held_on date` + not + `, seen_at timestamptz` + not + `, active boolean` + not + `, weight numeric(12,3)` + not + `, ratio numeric` + not + `, clock text` + not + `, memo varchar(3)` + not + `, note text` + not + `)`); err != nil {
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
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(`SET TIME ZONE 'UTC'`); err != nil {
		t.Fatal(err)
	}
	draft := os.Getenv("REVIEW_VARIANT")
	for _, c := range review05Rows {
		if (c.null == "required") != (null == "required") {
			continue
		}
		if _, err := db.Exec(`TRUNCATE public.school_students`); err != nil {
			t.Fatal(err)
		}
		sent := map[string]any{}
		for k, v := range map[string]string{"student_id": "1", "class_id": "3", "full_name": "A", "score": "5", "status": "open", "held_on": "2026-12-25", "seen_at": "2026-12-25T09:00:00+09:00", "active": "true", "weight": "1.5", "ratio": "1", "clock": "10:00", "memo": "A", "note": "A"} {
			sent["school.student."+k] = v
		}
		sent["school.student."+c.column] = c.raw
		got := host.ExecuteDerivedOperation("workspace-1", "roster", "roster.create.school.student", sent)
		read := c.column + "::text"
		if c.column == "seen_at" {
			read = `to_char(seen_at, 'YYYY-MM-DD"T"HH24:MI:SS.US"Z"')`
		}
		stored := "refused"
		err := db.QueryRow(`SELECT coalesce('['||` + read + `||']', 'NULL') FROM public.school_students`).Scan(&stored)
		if err != nil && err != sql.ErrNoRows {
			t.Fatal(err)
		}
		code := ""
		if got.Failure != nil {
			if stored != "refused" {
				t.Errorf("%s %q failed and yet left a row %s", c.column, c.raw, stored)
			}
			code = got.Failure.Code
			if got.Failure.Code != "INVALID_COMMAND_INPUT" || got.Failure.EffectUnknown {
				stored = "FAILED"
			}
		}
		want := c.want
		if draft == "held" && c.held != "" {
			want = c.held
		}
		mark := "ok"
		if stored != want {
			mark = "DIFF"
			if draft != "before" {
				t.Errorf("%s %q = %s, want %s", c.column, c.raw, stored, want)
			}
		}
		t.Logf("REVIEW\t%s\t%s\t%q\t%s\t%s\t%s", mark, c.column, c.raw, stored, want, code)
	}
}

// held is the answer while the three undecided rows keep today's behaviour.
var review05Rows = []struct{ null, column, raw, want, held string }{
	{"", "student_id", "", "refused", ""},
	{"", "status", "", "[]", ""},
	{"", "status", " ", "[ ]", ""},
	{"", "student_id", " ", "refused", ""},
	{"", "ratio", "", "NULL", ""},
	{"", "ratio", " ", "NULL", ""},
	{"required", "ratio", "", "refused", ""},
	{"required", "held_on", "", "refused", ""},
	{"required", "seen_at", "", "refused", ""},
	{"required", "active", "", "refused", ""},
	{"required", "clock", "", "refused", ""},
	{"required", "status", "", "[]", ""},
	{"", "ratio", "0", "[0]", ""},
	{"", "active", "false", "[false]", ""},
	{"", "active", "", "NULL", ""},
	{"", "active", "TRUE", "[true]", ""},
	{"", "full_name", "あいうえお", "[あいうえお]", ""},
	{"", "full_name", "あいうえおか", "refused", ""},
	{"", "full_name", "\U0001F600\U0001F600\U0001F600\U0001F600\U0001F600", "[\U0001F600\U0001F600\U0001F600\U0001F600\U0001F600]", ""},
	{"", "full_name", "1234 ", "[1234 ]", ""},
	{"", "full_name", "12345  ", "refused", "[12345]"},
	{"", "status", "あいうえおか", "[あいうえおか]", ""},
	{"", "ratio", "-1.50", "[-1.50]", ""},
	{"", "ratio", "1e3", "refused", ""},
	{"", "ratio", "1_000", "refused", ""},
	{"", "ratio", "0x1p4", "refused", ""},
	{"", "ratio", "NaN", "refused", ""},
	{"", "ratio", ".", "refused", ""},
	{"", "ratio", "1.2345", "[1.2345]", ""},
	{"", "weight", "1.234", "[1.234]", ""},
	{"", "weight", "1.2340", "[1.234]", ""},
	{"", "weight", "1.2345", "refused", ""},
	{"", "weight", "999999999.999", "[999999999.999]", ""},
	{"", "weight", "1000000000", "refused", ""},
	{"", "weight", "0001000000.0", "[1000000.000]", ""},
	{"", "class_id", "9223372036854775807", "[9223372036854775807]", ""},
	{"", "class_id", "9223372036854775808", "refused", ""},
	{"", "class_id", "1.0", "refused", ""},
	{"", "held_on", "0001-01-01", "[0001-01-01]", ""},
	{"", "held_on", "0000-01-01", "refused", ""},
	{"", "held_on", "2026-02-30", "refused", ""},
	{"", "seen_at", "", "NULL", ""},
	{"", "seen_at", "2026-12-25T09:00:00", "refused", ""},
	{"", "seen_at", "0001-01-01T09:00:00+09:00", "[0001-01-01T00:00:00.000000Z]", ""},
	{"", "seen_at", "2026-12-25T09:00:00+16:00", "[2026-12-24T17:00:00.000000Z]", ""},
	{"", "seen_at", "2026-12-25T09:00:00.123456Z", "[2026-12-25T09:00:00.123456Z]", ""},
	{"", "seen_at", "2026-12-25T09:00:00.1234560Z", "[2026-12-25T09:00:00.123456Z]", ""},
	{"", "seen_at", "2026-12-25T09:00:00.1234567Z", "refused", "[2026-12-25T09:00:00.123457Z]"},
	{"", "seen_at", "9999-12-31T23:59:59-09:00", "refused", "[10000-01-01T08:59:59.000000Z]"},
	{"", "seen_at", "0001-01-01T00:00:00+09:00", "refused", "[0001-12-31T15:00:00.000000Z]"},
	{"", "seen_at", "2026-12-25T09:00:00+24:00", "refused", ""},
	{"", "seen_at", "2026-12-25T09:00:00+00:60", "refused", ""},
	{"", "active", "maybe", "refused", ""},
	{"", "clock", "", "NULL", ""},
	{"", "clock", "9:05", "[09:05]", ""},
	{"", "clock", "24:00", "refused", ""},
	{"", "memo", "あいう", "[あいう]", ""},
	{"", "memo", "あいうえ", "refused", ""},
	{"", "note", "あいう", "[あいう]", ""},
	{"", "note", "あいうえ", "refused", ""},
}
