package standardadapter_test

import (
	"database/sql"
	"os"
	"testing"

	"tei/internal/driver"
	"tei/internal/operations"
	"tei/internal/standardadapter"
	"tei/internal/workspace"
)

// Review only: every input the create form calls optional, sent the way Studio sends an untouched box.
func TestReview05EmptyOptionalInputs(t *testing.T) {
	loaded, err := workspace.Load(referenceModelDrivenRootForPG(t))
	if err != nil {
		t.Fatal(err)
	}
	form, err := operations.BuildOperationForm(loaded.World, "roster", "roster.create.school.student")
	if err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("pgx", os.Getenv("TEI_CREATE_PG_DSN"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`CREATE TABLE public.school_students (student_id bigint PRIMARY KEY, class_id bigint, full_name text, score numeric, status text)`); err != nil {
		t.Fatal(err)
	}
	adapter, err := standardadapter.New(loaded.World, db, standardadapter.PostgresDialect(), "school_core")
	if err != nil {
		t.Fatal(err)
	}
	full := map[string]any{"school.student.student_id": "1", "school.student.class_id": "3", "school.student.full_name": "A", "school.student.score": "5", "school.student.status": "open"}
	for i, empty := range append([]operations.FormField{{Attribute: "none"}}, form.Fields...) {
		if _, err := db.Exec(`TRUNCATE public.school_students`); err != nil {
			t.Fatal(err)
		}
		in := map[string]any{}
		for k, v := range full {
			in[k] = v
		}
		if i > 0 {
			in[string(empty.Attribute)] = ""
		}
		got, err := driver.NewResolver(loaded.World).InvokeCapability(t.Context(), "roster", "school.student.register", pgSingleAdapter{adapter: adapter}, in)
		var rows int
		if e := db.QueryRow(`SELECT count(*) FROM public.school_students`).Scan(&rows); e != nil {
			t.Fatal(e)
		}
		t.Logf("REVIEW empty=%s type=%s form.required=%v outcome=%q rows=%d err=%v", empty.Attribute, empty.Type, empty.Required, got.Result.Outcome, rows, err)
	}
}
