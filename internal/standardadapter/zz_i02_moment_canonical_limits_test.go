package standardadapter_test

import (
	"context"
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/database/persistence"
	"tei/internal/semantic"
	"tei/internal/standardadapter"
)

// I02 probe: after #9425 canonicalizes a moment before binding, an RFC3339
// offset above 15:59 is converted to UTC and stored, and a non-zero seventh
// fractional second digit is refused. It distinguishes the accepted input
// (~23:59 offsets), the canonical value (UTC, 6 digits), and the physical
// representation (timestamptz microseconds; no raw offset reaches PostgreSQL).
func TestI02MomentAcceptsWideOffsetAfterCanonicalizationAndRefusesRounding(t *testing.T) {
	const started = "school.student.started_at"
	db, read := openDeclaredVersionDatabase(t,
		`CREATE TABLE public.ver_students (student_id bigint PRIMARY KEY, full_name text NOT NULL, score bigint, started_at timestamptz)`,
		`INSERT INTO public.ver_students VALUES (1, 'Ada', 50, TIMESTAMPTZ '2026-12-01 00:00:00+00')`)
	w := pgTestWorld()
	w.Persistence[0].Table = "public.ver_students"
	w.Semantics[0].Data[0].Attributes = append(w.Semantics[0].Data[0].Attributes, semantic.Attribute{ID: core.CanonicalID(started), TypeRef: "std.datetime"})
	w.Persistence[0].Columns = append(w.Persistence[0].Columns, persistence.ColumnMapping{
		Attribute: core.CanonicalID(started), Column: "started_at", Storage: persistence.StorageDateTimeTZ, Nullability: persistence.Optional})
	w.Databases[0].Contracts[0].Writes = append(w.Databases[0].Contracts[0].Writes, core.CanonicalID(started))

	run := func(value string) (map[string]any, error) {
		adapter, err := standardadapter.New(w, db, standardadapter.PostgresDialect(), "school_core")
		if err != nil {
			t.Fatal(err)
		}
		var result map[string]any
		_, err = adapter.Invoke(context.Background(), "school.student.save", map[string]any{
			"school.student.student_id": int64(1),
			"school.student.score":      int64(70),
			started:                     value,
		})
		return result, err
	}
	readStored := func() string {
		return read(`SELECT to_char(started_at AT TIME ZONE 'UTC', 'YYYY-MM-DD HH24:MI:SS.US') FROM public.ver_students WHERE student_id = 1`)
	}

	for _, tc := range []struct{ name, value, want string }{
		{"plus16", "2026-11-05T09:00:00+16:00", "2026-11-04 17:00:00.000000"},
		{"minus16", "2026-11-05T09:00:00-16:00", "2026-11-06 01:00:00.000000"},
		{"plus2359", "2026-11-05T09:00:00+23:59", "2026-11-04 09:01:00.000000"},
		{"sixFractionDigits", "2026-11-05T09:00:00.123456Z", "2026-11-05 09:00:00.123456"},
		{"surplusZeroDigits", "2026-11-05T09:00:00.1234560Z", "2026-11-05 09:00:00.123456"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := db.Exec(`UPDATE public.ver_students SET started_at = TIMESTAMPTZ '2026-12-01 00:00:00+00' WHERE student_id = 1`); err != nil {
				t.Fatal(err)
			}
			if _, err := run(tc.value); err != nil {
				t.Fatalf("%s: %v", tc.value, err)
			}
			if got := readStored(); got != tc.want {
				t.Fatalf("%s stored %s, want %s", tc.value, got, tc.want)
			}
		})
	}
	t.Run("nonzeroSeventhDigit", func(t *testing.T) {
		if _, err := db.Exec(`UPDATE public.ver_students SET started_at = TIMESTAMPTZ '2026-12-01 00:00:00+00' WHERE student_id = 1`); err != nil {
			t.Fatal(err)
		}
		_, err := run("2026-11-05T09:00:00.1234567Z")
		if err == nil || !strings.Contains(err.Error(), "DETAIL_DIGEST_VALUE_TYPE") {
			t.Fatalf("7th non-zero digit error = %v, want canonical moment refusal", err)
		}
		t.Logf("7th non-zero digit refused after #9425 at adapter boundary: %v", err)
		if got := readStored(); got != "2026-12-01 00:00:00.000000" {
			t.Fatalf("refused moment changed the row: %s", got)
		}
	})
}
