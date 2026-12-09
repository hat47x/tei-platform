package postgres_test

import (
	"context"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	ownerpostgres "tei/internal/security/consumerownrow/postgres"
)

// 実DBの契約。専用の使い捨てデータベースを要求する。SKIPは証拠ではない。
const (
	dsnEnv     = "TEI_CONSUMER_OWN_ROW_PG_DSN"
	confirmEnv = "TEI_CONSUMER_OWN_ROW_PG_CONFIRM_ISOLATED"
	confirmDB  = "tei_consumer_own_row"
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

func makeOwnerTable(t *testing.T, pool *pgxpool.Pool, name string, rows [][2]string) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), `DROP TABLE IF EXISTS `+name); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(context.Background(), `CREATE TABLE `+name+` (resource_id text NOT NULL, owner_principal text NOT NULL)`); err != nil {
		t.Fatal(err)
	}
	for _, r := range rows {
		if _, err := pool.Exec(context.Background(), `INSERT INTO `+name+` (resource_id, owner_principal) VALUES ($1,$2)`, r[0], r[1]); err != nil {
			t.Fatal(err)
		}
	}
}

// CO-01: 所有者が記録された行は、その所有者を返す。
// CO-02: 行が無い資源は found=false であり、実行エラーではない。
// CO-03: 所有者が空文字の行は、記録が無いのと同じ found=false になる。
//
//	空のprincipalとの比較で偽の一致を作らないためである。
//
// CO-04: 同じ資源に複数の所有者が記録されていれば実行エラーである。
//
//	所有者が一意に決まらない行を黙って片方にしない。
//
// CO-05: 表が無いときは実行エラーである。
func TestOwnerTableReadsTheRecordedOwner(t *testing.T) {
	pool, closePool := requireDSN(t)
	defer closePool()
	ctx := context.Background()

	makeOwnerTable(t, pool, "public.consumer_orders_probe", [][2]string{
		{"order-77", "principal-consumer-31"},
		{"order-78", "principal-consumer-32"},
		{"order-79", ""},
		{"order-80", "principal-consumer-31"},
		{"order-80", "principal-consumer-32"},
	})
	table, err := ownerpostgres.New(pool, "public", "consumer_orders_probe", "resource_id", "owner_principal")
	if err != nil {
		t.Fatal(err)
	}

	// CO-01
	owner, found, err := table.OwnerOf(ctx, "order-77")
	if err != nil || !found || owner != "principal-consumer-31" {
		t.Fatalf("owner=%q found=%v err=%v", owner, found, err)
	}
	// CO-02
	owner, found, err = table.OwnerOf(ctx, "order-no-such")
	if err != nil || found {
		t.Fatalf("a missing row must be found=false, not an error: owner=%q found=%v err=%v", owner, found, err)
	}
	// CO-03
	owner, found, err = table.OwnerOf(ctx, "order-79")
	if err != nil || found {
		t.Fatalf("an empty owner must read as not recorded: owner=%q found=%v err=%v", owner, found, err)
	}
	// CO-04
	if _, _, err := table.OwnerOf(ctx, "order-80"); err == nil {
		t.Fatal("a resource with two recorded owners must be an execution error")
	}

	// CO-05: 表が無い。
	if _, err := pool.Exec(ctx, `DROP TABLE public.consumer_orders_probe`); err != nil {
		t.Fatal(err)
	}
	if _, _, err := table.OwnerOf(ctx, "order-77"); err == nil {
		t.Fatal("a missing table must be an execution error, not found=false")
	}
}

// CO-06: 未構成のOwnerTableは実行エラー、nilプールは構成時に拒否され、
// 空のresourceは実行エラーである。
func TestOwnerTableFailsClosed(t *testing.T) {
	var unconfigured ownerpostgres.OwnerTable
	if _, _, err := unconfigured.OwnerOf(context.Background(), "r"); err == nil {
		t.Fatal("an unconfigured owner table must fail closed")
	}
	// nilプールは構成時に拒否される。検査時に初めて見つかる構成にすると、
	// 配備の不備が「要求の拒否」として現れる。
	if _, err := ownerpostgres.New(nil, "public", "t", "r", "o"); err == nil {
		t.Fatal("a nil pool must be refused at construction")
	}
	pool, closePool := requireDSN(t)
	defer closePool()
	table, err := ownerpostgres.New(pool, "public", "no_such_table_probe", "r", "o")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := table.OwnerOf(context.Background(), ""); err == nil {
		t.Fatal("an empty resource identity must be refused")
	}
}

// CO-07: 識別子の形でない名前は構成時に拒否される。
func TestOwnerTableRefusesInvalidIdentifiers(t *testing.T) {
	if _, err := ownerpostgres.New(nil, "public", "t; DROP TABLE x", "r", "o"); err == nil {
		t.Fatal("an invalid table name must be refused at construction")
	}
	if _, err := ownerpostgres.New(nil, "public", "t", "", "o"); err == nil {
		t.Fatal("an empty resource column must be refused at construction")
	}
	if _, err := ownerpostgres.New(nil, "", "t", "r", "o"); err == nil {
		t.Fatal("an empty schema must be refused at construction")
	}
}
