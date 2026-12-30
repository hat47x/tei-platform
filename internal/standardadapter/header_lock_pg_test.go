package standardadapter_test

import (
	"context"
	"database/sql"
	"net/url"
	"os"
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/semantic"
	"tei/internal/standardadapter"
)

// TestAOneRowWriteLocksTheHeaderWhoseLinesAreCompared holds the course and
// writes one of its enrollments through the one-row adapter (#9368).
func TestAOneRowWriteLocksTheHeaderWhoseLinesAreCompared(t *testing.T) {
	raw := os.Getenv("TEI_CONCURRENT_PG_DSN")
	if raw == "" {
		t.Skip("concurrent PostgreSQL evidence unavailable: TEI_CONCURRENT_PG_DSN unset")
	}
	if os.Getenv("TEI_CONCURRENT_PG_CONFIRM_ISOLATED") != "tei_concurrent_e2e" {
		t.Fatal("refusing to create public collection tables without the explicit disposable database confirmation")
	}
	dsn, err := url.Parse(raw)
	if err != nil {
		t.Fatal("TEI_CONCURRENT_PG_DSN is not a URL")
	}
	query := dsn.Query()
	query.Set("lock_timeout", "300") // "waits" is an answer and not a hang
	dsn.RawQuery = query.Encode()
	db, err := sql.Open("pgx", dsn.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	exec := func(t *testing.T, statements ...string) {
		t.Helper()
		for _, statement := range statements {
			if _, err := db.Exec(statement); err != nil {
				t.Fatalf("%s: %v", statement, err)
			}
		}
	}
	exec(t, `DROP TABLE IF EXISTS public.enrollments`, `DROP TABLE IF EXISTS public.courses`,
		`CREATE TABLE public.courses (course_id bigint PRIMARY KEY, course_name text)`,
		`CREATE TABLE public.enrollments (enrollment_id bigint PRIMARY KEY, course_id bigint NOT NULL, student_id bigint NOT NULL, status text NOT NULL)`,
		`INSERT INTO public.courses VALUES (1, 'Algebra'), (2, 'Botany')`)
	t.Cleanup(func() {
		_, _ = db.Exec(`DROP TABLE IF EXISTS public.enrollments`)
		_, _ = db.Exec(`DROP TABLE IF EXISTS public.courses`)
	})

	for _, tc := range []struct {
		name, capability, stored string
		input                    map[string]any
	}{
		{"update", "school.enrollment.save", "10:1:left", map[string]any{
			"school.enrollment.enrollment_id": int64(10), "school.enrollment.status": "left",
			"expected:school.enrollment.status": "enrolled"}},
		{"create", "school.enrollment.register", "10:1:enrolled 11:1:enrolled", map[string]any{
			"school.enrollment.enrollment_id": int64(11), "school.enrollment.course_id": int64(1),
			"school.enrollment.student_id": int64(501), "school.enrollment.status": "enrolled"}},
	} {
		for _, scene := range []struct {
			name    string
			guarded bool
			held    string
			waits   bool
		}{
			{"its course is held", true, "1", true},
			{"another course is held", true, "2", false},
			{"no operation compares the set", false, "1", false},
		} {
			t.Run(tc.name+"/"+scene.name, func(t *testing.T) {
				exec(t, `DELETE FROM public.enrollments`, `INSERT INTO public.enrollments VALUES (10, 1, 500, 'enrolled')`)
				world := collectionWorld()
				school := &world.Semantics[0]
				if !scene.guarded {
					school.Capabilities[0].DetailGuard = ""
				}
				school.Capabilities = append(school.Capabilities,
					semantic.Capability{ID: "school.enrollment.register", Effect: &semantic.DataEffect{Kind: semantic.DataEffectCreate, Data: "school.enrollment"}},
					semantic.Capability{ID: "school.enrollment.save", Inputs: []semantic.Parameter{{Name: "enrollment", Type: "school.enrollment"}},
						Effect: &semantic.DataEffect{Kind: semantic.DataEffectUpdate, Data: "school.enrollment"}})
				contract := &world.Databases[0].Contracts[0]
				contract.Reads = append(contract.Reads, "school.enrollment")
				contract.Writes = append(contract.Writes, "school.enrollment.status")
				adapter, err := standardadapter.New(world, db, standardadapter.PostgresDialect(), "school_core")
				if err != nil {
					t.Fatal(err)
				}
				holder, err := db.Begin()
				if err != nil {
					t.Fatal(err)
				}
				defer holder.Rollback()
				if _, err := holder.Exec(`SELECT 1 FROM public.courses WHERE course_id = ` + scene.held + ` FOR UPDATE`); err != nil {
					t.Fatal(err)
				}
				write := func() error {
					_, err := adapter.Invoke(context.Background(), core.CanonicalID(tc.capability), tc.input)
					return err
				}
				err = write()
				if scene.waits {
					if err == nil || !strings.Contains(err.Error(), "55P03") {
						t.Fatalf("the write did not wait for its course: %v", err)
					}
					if err := holder.Rollback(); err != nil {
						t.Fatal(err)
					}
					err = write()
				}
				if err != nil {
					t.Fatal(err)
				}
				var stored string
				if err := db.QueryRow(`SELECT string_agg(enrollment_id||':'||course_id||':'||status, ' ' ORDER BY enrollment_id) FROM public.enrollments`).Scan(&stored); err != nil {
					t.Fatal(err)
				}
				if stored != tc.stored {
					t.Errorf("stored %s, want %s", stored, tc.stored)
				}
			})
		}
	}
}
