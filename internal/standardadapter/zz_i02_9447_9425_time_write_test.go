package standardadapter_test

import (
	"context"
	"database/sql"
	"os"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"

	"tei/internal/core"
	"tei/internal/database/persistence"
	"tei/internal/semantic"
	"tei/internal/standardadapter"
)

// I02 probe on main + #9447 (c66407b5) + #9425 (03f18bbf):
// #9447 makes canonicalMoment accept out-of-range time.Time because that is a
// stored value. #9425's canonicalAdapterValue calls canonicalMoment on time.Time
// INPUTS too. Does a caller now write a moment outside UTC years 1..9999?
func TestI02Combo9447And9425TimeInputWrites(t *testing.T) {
	dsn := os.Getenv("I02_COMBO_DSN")
	if dsn == "" {
		t.Skip("I02_COMBO_DSN unset")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := context.Background()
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
	attr := core.CanonicalID("school.student.started_at")
	w.Semantics[0].Data[0].Attributes = append(w.Semantics[0].Data[0].Attributes, semantic.Attribute{ID: attr, TypeRef: "std.datetime"})
	w.Persistence[0].Columns = append(w.Persistence[0].Columns, persistence.ColumnMapping{
		Attribute: attr, Column: "started_at", Storage: persistence.StorageDateTimeTZ, Nullability: persistence.Optional})
	w.Databases[0].Contracts[0].Writes = append(w.Databases[0].Contracts[0].Writes, attr)

	// Controls and boundary values are time.Time because #9447 widened exactly
	// that arm. Text must still be refused by the canonicalMoment text arm.
	cases := []struct {
		name string
		raw  any
	}{
		{"timeYear0", time.Date(0, 12, 31, 15, 0, 0, 0, time.UTC)},
		{"timeYearMinus1", time.Date(-1, 1, 2, 0, 0, 0, 0, time.UTC)},
		{"timeYear10000", time.Date(10000, 1, 2, 0, 0, 0, 0, time.UTC)},
		{"timeYear1", time.Date(1, 1, 2, 0, 0, 0, 0, time.UTC)},
		{"timeYear9999", time.Date(9999, 12, 31, 23, 59, 59, 0, time.FixedZone("JST", 9*3600))},
		{"textYear0", "0001-01-01T00:00:00+09:00"},
		{"textYear10000", "9999-12-31T23:59:59-09:00"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := db.Exec(`UPDATE public.adapter_students SET started_at = TIMESTAMPTZ '2026-12-01 00:00:00+00', score = 50 WHERE student_id = 1`); err != nil {
				t.Fatal(err)
			}
			adapter, err := standardadapter.New(w, db, standardadapter.PostgresDialect(), "school_core")
			if err != nil {
				t.Fatal(err)
			}
			_, invokeErr := adapter.Invoke(ctx, "school.student.save", map[string]any{
				"school.student.student_id": int64(1),
				"school.student.score":      int64(70),
				string(attr):                tc.raw,
			})
			var stored string
			readErr := db.QueryRow(`SELECT to_char(started_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS.US"Z"') FROM public.adapter_students WHERE student_id = 1`).Scan(&stored)
			if readErr != nil {
				t.Logf("%s: INVOKE err=%v; READ err=%v", tc.name, invokeErr, readErr)
			} else {
				t.Logf("%s: INVOKE err=%v; STORED=%s", tc.name, invokeErr, stored)
			}
		})
	}
}
