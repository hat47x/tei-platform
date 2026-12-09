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
	columnDSNEnv     = "TEI_CONSUMER_COLUMN_PG_DSN"
	columnConfirmEnv = "TEI_CONSUMER_COLUMN_PG_CONFIRM_ISOLATED"
	columnConfirmDB  = "tei_consumer_column"
)

func requireColumnDSN(t *testing.T) (*pgxpool.Pool, func()) {
	t.Helper()
	dsn := os.Getenv(columnDSNEnv)
	if dsn == "" {
		t.Skip("requires a dedicated PostgreSQL database; skip is not a pass")
	}
	if os.Getenv(columnConfirmEnv) != columnConfirmDB {
		t.Fatalf("%s must be %q to confirm the database is disposable", columnConfirmEnv, columnConfirmDB)
	}
	pool, err := pgxpool.New(context.Background(), dsn)
	if err != nil {
		t.Fatal(err)
	}
	var db string
	if err := pool.QueryRow(context.Background(), `SELECT current_database()`).Scan(&db); err != nil {
		t.Fatal(err)
	}
	if db != columnConfirmDB {
		t.Fatalf("connected database is %q, want %q", db, columnConfirmDB)
	}
	return pool, func() { pool.Close() }
}

func makeColumnTable(t *testing.T, pool *pgxpool.Pool, name string, rows [][3]string) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), `DROP TABLE IF EXISTS `+name); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(context.Background(), `CREATE TABLE `+name+` (
		principal_id text NOT NULL,
		resource_id text NOT NULL,
		column_name text NOT NULL)`); err != nil {
		t.Fatal(err)
	}
	for _, r := range rows {
		if _, err := pool.Exec(context.Background(), `INSERT INTO `+name+` (principal_id, resource_id, column_name) VALUES ($1,$2,$3)`,
			r[0], r[1], r[2]); err != nil {
			t.Fatal(err)
		}
	}
}

// CT-01: 記録された列を読む。順序は読めた順序のまま。
// CT-02: 行が無い資源は found=false であり、実行エラーではない。
// CT-03: 空文字の列名は読み飛ばす。
// CT-04: 同じ列名が二回記録されていれば、二回返す（重複を除かない）。
// CT-05: 他のprincipalの行は返さない。
// CT-06: 表が無いときは実行エラーである。
func TestColumnTableReadsTheRecordedColumns(t *testing.T) {
	pool, closePool := requireColumnDSN(t)
	defer closePool()
	ctx := context.Background()

	makeColumnTable(t, pool, "public.consumer_columns_probe", [][3]string{
		{"principal-31", "order-77", "orderId"},
		{"principal-31", "order-77", "placedAt"},
		{"principal-31", "order-77", "total"},
		{"principal-31", "order-77", "orderId"},
		{"principal-31", "order-78", "orderId"},
		{"principal-32", "order-77", "secret"},
		{"principal-31", "order-79", ""},
	})
	table, err := ownerpostgres.NewColumnTable(pool, "public", "consumer_columns_probe", "principal_id", "resource_id", "column_name")
	if err != nil {
		t.Fatal(err)
	}

	// CT-01: 順序を保ち、重複を除かない。
	columns, found, err := table.ColumnsOf(ctx, "principal-31", "order-77")
	if err != nil || !found {
		t.Fatalf("columns=%v found=%v err=%v", columns, found, err)
	}
	want := []string{"orderId", "placedAt", "total", "orderId"}
	if len(columns) != len(want) {
		t.Fatalf("columns=%v want=%v (order and duplicates preserved)", columns, want)
	}
	for i := range want {
		if columns[i] != want[i] {
			t.Fatalf("columns=%v want=%v", columns, want)
		}
	}

	// CT-05: 他のprincipalの列は返さない。
	columns, found, err = table.ColumnsOf(ctx, "principal-32", "order-77")
	if err != nil {
		t.Fatal(err)
	}
	// principal-32 は order-77 に secret を1行持つので、それが返る。
	if !found || len(columns) != 1 || columns[0] != "secret" {
		t.Fatalf("principal-32 columns=%v found=%v", columns, found)
	}

	// CT-02: 行が無い資源。
	columns, found, err = table.ColumnsOf(ctx, "principal-31", "order-no-such")
	if err != nil || found {
		t.Fatalf("a missing row must be found=false, not an error: columns=%v found=%v err=%v", columns, found, err)
	}

	// CT-03: 空文字の列名のみの資源。
	columns, found, err = table.ColumnsOf(ctx, "principal-31", "order-79")
	if err != nil || found {
		t.Fatalf("a blank column name must read as not recorded: columns=%v found=%v err=%v", columns, found, err)
	}

	// CT-06: 表が無い。
	if _, err := pool.Exec(ctx, `DROP TABLE public.consumer_columns_probe`); err != nil {
		t.Fatal(err)
	}
	if _, _, err := table.ColumnsOf(ctx, "principal-31", "order-77"); err == nil {
		t.Fatal("a missing table must be an execution error, not found=false")
	}
}

// CT-07: 未構成のColumnTableは実行エラー、nilプールは構成時に拒否され、
// 空のprincipal・空のresourceは実行エラーである。
func TestColumnTableFailsClosed(t *testing.T) {
	var unconfigured ownerpostgres.ColumnTable
	if _, _, err := unconfigured.ColumnsOf(context.Background(), "p", "r"); err == nil {
		t.Fatal("an unconfigured column table must fail closed")
	}
	if _, err := ownerpostgres.NewColumnTable(nil, "public", "t", "p", "r", "c"); err == nil {
		t.Fatal("a nil pool must be refused at construction")
	}
	pool, closePool := requireColumnDSN(t)
	defer closePool()
	table, err := ownerpostgres.NewColumnTable(pool, "public", "no_such_table_probe", "p", "r", "c")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := table.ColumnsOf(context.Background(), "", "r"); err == nil {
		t.Fatal("an empty principal must be refused")
	}
	if _, _, err := table.ColumnsOf(context.Background(), "p", ""); err == nil {
		t.Fatal("an empty resource must be refused")
	}
}

// CT-08: 識別子の形でない名前は構成時に拒否される。
func TestColumnTableRefusesInvalidIdentifiers(t *testing.T) {
	if _, err := ownerpostgres.NewColumnTable(nil, "public", "t; DROP TABLE x", "p", "r", "c"); err == nil {
		t.Fatal("an invalid table name must be refused at construction")
	}
	if _, err := ownerpostgres.NewColumnTable(nil, "public", "t", "", "r", "c"); err == nil {
		t.Fatal("an empty principal column must be refused at construction")
	}
	if _, err := ownerpostgres.NewColumnTable(nil, "", "t", "p", "r", "c"); err == nil {
		t.Fatal("an empty schema must be refused at construction")
	}
}
