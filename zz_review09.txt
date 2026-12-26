package standardadapter_test

// Review only (not for merge). What a caller may write once a stored moment
// before year 1 is compared instead of refused.

import (
	"context"
	"database/sql"
	"os"
	"testing"
	"time"

	"tei/internal/core"
	"tei/internal/database/persistence"
	"tei/internal/semantic"
	"tei/internal/standardadapter"
)

func TestReview09SingleRowMoment(t *testing.T) {
	const seen = "school.student.seen"
	utc := time.UTC
	for _, c := range []struct {
		name  string
		seed  string
		value any
	}{
		{"in range, typed", "2026-12-01T00:00:00Z", time.Date(2026, 12, 1, 0, 0, 0, 0, utc)},
		{"year 0, typed", "0001-01-01T00:00:00+09:00", time.Date(0, 12, 31, 15, 0, 0, 0, utc)},
		{"year 0, text", "0001-01-01T00:00:00+09:00", "0000-12-31T15:00:00Z"},
		{"year 0 by offset, text", "0001-01-01T00:00:00+09:00", "0001-01-01T00:00:00+09:00"},
		{"year -1, typed", "0002-06-01 00:00:00+00 BC", time.Date(-1, 6, 1, 0, 0, 0, 0, utc)},
		{"year 10000, typed", "9999-12-31T23:59:59-09:00", time.Date(10000, 1, 1, 8, 59, 59, 0, utc)},
		{"last second of 9999, typed", "9999-12-31T23:59:59Z", time.Date(9999, 12, 31, 23, 59, 59, 0, utc)},
	} {
		db, read := openDeclaredVersionDatabase(t,
			`CREATE TABLE public.ver_students (student_id bigint PRIMARY KEY, full_name text NOT NULL, score bigint, seen timestamptz)`)
		w := pgTestWorld()
		w.Persistence[0].Table = "public.ver_students"
		w.Semantics[0].Data[0].Attributes = append(w.Semantics[0].Data[0].Attributes, semantic.Attribute{ID: seen, TypeRef: "std.datetime"})
		w.Persistence[0].Columns = append(w.Persistence[0].Columns, persistence.ColumnMapping{Attribute: seen, Column: "seen", Storage: persistence.StorageDateTimeTZ, Nullability: persistence.Optional})
		w.Databases[0].Contracts[0].Writes = append(w.Databases[0].Contracts[0].Writes, seen)
		adapter, err := standardadapter.New(w, db, standardadapter.PostgresDialect(), "school_core")
		if err != nil {
			t.Fatal(err)
		}
		const id, score, name = "school.student.student_id", "school.student.score", "school.student.full_name"
		row := func(key string) string {
			return read(`SELECT coalesce((SELECT score || ' [' || coalesce(to_char(seen AT TIME ZONE 'UTC', 'YYYY-MM-DD HH24:MI:SS BC'), 'NULL') || ']' FROM public.ver_students WHERE student_id = ` + key + `), 'no row')`)
		}
		for _, op := range []struct {
			name, key  string
			capability core.CanonicalID
			input      map[string]any
			seed       string
		}{
			{"create", "2", "school.student.register", map[string]any{id: int64(2), name: "B", score: int64(1), seen: c.value}, "2026-12-01T00:00:00Z"},
			{"update names it", "1", "school.student.save", map[string]any{id: int64(1), score: int64(70), seen: c.value}, "2026-12-01T00:00:00Z"},
			{"expected names it", "1", "school.student.save", map[string]any{id: int64(1), score: int64(70), "expected:" + seen: c.value}, c.seed},
			{"not named", "1", "school.student.save", map[string]any{id: int64(1), score: int64(70)}, c.seed},
			{"stated NULL", "1", "school.student.save", map[string]any{id: int64(1), score: int64(70), seen: nil}, c.seed},
		} {
			if _, err := db.Exec(`TRUNCATE public.ver_students; INSERT INTO public.ver_students VALUES (1, 'A', 50, '` + op.seed + `')`); err != nil {
				t.Fatal(err)
			}
			result, err := adapter.Invoke(context.Background(), op.capability, op.input)
			t.Logf("RESULT row | %s | %s | %s | outcome=%q err=%v", c.name, op.name, row(op.key), result.Outcome, err)
		}
	}
}

func TestReview09DetailSetMoment(t *testing.T) {
	const code = "school.enrollment.code"
	utc := time.UTC
	for _, c := range []struct {
		name, seed string
		value      any
	}{
		{"in range, typed", "2026-12-01T00:00:00Z", time.Date(2026, 12, 1, 0, 0, 0, 0, utc)},
		{"year 0, typed", "0001-01-01T00:00:00+09:00", time.Date(0, 12, 31, 15, 0, 0, 0, utc)},
		{"year 0, text", "0001-01-01T00:00:00+09:00", "0000-12-31T15:00:00Z"},
		{"last second of 9999, text", "9999-12-31T23:59:59Z", "9999-12-31T23:59:59Z"},
	} {
		for _, host := range []bool{false, true} {
			for _, immutable := range []bool{false, true} {
				db, read := openDeclaredVersionDatabase(t,
					`CREATE TABLE public.ver_courses (course_id bigint PRIMARY KEY, course_name text, revision bigint NOT NULL)`,
					`CREATE TABLE public.ver_enrollments (enrollment_id bigint PRIMARY KEY, course_id bigint NOT NULL REFERENCES public.ver_courses, student_id bigint NOT NULL, status text NOT NULL, revision bigint NOT NULL, code timestamptz)`,
					`INSERT INTO public.ver_courses VALUES (1, 'Algebra', 3)`,
					`INSERT INTO public.ver_enrollments VALUES (10, 1, 500, 'a', 3, '`+c.seed+`')`)
				if host { // the reference Host's protocol, in a session east of UTC
					var err error
					if db, err = sql.Open("pgx", os.Getenv("TEI_ADAPTER_PG_DSN")+"&default_query_exec_mode=simple_protocol&TimeZone=Asia/Tokyo"); err != nil {
						t.Fatal(err)
					}
					defer db.Close()
				}
				w := collectionWorld()
				w.Persistence[0].Table, w.Persistence[1].Table = "ver_courses", "ver_enrollments"
				declareRevision(&w, 0, courseRevision, true)
				declareRevision(&w, 1, enrollmentRevision, true)
				declareImmutableCode(&w, 1, code)
				attributes := w.Semantics[0].Data[1].Attributes
				attributes[len(attributes)-1].Immutable = immutable
				w.Persistence[1].Columns[len(w.Persistence[1].Columns)-1].Storage = persistence.StorageDateTimeTZ
				adapter, err := standardadapter.NewCollection(w, db, standardadapter.PostgresDialect(), "school_core")
				if err != nil {
					t.Fatal(err)
				}
				adapter.OutcomeWords = standardadapter.Outcomes{Updated: "saved", Conflict: "conflict"}
				label := c.name + map[bool]string{false: " | binary", true: " | text protocol +09"}[host] + map[bool]string{false: " | mutable", true: " | immutable"}[immutable]
				digest, err := adapter.StoredDigest(context.Background(), "school.enrollment.save_all_direct", int64(1))
				if err != nil {
					t.Logf("RESULT set | %s | the read is refused: %v", label, err)
					continue
				}
				row := enrollmentRow(10, "new")
				row[code] = c.value
				result, err := adapter.Invoke(context.Background(), "school.enrollment.save_all_direct", detailInput(digest, []detailRow{row}))
				t.Logf("RESULT set | %s | %s | outcome=%q err=%v", label, read(`SELECT status || ' [' || to_char(code AT TIME ZONE 'UTC', 'YYYY-MM-DD HH24:MI:SS BC') || '] v' || revision FROM public.ver_enrollments`), result.Outcome, err)
			}
		}
	}
}
