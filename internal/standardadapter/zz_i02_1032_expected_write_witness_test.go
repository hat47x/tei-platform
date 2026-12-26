package standardadapter_test

// I02 witness on main + #9447 (5d3e88e709) + #9427 (ad367e7861) + #9425
// (03f18bbf85) with C01's separation applied:
//   - write values use canonicalInputValue (an out-of-range time.Time refuses
//     before SQL);
//   - a time.Time expected value is compared as the stored value it names
//     (out-of-range stored values still compare);
//   - text expected values keep the canonical-moment rule.
// Temporary witness; not product code.

import (
	"context"
	"database/sql"
	"os"
	"strings"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"

	"tei/internal/core"
	"tei/internal/database/persistence"
	"tei/internal/semantic"
	"tei/internal/standardadapter"
)

func TestI02SeparatesWriteValuesFromExpectedComparison(t *testing.T) {
	dsn := os.Getenv("I02_WITNESS_DSN")
	if dsn == "" {
		t.Skip("I02_WITNESS_DSN unset")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := context.Background()
	const started = "school.student.started_at"
	const expected = "expected:" + started

	if _, err := db.Exec(`DROP TABLE IF EXISTS public.adapter_students`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`CREATE TABLE public.adapter_students (
		student_id bigint PRIMARY KEY, full_name text NOT NULL, score bigint, started_at timestamptz
	)`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO public.adapter_students (student_id, full_name, score, started_at)
		VALUES (1, 'Ada', 50, TIMESTAMPTZ '2026-12-01 00:00:00+00')`); err != nil {
		t.Fatal(err)
	}

	w := pgTestWorld()
	w.Persistence[0].Table = "public.adapter_students"
	w.Semantics[0].Data[0].Attributes = append(w.Semantics[0].Data[0].Attributes, semantic.Attribute{
		ID: core.CanonicalID(started), TypeRef: "std.datetime"})
	w.Persistence[0].Columns = append(w.Persistence[0].Columns, persistence.ColumnMapping{
		Attribute: core.CanonicalID(started), Column: "started_at", Storage: persistence.StorageDateTimeTZ, Nullability: persistence.Optional})
	w.Databases[0].Contracts[0].Writes = append(w.Databases[0].Contracts[0].Writes, core.CanonicalID(started))

	invoke := func(capability string, inputs map[string]any) (any, error) {
		adapter, err := standardadapter.New(w, db, standardadapter.PostgresDialect(), "school_core")
		if err != nil {
			t.Fatal(err)
		}
		_, err = adapter.Invoke(ctx, core.CanonicalID(capability), inputs)
		return nil, err
	}
	count := func() int {
		var n int
		if err := db.QueryRow(`SELECT count(*) FROM public.adapter_students`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	readText := func() string {
		var s string
		if err := db.QueryRow(`SELECT to_char(started_at AT TIME ZONE 'UTC', 'YYYY-MM-DD HH24:MI:SS.US') FROM public.adapter_students WHERE student_id = 1`).Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}

	old := time.Date(0, 12, 31, 15, 0, 0, 0, time.UTC)
	plus5d3 := []struct {
		name string
		raw  time.Time
	}{
		{"year0", time.Date(0, 12, 31, 15, 0, 0, 0, time.UTC)},
		{"yearMinus1", time.Date(-1, 1, 2, 0, 0, 0, 0, time.UTC)},
		{"year10000", time.Date(10000, 1, 2, 0, 0, 0, 0, time.UTC)},
	}

	// 1. Write values: update assignments refuse out-of-range time.Time before SQL.
	for _, tc := range plus5d3 {
		t.Run("update write refuses "+tc.name, func(t *testing.T) {
			_, err := invoke("school.student.save", map[string]any{
				"school.student.student_id": int64(1),
				"school.student.score":      int64(70),
				started:                     tc.raw,
			})
			if err == nil {
				t.Fatalf("want a canonical refusal before SQL")
			}
			t.Logf("refused before SQL: %v", err)
			if strings.Contains(err.Error(), "execute write") || strings.Contains(err.Error(), "SQLSTATE") {
				t.Fatalf("refusal reached PostgreSQL: %v", err)
			}
			if got := readText(); got != "2026-12-01 00:00:00.000000" {
				t.Fatalf("refused write changed row: %s", got)
			}
		})
	}

	// 2. Create write refuses out-of-range time.Time; no row appears.
	for _, tc := range plus5d3 {
		t.Run("create write refuses "+tc.name, func(t *testing.T) {
			before := count()
			_, err := invoke("school.student.register", map[string]any{
				"school.student.student_id": int64(2),
				"school.student.full_name":  "Bob",
				"school.student.score":      int64(60),
				started:                     tc.raw,
			})
			if err == nil {
				t.Fatalf("want a canonical refusal before SQL")
			}
			t.Logf("refused before SQL: %v", err)
			if count() != before {
				t.Fatalf("refused create wrote a row")
			}
		})
	}

	// 3. Expected time.Time: the same stored out-of-range instants still compare,
	// so a different (in-range) column can be saved.
	for _, tc := range plus5d3 {
		t.Run("expected compares "+tc.name, func(t *testing.T) {
			if _, err := db.Exec(`UPDATE public.adapter_students SET score = 50, started_at = $1 WHERE student_id = 1`, tc.raw); err != nil {
				t.Fatal(err)
			}
			_, err := invoke("school.student.save", map[string]any{
				"school.student.student_id": int64(1),
				"school.student.score":      int64(70),
				expected:                    tc.raw,
			})
			if err != nil {
				t.Fatalf("expected %s was not compared: %v", tc.name, err)
			}
			var score int64
			var same bool
			if err := db.QueryRow(`SELECT score, started_at = $1::timestamptz FROM public.adapter_students WHERE student_id = 1`, tc.raw).Scan(&score, &same); err != nil {
				t.Fatal(err)
			}
			if score != 70 || !same {
				t.Fatalf("score=%d same=%v, want 70 true", score, same)
			}
		})
	}

	// 4. Expected text out of range keeps the canonical-moment refusal (C01
	// 8081850818). The row is unchanged.
	t.Run("expected text out of range is refused", func(t *testing.T) {
		if _, err := db.Exec(`UPDATE public.adapter_students SET score = 50, started_at = $1 WHERE student_id = 1`, old); err != nil {
			t.Fatal(err)
		}
		before := readText()
		_, err := invoke("school.student.save", map[string]any{
			"school.student.student_id": int64(1),
			"school.student.score":      int64(70),
			expected:                    "0001-01-01T00:00:00+09:00",
		})
		if err == nil || !strings.Contains(err.Error(), "outside 0001..9999") {
			t.Fatalf("err=%v, want text expected refusal", err)
		}
		if got := readText(); got != before {
			t.Fatalf("refused expected changed row: %s vs %s", got, before)
		}
	})

	// 5. In-range boundaries still write and compare (year 1, last microsecond of 9999).
	for _, tc := range []struct {
		name string
		raw  time.Time
	}{
		{"year1", time.Date(1, 1, 2, 0, 0, 0, 0, time.UTC)},
		{"year9999End", time.Date(9999, 12, 31, 23, 59, 59, 999999000, time.UTC)},
	} {
		t.Run("boundary accepted "+tc.name, func(t *testing.T) {
			if _, err := invoke("school.student.save", map[string]any{
				"school.student.student_id": int64(1),
				"school.student.score":      int64(70),
				started:                     tc.raw,
			}); err != nil {
				t.Fatalf("write %s: %v", tc.name, err)
			}
			if _, err := invoke("school.student.save", map[string]any{
				"school.student.student_id": int64(1),
				"school.student.score":      int64(71),
				expected:                    tc.raw,
			}); err != nil {
				t.Fatalf("expected %s: %v", tc.name, err)
			}
		})
	}
}
