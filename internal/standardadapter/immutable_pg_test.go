package standardadapter_test

import (
	"context"
	"errors"
	"testing"

	"tei/internal/core"
	"tei/internal/database/persistence"
	"tei/internal/ir"
	"tei/internal/saveunit"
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
		code   = "school.enrollment.code"
		stored = `SELECT string_agg(enrollment_id || ':' || status || ':' || coalesce(code::text, 'NULL') || '/' || revision, ' ' ORDER BY enrollment_id) || ' header/' || (SELECT revision FROM public.ver_courses) FROM public.ver_enrollments`
		before = "10:a:F1/3 11:b:NULL/3 header/3"
	)
	line := func(id int64, status string, value any) detailRow {
		row := enrollmentRow(id, status)
		row[code] = value
		return row
	}
	for _, test := range []struct {
		name, codeType string
		rows           []detailRow
		refused        bool
		want           string
	}{
		{"another value", "text", []detailRow{line(10, "a", "ZZ"), line(11, "b", nil)}, true, before},
		{"another value beside an allowed change", "text", []detailRow{line(10, "new", "ZZ"), line(11, "b", nil)}, true, before},
		{"cleared", "text", []detailRow{line(10, "a", nil), line(11, "b", nil)}, true, before},
		{"earlier changes are undone", "text", []detailRow{line(12, "c", "N1"), line(11, "new", nil), line(10, "a", "ZZ")}, true, before},
		{"the same value", "text", []detailRow{line(10, "a", "F1"), line(11, "b", nil)}, false, before},
		{"the same value beside a change", "text", []detailRow{line(10, "new", "F1"), line(11, "b", nil)}, false, "10:new:F1/4 11:b:NULL/3 header/4"},
		{"a stored NULL is set", "text", []detailRow{line(10, "a", "F1"), line(11, "b", "F2")}, false, "10:a:F1/3 11:b:F2/4 header/4"},
		{"an added row", "text", []detailRow{line(10, "a", "F1"), line(11, "b", nil), line(12, "c", "N1")}, false, "10:a:F1/3 11:b:NULL/3 12:c:N1/1 header/4"},
		{"char(n) without its padding", "char(7)", []detailRow{line(10, "a", "F1"), line(11, "b", nil)}, false, before},
		{"char(n) with its padding", "char(7)", []detailRow{line(10, "a", "F1     "), line(11, "b", nil)}, false, before},
		{"another char(n)", "char(7)", []detailRow{line(10, "a", "ZZ"), line(11, "b", nil)}, true, before},
	} {
		t.Run(test.name, func(t *testing.T) {
			db, read := openDeclaredVersionDatabase(t,
				`CREATE TABLE public.ver_courses (course_id bigint PRIMARY KEY, course_name text, revision bigint NOT NULL)`,
				`CREATE TABLE public.ver_enrollments (enrollment_id bigint PRIMARY KEY, course_id bigint NOT NULL REFERENCES public.ver_courses, student_id bigint NOT NULL, status text NOT NULL, revision bigint NOT NULL, code `+test.codeType+`)`,
				`INSERT INTO public.ver_courses VALUES (1, 'Algebra', 3)`,
				`INSERT INTO public.ver_enrollments VALUES (10, 1, 500, 'a', 3, 'F1'), (11, 1, 500, 'b', 3, NULL)`)
			w := collectionWorld()
			w.Persistence[0].Table, w.Persistence[1].Table = "ver_courses", "ver_enrollments"
			declareRevision(&w, 0, courseRevision, true)
			declareRevision(&w, 1, enrollmentRevision, true)
			declareImmutableCode(&w, 1, code)
			adapter, err := standardadapter.NewCollection(w, db, standardadapter.PostgresDialect(), "school_core")
			if err != nil {
				t.Fatal(err)
			}
			adapter.OutcomeWords = standardadapter.Outcomes{Updated: "saved", Conflict: "conflict"}
			digest, err := adapter.StoredDigest(context.Background(), "school.enrollment.save_all_direct", int64(1))
			if err != nil {
				t.Fatal(err)
			}
			result, err := adapter.Invoke(context.Background(), "school.enrollment.save_all_direct", detailInput(digest, test.rows))
			var changed *saveunit.UnchangedField
			if errors.As(err, &changed) != test.refused || (err == nil) == test.refused || (!test.refused && result.Outcome != "saved") {
				t.Errorf("outcome=%q err=%v, want refused=%v", result.Outcome, err, test.refused)
			}
			if got := read(stored); got != test.want {
				t.Errorf("stored=%q, want %q", got, test.want)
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
		{"school.student.save", map[string]any{"school.student.student_id": int64(1), "school.student.score": int64(70), code: "ZZ"}, true, "1:50:F1"},
		{"school.student.save", map[string]any{"school.student.student_id": int64(1), "school.student.score": int64(70)}, false, "1:70:F1"},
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
