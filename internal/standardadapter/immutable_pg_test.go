package standardadapter_test

import (
	"context"
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/database/persistence"
	"tei/internal/ir"
	"tei/internal/semantic"
	"tei/internal/standardadapter"
)

// declareImmutableCode adds one immutable, nullable text to a Data.
func declareImmutableCode(w *ir.World, data int, attribute core.CanonicalID) {
	w.Semantics[0].Data[data].Attributes = append(w.Semantics[0].Data[data].Attributes, semantic.Attribute{ID: attribute, TypeRef: "std.code", Immutable: true})
	w.Persistence[data].Columns = append(w.Persistence[data].Columns, persistence.ColumnMapping{
		Attribute: attribute, Column: "code", Storage: persistence.StorageVarchar, Nullability: persistence.Optional})
}

// The expectations are the rule the single-row save unit states: the same value
// is no change, a stored NULL may be set, any other value is refused.
func TestADetailSaveKeepsAnImmutableValue(t *testing.T) {
	const (
		code      = "school.enrollment.code"
		stored    = `SELECT string_agg(enrollment_id || ':' || status || ':' || coalesce(code::text, 'NULL') || '/' || revision, ' ' ORDER BY enrollment_id) || ' header/' || (SELECT revision FROM public.ver_courses WHERE course_id = 1) FROM public.ver_enrollments WHERE course_id = 1`
		other     = `SELECT e.course_id || ':' || e.status || '/' || e.revision || ' header/' || c.revision FROM public.ver_enrollments e JOIN public.ver_courses c USING (course_id) WHERE enrollment_id = 20`
		immutable = "immutable field changed"
		before    = "10:a:F1/3 11:b:NULL/3 header/3"
	)
	line := func(id int64, status string, value any) detailRow {
		row := enrollmentRow(id, status)
		row[code] = value
		return row
	}
	for _, test := range []struct {
		name, codeType string
		rows           []detailRow
		refusal        string
		writes         string // statements attempted, rolled back or not
		want           string // the stored rows after the save, or "" when nothing changes
	}{
		{"a row of another parent", "text", []detailRow{line(10, "a", "F1"), line(11, "b", nil), line(20, "z", "F1")}, "duplicate key", "1", before},
		{"another value", "text", []detailRow{line(10, "a", "ZZ"), line(11, "b", nil)}, immutable, "0", before},
		{"another value beside an allowed change", "text", []detailRow{line(10, "new", "ZZ"), line(11, "b", nil)}, immutable, "0", before},
		{"cleared", "text", []detailRow{line(10, "a", nil), line(11, "b", nil)}, immutable, "0", before},
		{"earlier changes are undone", "text", []detailRow{line(12, "c", "N1"), line(11, "new", nil), line(10, "a", "ZZ")}, immutable, "2", before},
		{"the same value", "text", []detailRow{line(10, "a", "F1"), line(11, "b", nil)}, "", "0", before},
		{"the same value beside a change", "text", []detailRow{line(10, "new", "F1"), line(11, "b", nil)}, "", "2", "10:new:F1/4 11:b:NULL/3 header/4"},
		{"a stored NULL is set", "text", []detailRow{line(10, "a", "F1"), line(11, "b", "F2")}, "", "2", "10:a:F1/3 11:b:F2/4 header/4"},
		{"an added row", "text", []detailRow{line(10, "a", "F1"), line(11, "b", nil), line(12, "c", "N1")}, "", "2", "10:a:F1/3 11:b:NULL/3 12:c:N1/1 header/4"},
		{"char(n) without its padding", "char(7)", []detailRow{line(10, "a", "F1"), line(11, "b", nil)}, "", "0", before},
		{"char(n) with its padding", "char(7)", []detailRow{line(10, "a", "F1     "), line(11, "b", nil)}, "", "0", before},
		{"the same date", "date", []detailRow{line(10, "a", "2026-12-01"), line(11, "b", nil)}, "", "0", ""},
		{"another date", "date", []detailRow{line(10, "a", "2026-12-02"), line(11, "b", nil)}, immutable, "0", ""},
		{"the same moment at another offset", "timestamptz", []detailRow{line(10, "a", "2026-12-01T09:00:00+09:00"), line(11, "b", nil)}, "", "0", ""},
		{"another moment", "timestamptz", []detailRow{line(10, "a", "2026-12-01T09:00:00Z"), line(11, "b", nil)}, immutable, "0", ""},
		{"the same decimal with another scale", "numeric(12,2)", []detailRow{line(10, "a", "1.5"), line(11, "b", nil)}, "", "0", ""},
		{"another decimal", "numeric(12,2)", []detailRow{line(10, "a", "1.51"), line(11, "b", nil)}, immutable, "0", ""},
		{"another char(n)", "char(7)", []detailRow{line(10, "a", "ZZ"), line(11, "b", nil)}, immutable, "0", before},
	} {
		t.Run(test.name, func(t *testing.T) {
			storage, seed := persistence.StorageVarchar, "F1"
			switch test.codeType {
			case "date":
				storage, seed = persistence.StorageDate, "2026-12-01"
			case "timestamptz":
				storage, seed = persistence.StorageDateTimeTZ, "2026-12-01T00:00:00Z"
			case "numeric(12,2)":
				storage, seed = persistence.StorageDecimal, "1.50"
			}
			db, read := openDeclaredVersionDatabase(t,
				`CREATE TABLE public.ver_courses (course_id bigint PRIMARY KEY, course_name text, revision bigint NOT NULL)`,
				`CREATE TABLE public.ver_enrollments (enrollment_id bigint PRIMARY KEY, course_id bigint NOT NULL REFERENCES public.ver_courses, student_id bigint NOT NULL, status text NOT NULL, revision bigint NOT NULL, code `+test.codeType+`)`,
				`INSERT INTO public.ver_courses VALUES (1, 'Algebra', 3), (2, 'Biology', 3)`,
				`INSERT INTO public.ver_enrollments VALUES (10, 1, 500, 'a', 3, '`+seed+`'), (11, 1, 500, 'b', 3, NULL), (20, 2, 500, 'z', 3, '`+seed+`')`,
				// A sequence keeps counting when the transaction is rolled back.
				`CREATE SEQUENCE public.ver_writes OWNED BY public.ver_courses.course_id`,
				`CREATE OR REPLACE FUNCTION public.ver_count() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN PERFORM nextval('public.ver_writes'); RETURN coalesce(NEW, OLD); END $$`,
				`CREATE TRIGGER ver_count BEFORE INSERT OR UPDATE OR DELETE ON public.ver_courses FOR EACH ROW EXECUTE FUNCTION public.ver_count()`,
				`CREATE TRIGGER ver_count BEFORE INSERT OR UPDATE OR DELETE ON public.ver_enrollments FOR EACH ROW EXECUTE FUNCTION public.ver_count()`)
			w := collectionWorld()
			w.Persistence[0].Table, w.Persistence[1].Table = "ver_courses", "ver_enrollments"
			declareRevision(&w, 0, courseRevision, true)
			declareRevision(&w, 1, enrollmentRevision, true)
			declareImmutableCode(&w, 1, code)
			column := &w.Persistence[1].Columns[len(w.Persistence[1].Columns)-1]
			column.Storage = storage
			adapter, err := standardadapter.NewCollection(w, db, standardadapter.PostgresDialect(), "school_core")
			if err != nil {
				t.Fatal(err)
			}
			adapter.OutcomeWords = standardadapter.Outcomes{Updated: "saved", Conflict: "conflict"}
			digest, err := adapter.StoredDigest(context.Background(), "school.enrollment.save_all_direct", int64(1))
			if err != nil {
				t.Fatal(err)
			}
			if test.want == "" { // unchanged; the text of a moment depends on the session
				test.want = read(stored)
			}
			input := detailInput(digest, test.rows)
			input["expectedVersion"] = int64(3)
			result, err := adapter.Invoke(context.Background(), "school.enrollment.save_all_direct", input)
			if test.refusal == "" && (err != nil || result.Outcome != "saved") || test.refusal != "" && (err == nil || !strings.Contains(err.Error(), test.refusal)) {
				t.Errorf("outcome=%q err=%v, want refusal %q", result.Outcome, err, test.refusal)
			}
			if got := read(other); got != "2:z/3 header/3" {
				t.Errorf("the other parent's row=%q", got)
			}
			if got := read(stored); got != test.want {
				t.Errorf("stored=%q, want %q", got, test.want)
			}
			if got := read(`SELECT CASE WHEN is_called THEN last_value ELSE 0 END::text FROM public.ver_writes`); got != test.writes {
				t.Errorf("attempted writes=%s, want %s", got, test.writes)
			}
		})
	}
}

func TestASingleRowUpdateRefusesAnImmutableAttribute(t *testing.T) {
	const code, stored = "school.student.code", `SELECT string_agg(student_id || ':' || score || ':' || coalesce(code, 'NULL'), ' ' ORDER BY student_id) FROM public.ver_students`
	db, read := openDeclaredVersionDatabase(t,
		`CREATE TABLE public.ver_students (student_id bigint PRIMARY KEY, full_name text NOT NULL, score bigint, code text)`,
		`INSERT INTO public.ver_students VALUES (1, 'Ada', 50, 'F1')`)
	w := pgTestWorld()
	w.Persistence[0].Table = "public.ver_students"
	declareImmutableCode(&w, 0, code)
	w.Databases[0].Contracts[0].Writes = append(w.Databases[0].Contracts[0].Writes, code)
	adapter, err := standardadapter.New(w, db, standardadapter.PostgresDialect(), "school_core")
	if err != nil {
		t.Fatal(err)
	}
	for _, write := range []struct {
		capability core.CanonicalID
		input      map[string]any
		refused    bool
		want       string
	}{
		{"school.student.save", map[string]any{"school.student.student_id": int64(1), "school.student.score": int64(70), code: "ZZ", "expected:school.student.score": int64(50), "expected:" + code: "F1"}, true, "1:50:F1"},
		{"school.student.save", map[string]any{"school.student.student_id": int64(1), "school.student.score": int64(70), "expected:school.student.score": int64(50)}, false, "1:70:F1"},
		{"school.student.register", map[string]any{"school.student.student_id": int64(2), "school.student.full_name": "Bob", "school.student.score": int64(60), code: "N1"}, false, "1:70:F1 2:60:N1"},
	} {
		if _, err := adapter.Invoke(context.Background(), write.capability, write.input); (err != nil) != write.refused {
			t.Errorf("%v: err=%v, want refused=%v", write.input, err, write.refused)
		}
		if got := read(stored); got != write.want {
			t.Errorf("stored=%q, want %q", got, write.want)
		}
	}
}
