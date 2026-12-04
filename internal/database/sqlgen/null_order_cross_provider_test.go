package sqlgen_test

import (
	"context"
	"database/sql"
	"os"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
	_ "modernc.org/sqlite"

	"tei/internal/database/sqlgen"
	"tei/internal/database/sqlgen/postgres"
	"tei/internal/database/sqlgen/sqlite"
)

// The first row of a limited read must have the same identity across providers
// when NULL placement is explicit. Omission retains each provider's default:
// this test characterizes the emitter, not a portable-query design validator.
func TestGeneratedSelectNullOrderWithLimitAcrossProviders(t *testing.T) {
	for _, provider := range []struct {
		name, driver, dsn string
		dialect           sqlgen.Dialect
		implicit          int
	}{
		{"sqlite", "sqlite", ":memory:", sqlite.NewDialect(), 1},
		{"postgres", "pgx", os.Getenv("TEI_VALIDATION_READ_PG_DSN"), postgres.NewDialect(), 2},
	} {
		t.Run(provider.name, func(t *testing.T) {
			if provider.dsn == "" {
				t.Skip("TEI_VALIDATION_READ_PG_DSN is unset; PostgreSQL comparison not run")
			}
			db, err := sql.Open(provider.driver, provider.dsn)
			if err != nil {
				t.Fatal("could not open test database")
			}
			defer db.Close()
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			for _, tc := range []struct {
				name, nulls string
				want        int
			}{
				{"implicit", "", provider.implicit},
				{"first", "FIRST", 1},
				{"last", "LAST", 2},
			} {
				t.Run(tc.name, func(t *testing.T) {
					limit := 1
					q, err := provider.dialect.Select(ctx, sqlgen.SelectOptions{
						Table: "fixture", Columns: []string{"id"}, Limit: &limit,
						OrderBy: []sqlgen.OrderClause{{Column: "sort_key", Nulls: tc.nulls}, {Column: "id"}},
					})
					if err != nil {
						t.Fatal(err)
					}
					// IDs 2 and 3 tie on the non-NULL key; ID 2 wins the tie.
					const fixture = "WITH fixture(id, sort_key) AS (VALUES (3, 7), (1, NULL), (2, 7)) "
					var got int
					if err := db.QueryRowContext(ctx, fixture+q.Statement, q.Args...).Scan(&got); err != nil {
						t.Fatalf("generated SELECT failed (%s): %v", q.Statement, err)
					}
					if got != tc.want {
						t.Fatalf("first id = %d, want %d; SQL: %s", got, tc.want, q.Statement)
					}
				})
			}
		})
	}
}
