package saveunit_test

import (
	"context"
	"database/sql"
	"os"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"

	"tei/internal/database/persistence"
	"tei/internal/detaildigest"
)

// TestTheSameSemanticValueHashesTheSameAcrossPhysicalStorage is the real-DB
// independent Expected the #8359 review asked for: the same model value (7)
// read from a bigint column and from a numeric(12,2) column canonicalizes to
// one text and hashes to one digest. The physical scale is not part of the
// value, so a provider that keeps "7" and one that keeps "7.00" agree. A
// different value (8) still differs. This reads REAL provider-returned values
// (int64 from bigint, exact text from numeric::text), not synthetic strings.
//
// TEI_SAVEUNIT_PG_DSN='postgres://.../tei_saveunit_e2e?sslmode=disable' \
// TEI_SAVEUNIT_PG_CONFIRM_ISOLATED=tei_saveunit_e2e go test ./internal/saveunit -run ThisTest
func TestTheSameSemanticValueHashesTheSameAcrossPhysicalStorage(t *testing.T) {
	dsn := os.Getenv("TEI_SAVEUNIT_PG_DSN")
	if dsn == "" {
		t.Skip("real PostgreSQL evidence unavailable: TEI_SAVEUNIT_PG_DSN unset")
	}
	if os.Getenv("TEI_SAVEUNIT_PG_CONFIRM_ISOLATED") != "tei_saveunit_e2e" {
		t.Fatal("refusing to create probe tables without the explicit disposable database confirmation")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	ctx := context.Background()
	var current string
	if err := db.QueryRowContext(ctx, "select current_database()").Scan(&current); err != nil || current != "tei_saveunit_e2e" {
		t.Fatalf("isolated database check failed: actual=%q err=%v", current, err)
	}
	for _, ddl := range []string{
		`DROP TABLE IF EXISTS public.digest_phys_bigint`,
		`DROP TABLE IF EXISTS public.digest_phys_numeric`,
		`CREATE TABLE public.digest_phys_bigint (id bigint PRIMARY KEY, amount bigint NOT NULL)`,
		`CREATE TABLE public.digest_phys_numeric (id bigint PRIMARY KEY, amount numeric(12,2) NOT NULL)`,
		`INSERT INTO public.digest_phys_bigint VALUES (1, 7), (2, 8)`,
		`INSERT INTO public.digest_phys_numeric VALUES (1, 7.00), (2, 8.00)`,
	} {
		if _, err := db.ExecContext(ctx, ddl); err != nil {
			t.Fatalf("fixture %s: %v", ddl, err)
		}
	}
	t.Cleanup(func() {
		_, _ = db.ExecContext(context.Background(), `DROP TABLE IF EXISTS public.digest_phys_bigint`)
		_, _ = db.ExecContext(context.Background(), `DROP TABLE IF EXISTS public.digest_phys_numeric`)
	})

	integerColumn := detaildigest.Column{Attribute: "probe.amount", Storage: persistence.StorageInt64}
	scale := 2
	decimalColumn := detaildigest.Column{Attribute: "probe.amount", Storage: persistence.StorageDecimal, Scale: &scale}

	// readDigest reads one physical table's amount for the given id, canonicalizes
	// it through the shared package, and hashes the one-row set.
	readDigest := func(table string, id int64, column detaildigest.Column, asText bool) string {
		t.Helper()
		expr := "amount"
		if asText {
			expr = "amount::text" // the provider must not round a decimal on the way in
		}
		var raw any
		if err := db.QueryRowContext(ctx, "SELECT "+expr+" FROM public."+table+" WHERE id = $1", id).Scan(&raw); err != nil {
			t.Fatalf("read %s id=%d: %v", table, id, err)
		}
		canonical, err := detaildigest.CanonicalValue(column, raw)
		if err != nil {
			t.Fatalf("canonicalize %s id=%d (raw %T): %v", table, id, raw, err)
		}
		digest, err := detaildigest.Of([]detaildigest.Column{column}, []detaildigest.Row{{canonical}})
		if err != nil {
			t.Fatalf("hash %s id=%d: %v", table, id, err)
		}
		return digest
	}

	bigintSeven := readDigest("digest_phys_bigint", 1, integerColumn, false)
	numericSeven := readDigest("digest_phys_numeric", 1, decimalColumn, true)
	if bigintSeven != numericSeven {
		t.Fatalf("the same semantic 7 hashed differently across physical storage: bigint=%s numeric=%s", bigintSeven, numericSeven)
	}
	bigintEight := readDigest("digest_phys_bigint", 2, integerColumn, false)
	numericEight := readDigest("digest_phys_numeric", 2, decimalColumn, true)
	if bigintEight != numericEight {
		t.Fatalf("the same semantic 8 hashed differently across physical storage: bigint=%s numeric=%s", bigintEight, numericEight)
	}
	if bigintSeven == bigintEight {
		t.Fatal("7 and 8 share a digest")
	}
	t.Logf("physical-storage-independent digests: 7 -> %s; 8 -> %s", bigintSeven, bigintEight)
}
