package standardadapter_test

import (
	"context"
	"database/sql"
	"os"
	"testing"

	"tei/internal/core"
	"tei/internal/database/persistence"
	"tei/internal/ir"
	"tei/internal/receiptjournal"
	"tei/internal/saveunit"
	"tei/internal/semantic"
	"tei/internal/standardadapter"
)

// The expectations here are written from persistence.Mapping.VersionAttribute:
// the writer compares the version and advances it, and a caller never writes it.
// A reader of the old version is the save unit, the other writer of these rows.

type declaredVersionWorld struct{ ir.World }

func (w declaredVersionWorld) Semantics() []semantic.Namespace { return w.World.Semantics }

const (
	courseRevision     = core.CanonicalID("school.course.revision")
	enrollmentRevision = core.CanonicalID("school.enrollment.revision")
	studentRevision    = core.CanonicalID("school.student.revision")
)

func openDeclaredVersionDatabase(t *testing.T, ddl ...string) (*sql.DB, func(string) string) {
	t.Helper()
	dsn := os.Getenv("TEI_ADAPTER_PG_DSN")
	if dsn == "" {
		t.Skip("real PostgreSQL evidence unavailable: TEI_ADAPTER_PG_DSN unset")
	}
	if os.Getenv("TEI_ADAPTER_PG_CONFIRM_ISOLATED") != "tei_adapter_e2e" {
		t.Fatal("refusing to create tables without the explicit disposable database confirmation")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	drop := `DROP TABLE IF EXISTS public.ver_enrollments, public.ver_courses, public.ver_students`
	t.Cleanup(func() { _, _ = db.Exec(drop); db.Close() })
	for _, statement := range append([]string{drop}, ddl...) {
		if _, err := db.Exec(statement); err != nil {
			t.Fatalf("%s: %v", statement, err)
		}
	}
	return db, func(query string) (text string) {
		t.Helper()
		if err := db.QueryRow(query).Scan(&text); err != nil {
			t.Fatalf("%s: %v", query, err)
		}
		return text
	}
}

// declareRevision adds the version to one mapping, or only its plain column.
func declareRevision(w *ir.World, data int, attribute core.CanonicalID, declared bool) {
	w.Semantics[0].Data[data].Attributes = append(w.Semantics[0].Data[data].Attributes, semantic.Attribute{ID: attribute, TypeRef: "std.integer"})
	w.Persistence[data].Columns = append(w.Persistence[data].Columns, persistence.ColumnMapping{
		Attribute: attribute, Column: "revision", Storage: persistence.StorageInt64, Nullability: persistence.Required})
	if declared {
		w.Persistence[data].VersionAttribute = attribute
	}
}

// updateFromVersion3 is another writer who read version 3 of the row.
func updateFromVersion3(t *testing.T, db *sql.DB, w ir.World, mapping persistence.Mapping, key string, field core.CanonicalID) error {
	t.Helper()
	world := declaredVersionWorld{w}
	store, err := saveunit.NewPostgresStore(db, world, []saveunit.PostgresStoreMapping{{
		Mapping: mapping, Key: []saveunit.KeyPart{{Label: "id", Attribute: mapping.PrimaryKey[0]}}}})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	tx, err := store.UnitOfWork().Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	read, value := "3", "STALE"
	if _, _, err = store.ApplyChanges(ctx, &saveunit.SaveUnit{World: world, Changes: []saveunit.EntityChange{{
		Data: mapping.SemanticData, Kind: saveunit.ChangeKindUpdate, Key: "id=" + key, ExpectedVersion: &read,
		Fields: saveunit.PatchSet{string(field): {Value: &value}}}}}, tx); err != nil {
		_ = tx.Rollback(ctx)
		return err
	}
	return tx.Commit(ctx)
}

type detailRow = map[string]any

func enrollmentRow(id int64, status string, revision ...any) detailRow {
	row := detailRow{"school.enrollment.enrollment_id": id, "school.enrollment.student_id": int64(500), "school.enrollment.status": status}
	for _, value := range revision {
		row[string(enrollmentRevision)] = value
	}
	return row
}

func TestADetailSaveAdvancesTheDeclaredVersions(t *testing.T) {
	const (
		header = `SELECT revision::text FROM public.ver_courses WHERE course_id = 1`
		detail = `SELECT string_agg(enrollment_id || ':' || status || '/' || revision, ' ' ORDER BY enrollment_id) FROM public.ver_enrollments`
	)
	for _, test := range []struct {
		name                       string
		headerVersion, rowVersion  bool
		staleDigest                bool
		read                       any // the header version stated; nil: 3, the stored one
		rows                       []detailRow
		wantOutcome                string // empty: the save fails
		wantHeader, wantDetail     string
		staleHeaderMustBeRefused   bool
		staleDetail10MustBeRefused bool
	}{
		{name: "a changed row advances the parent", headerVersion: true, rows: []detailRow{enrollmentRow(10, "new", int64(3)), enrollmentRow(11, "b", int64(3))},
			wantOutcome: "saved", wantHeader: "4", wantDetail: "10:new/3 11:b/3", staleHeaderMustBeRefused: true},
		{name: "an added row advances the parent", headerVersion: true, rows: []detailRow{enrollmentRow(10, "a", int64(3)), enrollmentRow(11, "b", int64(3)), enrollmentRow(12, "c", int64(3))},
			wantOutcome: "saved", wantHeader: "4", wantDetail: "10:a/3 11:b/3 12:c/3", staleHeaderMustBeRefused: true},
		{name: "a removed row advances the parent", headerVersion: true, rows: []detailRow{enrollmentRow(10, "a", int64(3))},
			wantOutcome: "saved", wantHeader: "4", wantDetail: "10:a/3", staleHeaderMustBeRefused: true},
		{name: "an unchanged set advances nothing", headerVersion: true, rowVersion: true, rows: []detailRow{enrollmentRow(10, "a", int64(3)), enrollmentRow(11, "b", int64(3))},
			wantOutcome: "saved", wantHeader: "3", wantDetail: "10:a/3 11:b/3"},
		{name: "a conflict advances nothing", headerVersion: true, rowVersion: true, staleDigest: true, rows: []detailRow{enrollmentRow(10, "new", int64(3))},
			wantOutcome: "conflict", wantHeader: "3", wantDetail: "10:a/3 11:b/3"},
		{name: "a header changed after the read is a conflict", headerVersion: true, rowVersion: true, read: "2", rows: []detailRow{enrollmentRow(10, "new", int64(3))},
			wantOutcome: "conflict", wantHeader: "3", wantDetail: "10:a/3 11:b/3"},
		{name: "an unchanged set still needs the header that was read", headerVersion: true, read: int64(2), rows: []detailRow{enrollmentRow(10, "a", int64(3)), enrollmentRow(11, "b", int64(3))},
			wantOutcome: "conflict", wantHeader: "3", wantDetail: "10:a/3 11:b/3"},
		{name: "a save that does not state the header version is refused", headerVersion: true, read: "unstated", rows: []detailRow{enrollmentRow(10, "new", int64(3))},
			wantHeader: "3", wantDetail: "10:a/3 11:b/3"},
		{name: "a header version that is not an integer is refused", headerVersion: true, read: "three", rows: []detailRow{enrollmentRow(10, "new", int64(3))},
			wantHeader: "3", wantDetail: "10:a/3 11:b/3"},
		{name: "a failed save advances nothing", headerVersion: true, rowVersion: true, rows: []detailRow{enrollmentRow(10, "new", int64(3)), enrollmentRow(12, "forbidden")},
			wantHeader: "3", wantDetail: "10:a/3 11:b/3"},
		{name: "each changed row advances its own version", rowVersion: true, rows: []detailRow{enrollmentRow(10, "new", int64(3)), enrollmentRow(11, "b", int64(3))},
			wantOutcome: "saved", wantHeader: "3", wantDetail: "10:new/4 11:b/3", staleDetail10MustBeRefused: true},
		{name: "a version sent back never becomes the stored one", rowVersion: true, rows: []detailRow{enrollmentRow(10, "new", int64(1)), enrollmentRow(11, "b", int64(9))},
			wantOutcome: "saved", wantHeader: "3", wantDetail: "10:new/4 11:b/3", staleDetail10MustBeRefused: true},
		{name: "an added row starts at one", rowVersion: true, rows: []detailRow{enrollmentRow(10, "a"), enrollmentRow(11, "b"), enrollmentRow(12, "c"), enrollmentRow(13, "d", int64(9))},
			wantOutcome: "saved", wantHeader: "3", wantDetail: "10:a/3 11:b/3 12:c/1 13:d/1"},
		{name: "no declared version is written as before", rows: []detailRow{enrollmentRow(10, "new", int64(7)), enrollmentRow(11, "b", int64(3))},
			wantOutcome: "saved", wantHeader: "3", wantDetail: "10:new/7 11:b/3"},
	} {
		t.Run(test.name, func(t *testing.T) {
			db, read := openDeclaredVersionDatabase(t,
				`CREATE TABLE public.ver_courses (course_id bigint PRIMARY KEY, course_name text, revision bigint NOT NULL)`,
				`CREATE TABLE public.ver_enrollments (enrollment_id bigint PRIMARY KEY, course_id bigint NOT NULL REFERENCES public.ver_courses, student_id bigint NOT NULL, status text NOT NULL CHECK (status <> 'forbidden'), revision bigint NOT NULL)`,
				`INSERT INTO public.ver_courses VALUES (1, 'Algebra', 3)`,
				`INSERT INTO public.ver_enrollments VALUES (10, 1, 500, 'a', 3), (11, 1, 500, 'b', 3)`)
			w := collectionWorld()
			w.Persistence[0].Table, w.Persistence[1].Table = "ver_courses", "ver_enrollments"
			declareRevision(&w, 0, courseRevision, test.headerVersion)
			declareRevision(&w, 1, enrollmentRevision, test.rowVersion)
			adapter, err := standardadapter.NewCollection(w, db, standardadapter.PostgresDialect(), "school_core")
			if err != nil {
				t.Fatal(err)
			}
			adapter.OutcomeWords = standardadapter.Outcomes{Updated: "saved", Conflict: "conflict"}
			digest, err := adapter.StoredDigest(context.Background(), "school.enrollment.save_all_direct", int64(1))
			if err != nil {
				t.Fatal(err)
			}
			if test.staleDigest {
				digest = "read-before-another-save"
			}
			input := detailInput(digest, test.rows)
			if test.read == nil {
				test.read = int64(3)
			}
			if test.headerVersion && test.read != "unstated" {
				input["expectedVersion"] = test.read
			}
			result, err := adapter.Invoke(context.Background(), "school.enrollment.save_all_direct", input)
			if (err != nil) != (test.wantOutcome == "") || string(result.Outcome) != test.wantOutcome {
				t.Fatalf("outcome=%q err=%v, want %q", result.Outcome, err, test.wantOutcome)
			}
			if got := read(header); got != test.wantHeader {
				t.Errorf("parent version=%s, want %s", got, test.wantHeader)
			}
			if got := read(detail); got != test.wantDetail {
				t.Errorf("detail rows=%q, want %q", got, test.wantDetail)
			}
			if test.staleHeaderMustBeRefused && updateFromVersion3(t, db, w, w.Persistence[0], "1", "school.course.course_name") == nil {
				t.Error("a reader of the old parent version overwrote it after the detail save")
			}
			if test.staleDetail10MustBeRefused && updateFromVersion3(t, db, w, w.Persistence[1], "10", "school.enrollment.status") == nil {
				t.Error("a reader of the old row version overwrote the saved row")
			}
		})
	}
	t.Run("a repeated request answers its first result after the version advanced", func(t *testing.T) {
		db, read := openDeclaredVersionDatabase(t,
			`CREATE TABLE public.ver_courses (course_id bigint PRIMARY KEY, course_name text, revision bigint NOT NULL)`,
			`CREATE TABLE public.ver_enrollments (enrollment_id bigint PRIMARY KEY, course_id bigint NOT NULL, student_id bigint NOT NULL, status text NOT NULL, revision bigint NOT NULL)`,
			`INSERT INTO public.ver_courses VALUES (1, 'Algebra', 3)`,
			`INSERT INTO public.ver_enrollments VALUES (10, 1, 500, 'a', 3)`)
		receipts, err := receiptjournal.New("public.ver_receipts")
		if err != nil {
			t.Fatal(err)
		}
		drop := func() { _, _ = db.Exec(`DROP TABLE IF EXISTS public.ver_receipts`) }
		drop()
		t.Cleanup(drop)
		if _, err := db.Exec(receipts.DDL()); err != nil {
			t.Fatal(err)
		}
		w := collectionWorld()
		w.Semantics[0].Capabilities[0].Receipt = semantic.ReceiptRequired
		w.Persistence[0].Table, w.Persistence[1].Table = "ver_courses", "ver_enrollments"
		declareRevision(&w, 0, courseRevision, true)
		declareRevision(&w, 1, enrollmentRevision, true)
		adapter, err := standardadapter.NewCollection(w, db, standardadapter.PostgresDialect(), "school_core")
		if err != nil {
			t.Fatal(err)
		}
		adapter.OutcomeWords, adapter.Receipts = standardadapter.Outcomes{Updated: "saved", Conflict: "conflict"}, receipts
		digest, err := adapter.StoredDigest(context.Background(), "school.enrollment.save_all_direct", int64(1))
		if err != nil {
			t.Fatal(err)
		}
		for _, send := range []struct {
			version int64
			want    string
		}{{3, "saved"}, {3, "saved"}, {4, "conflict"}} { // the last is another request under the same identity
			input := detailInput(digest, []detailRow{enrollmentRow(10, "new", int64(3))})
			input["expectedVersion"], input["operation_id"] = send.version, "op-1"
			result, err := adapter.Invoke(context.Background(), "school.enrollment.save_all_direct", input)
			if err != nil || string(result.Outcome) != send.want {
				t.Fatalf("version %d: outcome=%q err=%v, want %q", send.version, result.Outcome, err, send.want)
			}
			if got := read(header); got != "4" {
				t.Fatalf("parent version=%s, want 4", got)
			}
		}
	})
}

func TestASingleRowWriteOwnsTheDeclaredVersion(t *testing.T) {
	const stored = `SELECT coalesce(string_agg(student_id || ':' || full_name || ':' || score || '/' || revision, ' ' ORDER BY student_id), '') FROM public.ver_students`
	type write struct {
		capability  core.CanonicalID
		input       map[string]any
		wantOutcome string // empty: refused before it runs
		wantStored  string
	}
	save := func(outcome, want string, input map[string]any) write {
		input["school.student.student_id"] = int64(1)
		return write{"school.student.save", input, outcome, want}
	}
	register := func(outcome, want string, extra map[string]any) write {
		input := map[string]any{"school.student.student_id": int64(2), "school.student.full_name": "Bob", "school.student.score": int64(60)}
		for name, value := range extra {
			input[name] = value
		}
		return write{"school.student.register", input, outcome, want}
	}
	const score, revision, expected = "school.student.score", string(studentRevision), "expectedVersion"
	for _, test := range []struct {
		name     string
		declared bool
		adjust   func(*persistence.Mapping)
		before   func(*testing.T, *sql.DB)
		writes   []write
	}{
		{name: "the version read is compared and advanced once", declared: true, writes: []write{
			save("updated", "1:Ada:70/4", map[string]any{score: int64(70), expected: int64(3)}),
			save("conflict", "1:Ada:70/4", map[string]any{score: int64(80), expected: int64(3)}),
			save("updated", "1:Ada:80/5", map[string]any{score: int64(80), expected: "4"}),
		}},
		{name: "an update that changes nothing keeps the version", declared: true, writes: []write{
			save("updated", "1:Ada:50/3", map[string]any{score: int64(50), expected: int64(3)}),
			save("updated", "1:Ada:50/3", map[string]any{score: "50", expected: int64(3)}),
			save("conflict", "1:Ada:50/3", map[string]any{score: int64(50), expected: int64(2)}),
			save("updated", "1:Ada:51/4", map[string]any{score: int64(51), expected: int64(3)}),
		}},
		{name: "a versioned row read as null uses IS NULL and advances once", declared: true,
			before: func(t *testing.T, db *sql.DB) {
				if _, err := db.Exec(`UPDATE public.ver_students SET score = NULL WHERE student_id = 1`); err != nil {
					t.Fatal(err)
				}
			},
			writes: []write{
				save("updated", "1:Ada:70/4", map[string]any{score: int64(70), "expected:" + score: nil, expected: int64(3)}),
			}},
		{name: "an update that states no version is refused", declared: true, writes: []write{
			save("", "1:Ada:50/3", map[string]any{score: int64(70)}),
			save("", "1:Ada:50/3", map[string]any{score: int64(70), expected: nil}),
			save("", "1:Ada:50/3", map[string]any{score: int64(70), expected: "three"}),
		}},
		{name: "a version sent as a new value is refused", declared: true, writes: []write{
			save("", "1:Ada:50/3", map[string]any{score: int64(70), expected: int64(3), revision: int64(9)}),
			register("", "1:Ada:50/3", map[string]any{revision: int64(9)}),
		}},
		{name: "a created row starts at one", declared: true, writes: []write{
			register("created", "1:Ada:50/3 2:Bob:60/1", nil),
		}},
		{name: "a version that is not a required integer is refused", declared: true,
			adjust: func(mapping *persistence.Mapping) {
				mapping.Columns[len(mapping.Columns)-1].Nullability = persistence.Optional
			},
			writes: []write{
				save("", "1:Ada:50/3", map[string]any{score: int64(70), expected: int64(3)}),
				register("", "1:Ada:50/3", nil),
			}},
		{name: "no declared version is written as before", writes: []write{
			save("updated", "1:Ada:70/3", map[string]any{score: int64(70), "expected:" + score: int64(50)}),
			register("created", "1:Ada:70/3 2:Bob:60/9", map[string]any{revision: int64(9)}),
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			db, read := openDeclaredVersionDatabase(t,
				`CREATE TABLE public.ver_students (student_id bigint PRIMARY KEY, full_name text NOT NULL, score bigint, revision bigint NOT NULL)`,
				`INSERT INTO public.ver_students VALUES (1, 'Ada', 50, 3)`)
			if test.before != nil {
				test.before(t, db)
			}
			w := pgTestWorld()
			w.Persistence[0].Table = "public.ver_students"
			declareRevision(&w, 0, studentRevision, test.declared)
			if test.adjust != nil {
				test.adjust(&w.Persistence[0])
			}
			adapter, err := standardadapter.New(w, db, standardadapter.PostgresDialect(), "school_core")
			if err != nil {
				t.Fatal(err)
			}
			for i, write := range test.writes {
				result, err := adapter.Invoke(context.Background(), write.capability, write.input)
				if (err != nil) != (write.wantOutcome == "") || string(result.Outcome) != write.wantOutcome {
					t.Errorf("write %d: outcome=%q err=%v, want %q", i+1, result.Outcome, err, write.wantOutcome)
				}
				if got := read(stored); got != write.wantStored {
					t.Errorf("write %d: stored=%q, want %q", i+1, got, write.wantStored)
				}
			}
		})
	}
}
