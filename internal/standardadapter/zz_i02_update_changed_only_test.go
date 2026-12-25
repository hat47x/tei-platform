package standardadapter_test

import (
	"context"
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/database/persistence"
	"tei/internal/standardadapter"
)

// I02 probe on the C09-integrated tree (#9389/#9427/#9425): an update carries
// only the attributes it explicitly changes. Resending an unchanged immutable
// value is refused (one-row update never takes an immutable attribute as an
// input); omitting it and changing only a mutable value succeeds. Sending an
// unchanged mutable value still runs an UPDATE and advances the declared
// version, so an update is not a place to resend the whole row.
func TestI02UpdateCarriesOnlyExplicitlyChangedAttributes(t *testing.T) {
	code := core.CanonicalID("school.student.code")
	revision := core.CanonicalID("school.student.revision")
	const expected = "expectedVersion"

	run := func(t *testing.T, immutableValue *string, score int64, readVersion int64) (error, string, string, string) {
		t.Helper()
		db, read := openDeclaredVersionDatabase(t,
			`CREATE TABLE public.ver_students (student_id bigint PRIMARY KEY, full_name text NOT NULL, score bigint, code date, revision bigint NOT NULL)`,
			`INSERT INTO public.ver_students VALUES (1, 'Ada', 50, DATE '2026-12-01', 3)`)

		w := pgTestWorld()
		w.Persistence[0].Table = "public.ver_students"
		declareImmutableCode(&w, 0, code)
		column := &w.Persistence[0].Columns[len(w.Persistence[0].Columns)-1]
		column.Storage = persistence.StorageDate
		w.Databases[0].Contracts[0].Writes = append(w.Databases[0].Contracts[0].Writes, code)
		declareRevision(&w, 0, revision, true)
		adapter, err := standardadapter.New(w, db, standardadapter.PostgresDialect(), "school_core")
		if err != nil {
			t.Fatal(err)
		}
		inputs := map[string]any{
			"school.student.student_id": int64(1),
			"school.student.score":      score,
			expected:                    readVersion,
		}
		if immutableValue != nil {
			inputs[string(code)] = *immutableValue
		}
		_, invokeErr := adapter.Invoke(context.Background(), "school.student.save", inputs)
		return invokeErr, read(`SELECT score::text FROM public.ver_students WHERE student_id = 1`),
			read(`SELECT revision::text FROM public.ver_students WHERE student_id = 1`),
			read(`SELECT to_char(code, 'YYYY-MM-DD') FROM public.ver_students WHERE student_id = 1`)
	}

	t.Run("same immutable value is still refused", func(t *testing.T) {
		same := "2026-12-01"
		err, score, rev, day := run(t, &same, 70, 3)
		if err == nil || !strings.Contains(err.Error(), "declared immutable") {
			t.Fatalf("err=%v, want the immutable refusal", err)
		}
		if score != "50" || rev != "3" || day != "2026-12-01" {
			t.Fatalf("refused same-value immutable update changed the row: score=%s revision=%s date=%s", score, rev, day)
		}
	})

	t.Run("omitting immutable and changing score advances version", func(t *testing.T) {
		err, score, rev, day := run(t, nil, 70, 3)
		if err != nil {
			t.Fatal(err)
		}
		if score != "70" || rev != "4" || day != "2026-12-01" {
			t.Fatalf("changed-only update: score=%s revision=%s date=%s", score, rev, day)
		}
	})

	t.Run("omitting immutable but resending unchanged score still updates version", func(t *testing.T) {
		err, score, rev, day := run(t, nil, 50, 3)
		if err != nil {
			t.Fatal(err)
		}
		if score != "50" || rev != "4" || day != "2026-12-01" {
			t.Fatalf("same-score update still writes: score=%s revision=%s date=%s", score, rev, day)
		}
	})
}
