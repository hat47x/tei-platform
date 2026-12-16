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

// TestTheExactTextCastIsWhatTheCanonicalFormTakes measures, on real PostgreSQL,
// the assumption the shared read rule rests on: a day and a JSON value arrive as
// provider types (time.Time and bytes) that the canonical form REFUSES, and
// `CAST(column AS TEXT)` yields exactly the text it does take.
//
// This is what detaildigest.TakesExactText names and what the save unit's
// digest read now applies: without the cast, a detail set that declares a date
// or a JSON attribute cannot be digested at all.
func TestTheExactTextCastIsWhatTheCanonicalFormTakes(t *testing.T) {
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
	if _, err := db.ExecContext(ctx, `
		DROP TABLE IF EXISTS public.digest_shape_probe;
		CREATE TABLE public.digest_shape_probe (id bigint PRIMARY KEY, counted_on date NOT NULL, detail jsonb NOT NULL);
		INSERT INTO public.digest_shape_probe VALUES (1, DATE '2026-11-30', '{"grade":"B"}'::jsonb);
	`); err != nil {
		t.Fatalf("fixture: %v", err)
	}
	t.Cleanup(func() {
		_, _ = db.ExecContext(context.Background(), `DROP TABLE IF EXISTS public.digest_shape_probe`)
	})

	dateColumn := detaildigest.Column{Attribute: "probe.counted_on", Storage: persistence.StorageDate}
	jsonColumn := detaildigest.Column{Attribute: "probe.detail", Storage: persistence.StorageJSON}

	// 1. The raw provider types are refused by the canonical form.
	var rawDay, rawJSON any
	if err := db.QueryRowContext(ctx, `SELECT counted_on, detail FROM public.digest_shape_probe WHERE id = 1`).Scan(&rawDay, &rawJSON); err != nil {
		t.Fatalf("read the raw values: %v", err)
	}
	if _, err := detaildigest.CanonicalValue(dateColumn, rawDay); err == nil {
		t.Fatalf("a day arrived as %T and the canonical form accepted it; the cast would not be necessary", rawDay)
	}
	if _, err := detaildigest.CanonicalValue(jsonColumn, rawJSON); err == nil {
		t.Fatalf("a JSON value arrived as %T and the canonical form accepted it; the cast would not be necessary", rawJSON)
	}

	// 2. The exact text the read rule asks for IS the text the canonical form
	//    takes, and it is the day / the jsonb's own normal form.
	var dayText, jsonText string
	if err := db.QueryRowContext(ctx,
		`SELECT CAST(counted_on AS TEXT), CAST(detail AS TEXT) FROM public.digest_shape_probe WHERE id = 1`).Scan(&dayText, &jsonText); err != nil {
		t.Fatalf("read the exact text: %v", err)
	}
	canonicalDay, err := detaildigest.CanonicalValue(dateColumn, dayText)
	if err != nil {
		t.Fatalf("the day's exact text was refused: %v", err)
	}
	if canonicalDay == nil || *canonicalDay != "2026-11-30" {
		t.Fatalf("the day's canonical text is %v, want 2026-11-30 (raw %q)", canonicalDay, dayText)
	}
	canonicalJSON, err := detaildigest.CanonicalValue(jsonColumn, jsonText)
	if err != nil {
		t.Fatalf("the JSON's exact text was refused: %v", err)
	}
	if canonicalJSON == nil || *canonicalJSON != jsonText {
		t.Fatalf("the JSON's canonical text is %v, want the jsonb's own text %q", canonicalJSON, jsonText)
	}
	t.Logf("the exact-text cast is what the canonical form takes: day=%q json=%q", dayText, jsonText)
}
