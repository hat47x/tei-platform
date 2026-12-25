package standardadapter_test

// Review only (not for merge). A detail row that was stored before a stricter
// value rule, saved again while only another column of the row changes.

import (
	"context"
	"testing"

	"tei/internal/core"
	"tei/internal/database/persistence"
	"tei/internal/operations"
	"tei/internal/standardadapter"
)

func TestReview09SavingBesideAnOldValue(t *testing.T) {
	const code = "school.enrollment.code"
	five, precision, scale := 5, 12, 3
	varchar, moment, decimal := persistence.StorageVarchar, persistence.StorageDateTimeTZ, persistence.StorageDecimal
	for _, c := range []struct {
		name      string
		primitive core.CanonicalID
		storage   persistence.StorageType
		ddl, seed string
		sent      string
		shared    bool // pass the sent text through the shared value check first
	}{
		{"time 09:05, as read", "std.time", varchar, "varchar", "09:05", "09:05", false},
		{"time 09:05, shared check", "std.time", varchar, "varchar", "09:05", "09:05", true},
		{"time 9:05, as read", "std.time", varchar, "varchar", "9:05", "9:05", false},
		{"time 9:05, shared check", "std.time", varchar, "varchar", "9:05", "9:05", true},
		{"time empty text, as read", "std.time", varchar, "varchar", "", "", false},
		{"time empty text, shared check", "std.time", varchar, "varchar", "", "", true},
		{"varchar(5), as read", "std.text", varchar, "varchar(5)", "ABCDE", "ABCDE", false},
		{"varchar(5), as first typed", "std.text", varchar, "varchar(5)", "ABCDE", "ABCDE  ", false},
		{"moment .1234567, as read", "std.datetime", moment, "timestamptz", "2026-12-01T00:00:00.1234567Z", "2026-12-01T00:00:00.123457Z", false},
		{"moment .1234567, as read, shared check", "std.datetime", moment, "timestamptz", "2026-12-01T00:00:00.1234567Z", "2026-12-01T00:00:00.123457Z", true},
		{"moment .1234567, as first typed", "std.datetime", moment, "timestamptz", "2026-12-01T00:00:00.1234567Z", "2026-12-01T00:00:00.1234567Z", false},
		{"moment in year 10000", "std.datetime", moment, "timestamptz", "9999-12-31T23:59:59-09:00", "9999-12-31T23:59:59-09:00", false},
		{"moment in 1 BC", "std.datetime", moment, "timestamptz", "0001-01-01T00:00:00+09:00", "0001-01-01T00:00:00+09:00", false},
		{"decimal(12,3) 1.2345, as read, shared check", "std.decimal", decimal, "numeric(12,3)", "1.2345", "1.235", true},
		{"decimal(12,3) 1.2345, as first typed", "std.decimal", decimal, "numeric(12,3)", "1.2345", "1.2345", false},
	} {
		for _, immutable := range []bool{false, true} {
			name := c.name + ", mutable"
			if immutable {
				name = c.name + ", immutable"
			}
			t.Run(name, func(t *testing.T) {
				db, read := openDeclaredVersionDatabase(t,
					`CREATE TABLE public.ver_courses (course_id bigint PRIMARY KEY, course_name text, revision bigint NOT NULL)`,
					`CREATE TABLE public.ver_enrollments (enrollment_id bigint PRIMARY KEY, course_id bigint NOT NULL REFERENCES public.ver_courses, student_id bigint NOT NULL, status text NOT NULL, revision bigint NOT NULL, code `+c.ddl+`)`,
					`INSERT INTO public.ver_courses VALUES (1, 'Algebra', 3)`,
					`INSERT INTO public.ver_enrollments VALUES (10, 1, 500, 'a', 3, '`+c.seed+`')`)
				w := collectionWorld()
				w.Persistence[0].Table, w.Persistence[1].Table = "ver_courses", "ver_enrollments"
				declareRevision(&w, 0, courseRevision, true)
				declareRevision(&w, 1, enrollmentRevision, true)
				declareImmutableCode(&w, 1, code)
				attributes := w.Semantics[0].Data[1].Attributes
				attributes[len(attributes)-1].Immutable = immutable
				column := &w.Persistence[1].Columns[len(w.Persistence[1].Columns)-1]
				column.Storage = c.storage
				if c.ddl == "varchar(5)" {
					column.MaxLength = &five
				}
				if c.storage == decimal {
					column.Precision, column.Scale = &precision, &scale
				}
				var value any = c.sent
				if c.shared {
					checked, refusal := operations.CheckInputValue(c.primitive, column, false, c.sent)
					switch {
					case refusal != "":
						t.Logf("RESULT %s | the shared check refuses: %s", name, refusal)
						return
					case checked == nil:
						value = nil
					default:
						value = *checked
					}
				}
				adapter, err := standardadapter.NewCollection(w, db, standardadapter.PostgresDialect(), "school_core")
				if err != nil {
					t.Fatal(err)
				}
				adapter.OutcomeWords = standardadapter.Outcomes{Updated: "saved", Conflict: "conflict"}
				const stored = `SELECT status || ' [' || coalesce(code::text, 'NULL') || '] v' || revision FROM public.ver_enrollments`
				before := read(stored)
				digest, err := adapter.StoredDigest(context.Background(), "school.enrollment.save_all_direct", int64(1))
				if err != nil {
					t.Logf("RESULT %s | %s | the read is refused: %v", name, before, err)
					return
				}
				row := enrollmentRow(10, "new")
				row[code] = value
				result, err := adapter.Invoke(context.Background(), "school.enrollment.save_all_direct", detailInput(digest, []detailRow{row}))
				t.Logf("RESULT %s | %s -> %s | outcome=%q err=%v", name, before, read(stored), result.Outcome, err)
			})
		}
	}
}
