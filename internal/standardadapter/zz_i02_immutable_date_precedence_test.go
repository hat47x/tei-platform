package standardadapter_test

import (
	"context"
	"net/url"
	"os"
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/database/persistence"
	"tei/internal/standardadapter"
)

// I02 probe on the C09-integrated tree: an ambiguous date on an immutable date
// column must be refused as immutable before the adapter tries to canonicalize
// the value. If canonicalization were moved ahead of the immutable check this
// case would report DETAIL_DIGEST_VALUE_TYPE instead.
func TestI02AmbiguousDateOnImmutableColumnIsRefusedAsImmutableFirst(t *testing.T) {
	const code = "school.student.code"
	base := os.Getenv("TEI_ADAPTER_PG_DSN")
	if base == "" {
		t.Skip("TEI_ADAPTER_PG_DSN unset")
	}
	withOptions := func(option string) string {
		sep := "?"
		if strings.Contains(base, "?") {
			sep = "&"
		}
		return base + sep + "options=" + url.QueryEscape(option)
	}
	for _, tc := range []struct{ name, option string }{
		{"ISO,MDY/UTC", "-c TimeZone=UTC -c DateStyle=ISO,MDY"},
		{"SQL,DMY/America_New_York", "-c TimeZone=America/New_York -c DateStyle=SQL,DMY"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("TEI_ADAPTER_PG_DSN", withOptions(tc.option))
			const stored = `SELECT to_char(code, 'YYYY-MM-DD') FROM public.ver_students WHERE student_id = 1`
			db, read := openDeclaredVersionDatabase(t,
				`CREATE TABLE public.ver_students (student_id bigint PRIMARY KEY, full_name text NOT NULL, score bigint, code date)`,
				`INSERT INTO public.ver_students VALUES (1, 'Ada', 50, DATE '2026-12-01')`)
			w := pgTestWorld()
			w.Persistence[0].Table = "public.ver_students"
			declareImmutableCode(&w, 0, core.CanonicalID(code))
			column := &w.Persistence[0].Columns[len(w.Persistence[0].Columns)-1]
			column.Storage = persistence.StorageDate
			w.Databases[0].Contracts[0].Writes = append(w.Databases[0].Contracts[0].Writes, core.CanonicalID(code))
			adapter, err := standardadapter.New(w, db, standardadapter.PostgresDialect(), "school_core")
			if err != nil {
				t.Fatal(err)
			}
			_, err = adapter.Invoke(context.Background(), "school.student.save", map[string]any{
				"school.student.student_id": int64(1),
				"school.student.score":      int64(70),
				code:                        "05/11/2026",
			})
			if err == nil || !strings.Contains(err.Error(), "declared immutable") {
				t.Fatalf("ambiguous immutable date error = %v, want the immutable refusal before canonicalization", err)
			}
			if strings.Contains(err.Error(), "DETAIL_DIGEST_VALUE_TYPE") {
				t.Fatalf("canonicalization ran before the immutable refusal: %v", err)
			}
			if got := read(stored); got != "2026-12-01" {
				t.Fatalf("refused immutable update changed the row: %s", got)
			}
		})
	}
}
