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
	readDSNEnv     = "TEI_CONSUMER_READ_PG_DSN"
	readConfirmEnv = "TEI_CONSUMER_READ_PG_CONFIRM_ISOLATED"
	readConfirmDB  = "tei_consumer_read"
)

func requireReadDSN(t *testing.T) (*pgxpool.Pool, func()) {
	t.Helper()
	dsn := os.Getenv(readDSNEnv)
	if dsn == "" {
		t.Skip("requires a dedicated PostgreSQL database; skip is not a pass")
	}
	if os.Getenv(readConfirmEnv) != readConfirmDB {
		t.Fatalf("%s must be %q to confirm the database is disposable", readConfirmEnv, readConfirmDB)
	}
	pool, err := pgxpool.New(context.Background(), dsn)
	if err != nil {
		t.Fatal(err)
	}
	var db string
	if err := pool.QueryRow(context.Background(), `SELECT current_database()`).Scan(&db); err != nil {
		t.Fatal(err)
	}
	if db != readConfirmDB {
		t.Fatalf("connected database is %q, want %q", db, readConfirmDB)
	}
	return pool, func() { pool.Close() }
}

func makeReadTable(t *testing.T, pool *pgxpool.Pool, name string, rows map[string]string) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), `DROP TABLE IF EXISTS `+name); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(context.Background(), `CREATE TABLE `+name+` (
		resource_id text PRIMARY KEY,
		payload text NOT NULL)`); err != nil {
		t.Fatal(err)
	}
	for resource, payload := range rows {
		if _, err := pool.Exec(context.Background(), `INSERT INTO `+name+` (resource_id, payload) VALUES ($1,$2)`,
			resource, payload); err != nil {
			t.Fatal(err)
		}
	}
}

// RT-01: 記録された本体を、読めたまま返す（整形・解析をしない）。
// RT-02: 行が無い資源は found=false であり、実行エラーではない。
// RT-03: 表が無いときは実行エラーである。
// RT-04: 未構成・nilプール・空のresourceは実行エラーまたは構成時の拒否。
func TestReadTableReadsTheRecordedPayload(t *testing.T) {
	pool, closePool := requireReadDSN(t)
	defer closePool()
	ctx := context.Background()

	makeReadTable(t, pool, "public.consumer_payloads_probe", map[string]string{
		"order-77": `{"orderId":"order-77","total":500}`,
	})
	table, err := ownerpostgres.NewReadTable(pool, "public", "consumer_payloads_probe", "resource_id", "payload")
	if err != nil {
		t.Fatal(err)
	}

	// RT-01: 読めたまま返す。
	payload, found, err := table.PayloadOf(ctx, "order-77")
	if err != nil || !found {
		t.Fatalf("payload=%s found=%v err=%v", payload, found, err)
	}
	if string(payload) != `{"orderId":"order-77","total":500}` {
		t.Fatalf("payload=%s want the recorded bytes unchanged", payload)
	}

	// RT-02: 行が無い資源。
	payload, found, err = table.PayloadOf(ctx, "order-no-such")
	if err != nil || found {
		t.Fatalf("a missing row must be found=false, not an error: payload=%s found=%v err=%v", payload, found, err)
	}

	// RT-03: 表が無い。
	if _, err := pool.Exec(ctx, `DROP TABLE public.consumer_payloads_probe`); err != nil {
		t.Fatal(err)
	}
	if _, _, err := table.PayloadOf(ctx, "order-77"); err == nil {
		t.Fatal("a missing table must be an execution error, not found=false")
	}
}

// RT-04: 構成の不備は構成時に拒否され、未構成は実行エラーである。
func TestReadTableFailsClosed(t *testing.T) {
	var unconfigured ownerpostgres.ReadTable
	if _, _, err := unconfigured.PayloadOf(context.Background(), "r"); err == nil {
		t.Fatal("an unconfigured read table must fail closed")
	}
	if _, err := ownerpostgres.NewReadTable(nil, "public", "t", "r", "p"); err == nil {
		t.Fatal("a nil pool must be refused at construction")
	}
	if _, err := ownerpostgres.NewReadTable(nil, "public", "t; DROP TABLE x", "r", "p"); err == nil {
		t.Fatal("an invalid table name must be refused at construction")
	}
	if _, err := ownerpostgres.NewReadTable(nil, "", "t", "r", "p"); err == nil {
		t.Fatal("an empty schema must be refused at construction")
	}
	if _, err := ownerpostgres.NewReadTable(nil, "public", "t", "r", ""); err == nil {
		t.Fatal("an empty payload column must be refused at construction")
	}
	pool, closePool := requireReadDSN(t)
	defer closePool()
	table, err := ownerpostgres.NewReadTable(pool, "public", "no_such_read_probe", "r", "p")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := table.PayloadOf(context.Background(), ""); err == nil {
		t.Fatal("an empty resource must be refused")
	}
}
