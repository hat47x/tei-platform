package postgres_test

import (
	"context"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"tei/internal/security/orgperson"
	orgpersonpostgres "tei/internal/security/orgperson/postgres"
)

// 実DBの契約。CIと同じように、専用の使い捨てデータベースを要求する。
const (
	dsnEnv     = "TEI_ORGPERSON_PG_DSN"
	confirmEnv = "TEI_ORGPERSON_PG_CONFIRM_ISOLATED"
	confirmDB  = "tei_orgperson"
)

func requireDSN(t *testing.T) (*pgxpool.Pool, func()) {
	t.Helper()
	dsn := os.Getenv(dsnEnv)
	if dsn == "" {
		t.Skip("requires a dedicated PostgreSQL database; skip is not a pass")
	}
	if os.Getenv(confirmEnv) != confirmDB {
		t.Fatalf("%s must be %q to confirm the database is disposable", confirmEnv, confirmDB)
	}
	pool, err := pgxpool.New(context.Background(), dsn)
	if err != nil {
		t.Fatal(err)
	}
	var db string
	if err := pool.QueryRow(context.Background(), `SELECT current_database()`).Scan(&db); err != nil {
		t.Fatal(err)
	}
	if db != confirmDB {
		t.Fatalf("connected database is %q, want %q", db, confirmDB)
	}
	return pool, func() { pool.Close() }
}

func makeTable(t *testing.T, pool *pgxpool.Pool, name string, rows ...string) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), `DROP TABLE IF EXISTS `+name); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(context.Background(), `CREATE TABLE `+name+` (person_id text NOT NULL)`); err != nil {
		t.Fatal(err)
	}
	for _, r := range rows {
		if _, err := pool.Exec(context.Background(), `INSERT INTO `+name+` (person_id) VALUES ($1)`, r); err != nil {
			t.Fatal(err)
		}
	}
}

// OP-01: 表に居る人物は集合に現れる。居ない人物は現れない。
// OP-02: 空の表は「誰も居ない」であり、実行エラーではない。
// OP-03: 空文字と改行を含む値は集合に入らない。
// OP-04: 未構成のDirectoryは実行エラーであり、「誰も居ない」に化けない。
// OP-05: 表が無いときは実行エラーである。設定漏れが「不在」に化けない。
func TestDirectoryReadsTheOrganizationPersonTable(t *testing.T) {
	pool, closePool := requireDSN(t)
	defer closePool()
	ctx := context.Background()

	makeTable(t, pool, "public.org_person_probe",
		"person-0042", "person-0007", "person-0042", "", "bad\nid")
	dir, err := orgpersonpostgres.New(pool, "public", "org_person_probe", "person_id")
	if err != nil {
		t.Fatal(err)
	}
	ids, err := dir.PersonIDs(ctx)
	if err != nil {
		t.Fatalf("a readable table must produce a set: %v", err)
	}
	if !ids["person-0042"] || !ids["person-0007"] {
		t.Fatalf("present persons are missing: %v", ids)
	}
	if len(ids) != 2 {
		t.Fatalf("ids=%v want exactly the two distinct present persons", ids)
	}
	if ids[""] || ids["bad\nid"] {
		t.Fatalf("a valueless or control-character identity must not enter the set: %v", ids)
	}

	// orgperson.Check とつながる。
	present, err := orgperson.Check(ctx, dir, "person-0042")
	if err != nil || present.Outcome != orgperson.OutcomePresent {
		t.Fatalf("orgperson.Check through the directory: %+v err=%v", present, err)
	}
	absent, err := orgperson.Check(ctx, dir, "person-9999")
	if err != nil || absent.Outcome != orgperson.OutcomeAbsent {
		t.Fatalf("orgperson.Check through the directory: %+v err=%v", absent, err)
	}

	// OP-02: 空の表。
	makeTable(t, pool, "public.org_person_probe")
	ids, err = dir.PersonIDs(ctx)
	if err != nil {
		t.Fatalf("an empty table is nobody, not a failure: %v", err)
	}
	if len(ids) != 0 {
		t.Fatalf("ids=%v want empty", ids)
	}

	// OP-05: 表が無い。
	if _, err := pool.Exec(ctx, `DROP TABLE public.org_person_probe`); err != nil {
		t.Fatal(err)
	}
	if _, err := dir.PersonIDs(ctx); err == nil {
		t.Fatal("a missing table must be an execution error, not an empty set")
	}
}

// OP-04: 未構成のDirectoryは実行エラーである。
func TestDirectoryFailsClosedWhenNotConfigured(t *testing.T) {
	var unconfigured orgpersonpostgres.Directory
	if _, err := unconfigured.PersonIDs(context.Background()); err == nil {
		t.Fatal("an unconfigured directory must fail closed")
	}
}

// OP-06: 識別子の形でない名前は構成時に拒否される。SQLへの埋め込みを
// 検証できる形に保つためである。
func TestDirectoryRefusesInvalidIdentifiers(t *testing.T) {
	if _, err := orgpersonpostgres.New(nil, "public", "org; DROP TABLE x", "person_id"); err == nil {
		t.Fatal("an invalid table name must be refused at construction")
	}
	if _, err := orgpersonpostgres.New(nil, "public", "ok_table", ""); err == nil {
		t.Fatal("an empty column name must be refused at construction")
	}
	if _, err := orgpersonpostgres.New(nil, "", "ok_table", "ok_column"); err == nil {
		t.Fatal("an empty schema name must be refused at construction")
	}
}
