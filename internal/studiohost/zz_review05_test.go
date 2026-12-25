package studiohost_test

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"

	"tei/internal/driver"
	"tei/internal/operations"
	"tei/internal/standardadapter"
	"tei/internal/studiohost"
	"tei/internal/workspace"
)

// Review only: the create entrance Studio calls, one input at a time, as an untouched or odd text box sends it.
func TestReview05StudioCreateEntrance(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", "..", "reference", "model-driven-pattern", "workspace"))
	if err != nil {
		t.Fatal(err)
	}
	loaded, err := workspace.Load(root)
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
	host, err := studiohost.NewReadOnly([]string{root})
	if err != nil {
		t.Fatal(err)
	}
	host.Execution = studiohost.DriverExecutionService{Resolver: driver.NewResolver(loaded.World), Adapters: singleAdapter{adapter: adapter}}
	try := func(label, attribute string, value any, omit bool) {
		if _, err := db.Exec(`TRUNCATE public.school_students`); err != nil {
			t.Fatal(err)
		}
		in := map[string]any{"school.student.student_id": "1", "school.student.class_id": "3", "school.student.full_name": "A", "school.student.score": "5", "school.student.status": "open"}
		if omit {
			delete(in, attribute)
		} else if attribute != "" {
			in[attribute] = value
		}
		got := host.ExecuteDerivedOperation("workspace-1", "roster", "roster.create.school.student", in)
		var rows int
		if err := db.QueryRow(`SELECT count(*) FROM public.school_students`).Scan(&rows); err != nil {
			t.Fatal(err)
		}
		if got.Failure != nil {
			t.Logf("REVIEW %s %s ok=%v code=%s unknown=%v rows=%d msg=%.60q", label, attribute, got.OK, got.Failure.Code, got.Failure.EffectUnknown, rows, got.Failure.Message)
			return
		}
		t.Logf("REVIEW %s %s ok=%v outcome=%s rows=%d", label, attribute, got.OK, got.Value.Outcome, rows)
	}
	try("all-filled", "", nil, false)
	for _, field := range form.Fields {
		a := string(field.Attribute)
		try("empty", a, "", false)
		try("blank", a, " ", false)
		try("omitted", a, nil, true)
	}
	try("null", "school.student.score", nil, false)
	try("zero", "school.student.score", "0", false)
	try("not-a-number", "school.student.score", "x", false)
	try("not-a-number", "school.student.class_id", "x", false)
}
