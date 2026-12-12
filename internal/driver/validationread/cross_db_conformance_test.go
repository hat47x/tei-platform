package validationread_test

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"
	_ "modernc.org/sqlite"

	_ "github.com/go-sql-driver/mysql"
	"tei/internal/core"
	"tei/internal/database"
	"tei/internal/driver"

	mysqlquery "tei/internal/driver/queryruntime/mysql"
	postgresquery "tei/internal/driver/queryruntime/postgres"
	sqlquery "tei/internal/driver/queryruntime/sql"
	sqlitequery "tei/internal/driver/queryruntime/sqlite"
	"tei/internal/driver/validationread"
	"tei/internal/environment"
	"tei/internal/ir"
	"tei/internal/query"
	"tei/internal/realization"
	"tei/internal/semantic/validationeval"
	"tei/internal/workspace"
)

// D1 of the cross-DB conformance plan (plan/design/DATA_PROVIDER_CROSS_DB_CONFORMANCE_2026-11.md):
// one business requirement 鬩包ｽｯ繝ｻ・ｶ驛｢譎｢・ｽ・ｻthe reference Workspace's `find_by_order` read of
// an order's lines 鬩包ｽｯ繝ｻ・ｶ驛｢譎｢・ｽ・ｻrealized on two providers, with the answers compared.
//
// What makes this D1 and not "we wrote the same SQL twice": the two
// realizations differ where the providers differ, and the test says where. The
// tables live in different namespaces (public vs main); decimal is carried by
// numeric on PostgreSQL and by TEXT on SQLite; the answers are then compared as
// the same business statement. A common SQL text alone would have answered
// nothing: each provider needs its own realization, and the comparison is of
// the answers, not of the SQL.

const d1SQLiteSchema = `
create table main.order_lines (
  order_line_id integer primary key,
  order_id      integer not null,
  line_number   integer not null,
  item_code     text not null,
  quantity      text not null,
  unit_price    text not null,
  shipped_on    text
);
`

// d1SQLiteJoinSchema adds the header tables a JOIN fanout read needs: one
// customer with two orders, each order carrying its own lines. The fanout is
// the business shape the read answers: joining the header to the lines repeats
// the header once per line, and the read must answer per line without losing
// the header's meaning.
const d1SQLiteJoinSchema = `
create table main.customers (
  customer_id   integer primary key,
  customer_name text not null
);
create table main.orders (
  order_id    integer primary key,
  customer_id integer not null references customers(customer_id),
  status      text not null
);
`

// d1SQLiteJoinSeed fills those headers and adds one line to order 1002, so the
// fanout read can distinguish the two orders by their counted lines.
const d1SQLiteJoinSeed = `
insert into main.customers values (1, 'Ana');
insert into main.orders values (1001, 1, 'submitted'), (1002, 1, 'draft');
insert into main.order_lines values (21, 1002, 1, 'ITEM-A', '1', '100', null);
`

// d1SQLiteSeed holds the same business rows as the PostgreSQL seed of
// postgres_path_test.go. The decimals are written the way the mapping stores
// them on SQLite: exact text. A value like 2.5 is stored as "2.5", not as
// numeric(12,3) would render it.
const d1SQLiteSeed = `
insert into main.order_lines values
  (11, 1001, 1, 'ITEM-A', '2.5',   '1000',   '2026-04-01'),
  (12, 1001, 2, 'ITEM-B', '1',     '500.5',  null),
  (13, 1001, 3, 'ITEM-C', '0',     '10',     '2026-04-03');
`

// d1SQLiteRealization is the SQLite reading of the same business requirement.
// The reference Workspace's own file reads public.order_lines; SQLite's catalog
// holds the table in main, so this realization names it there. The columns and
// the parameter name are the same as the reference declaration.
func d1SQLiteRealization() realization.ContractQuerySQLRealization {
	return realization.ContractQuerySQLRealization{
		Target: realization.ContractQueryTarget{
			Database: "sales_core",
			Contract: "sales_core.order_line",
			Query:    "find_by_order",
		},
		Provider: environment.ProviderSQLite,
		Source: `SELECT
    order_line_id,
    line_number,
    item_code,
    quantity,
    unit_price,
    shipped_on
FROM main.order_lines
WHERE order_id = :order_id
ORDER BY line_number, order_line_id;`,
		Inputs: []realization.ContractQueryInputParameterMapping{
			{Input: "order_id", Parameter: "order_id"},
		},
		ResultColumns: d1ResultColumns(),
	}
}

// d1SQLiteJoinRealization is the D1 JOIN fanout read: one customer's orders,
// each with its counted lines, joined from the header tables. The fanout is
// the business shape 窶・joining the header to the lines repeats the header once
// per line 窶・so the read groups by order and counts, instead of returning the
// repeated header rows raw. The dialect difference shows in the columns SQLite
// hands back (text for the date-like columns), not in the join itself.
func d1SQLiteJoinRealization() realization.ContractQuerySQLRealization {
	return realization.ContractQuerySQLRealization{
		Target: realization.ContractQueryTarget{
			Database: "sales_core",
			Contract: "sales_core.order",
			Query:    "find_by_customer",
		},
		Provider: environment.ProviderSQLite,
		Source: `SELECT
    o.order_id,
    o.status,
    count(*) AS line_total
FROM main.customers AS c
JOIN main.orders AS o ON o.customer_id = c.customer_id
JOIN main.order_lines AS l ON l.order_id = o.order_id
WHERE c.customer_id = :customer_id
GROUP BY o.order_id, o.status
ORDER BY o.order_id;`,
		Inputs: []realization.ContractQueryInputParameterMapping{
			{Input: "customer_id", Parameter: "customer_id"},
		},
		ResultColumns: []query.ResultColumnMapping{
			{Column: "order_id", Attribute: "sales.order.order_id"},
			{Column: "status", Attribute: "sales.order.status"},
			{Column: "line_total", Attribute: "sales.order.line_total"},
		},
	}
}

// carried through a CTE and a COUNT. It answers, for the lines of one order
// shipped on or after one day, how many lines each item code contributes 窶・// a business question neither the reference file nor the direct read above
// answers.
// d1SQLiteCountRealization is the D1 extension read: the same requirement
// carried through a CTE and a COUNT. It answers, for the lines of one order
// shipped on or after one day, how many lines each item code contributes 窶・// a business question neither the reference file nor the direct read above
// answers.
//
// The dialect is SQLite's own: the CTE carries the day-filtered rows, the
// parameter reaches inside it by name, and the count is returned as an integer
// column. What the comparison is of 窶・the counted answer, not the SQL 窶・is the
// same rule as the direct read.
func d1SQLiteCountRealization() realization.ContractQuerySQLRealization {
	return realization.ContractQuerySQLRealization{
		Target: realization.ContractQueryTarget{
			Database: "sales_core",
			Contract: "sales_core.order_line",
			Query:    "find_by_order_from_day",
		},
		Provider: environment.ProviderSQLite,
		Source: `WITH shipped AS (
    SELECT item_code, quantity
    FROM main.order_lines
    WHERE order_id = :order_id AND shipped_on >= :ordered_on
)
SELECT item_code, count(*) AS line_count
FROM shipped
GROUP BY item_code
ORDER BY item_code;`,
		Inputs: []realization.ContractQueryInputParameterMapping{
			{Input: "order_id", Parameter: "order_id"},
			{Input: "ordered_on", Parameter: "ordered_on"},
		},
		ResultColumns: []query.ResultColumnMapping{
			{Column: "item_code", Attribute: "sales.order_line.item_code"},
			{Column: "line_count", Attribute: "sales.order_line.line_count"},
		},
	}
}

func d1ResultColumns() []query.ResultColumnMapping {
	return []query.ResultColumnMapping{
		{Column: "order_line_id", Attribute: "sales.order_line.order_line_id"},
		{Column: "line_number", Attribute: "sales.order_line.line_number"},
		{Column: "item_code", Attribute: "sales.order_line.item_code"},
		{Column: "quantity", Attribute: "sales.order_line.quantity"},
		{Column: "unit_price", Attribute: "sales.order_line.unit_price"},
		{Column: "shipped_on", Attribute: "sales.order_line.shipped_on"},
	}
}

// d1SQLiteOpen opens a real SQLite file, creates the table and seeds the same
// business rows the PostgreSQL test seeds.
func d1SQLiteOpen(t *testing.T) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "d1.db"))
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })
	if _, err := db.Exec(d1SQLiteSchema + d1SQLiteJoinSchema + d1SQLiteJoinSeed + d1SQLiteSeed); err != nil {
		t.Fatalf("seeding SQLite failed: %v", err)
	}
	return db
}

// TestD1TheSameRequirementAnswersTheSameOnSQLite reads the reference
// requirement from a real SQLite database through the product path and pins the
// answers. The expected values are written from the seed above and the rules'
// meaning, not from the reader's output.
//
// PostgreSQL runs the other half of the comparison in
// TestD1TheSameRequirementAnswersTheSameOnPostgreSQL; the two answer lists are
// written to be compared by a reader side by side, and the equality that D1
// claims is claimed there, where both databases are actually observed.
func TestD1TheSameRequirementAnswersTheSameOnSQLite(t *testing.T) {
	world := d1SQLiteWorld(t)
	db := d1SQLiteOpen(t)
	executor := sqlquery.Executor{
		Provider: environment.ProviderSQLite,
		Runner:   sqlitequery.Runner{DB: db},
		Realizations: []realization.ContractQuerySQLRealization{
			d1SQLiteRealization(),
		},
	}

	observed := d1Execute(t, world, executor, "database.query.sqlite", 1001)
	if len(observed.Execution.Result.Rows) != 3 {
		t.Fatalf("rows=%#v", observed.Execution.Result.Rows)
	}
	// A SQLite driver hands an integer column back as int64 and the exact
	// decimal text back as the string it stored. The date is text on SQLite:
	// the mapping stores it as TEXT, and there is no moment type to read into.
	if got := observed.Execution.Result.Rows[0].Attributes["sales.order_line.quantity"]; got != "2.5" {
		t.Fatalf("SQLite handed over quantity %v, want the exact text \"2.5\"", got)
	}
	if got := observed.Execution.Result.Rows[0].Attributes["sales.order_line.order_line_id"]; got != int64(11) {
		t.Fatalf("SQLite handed over order_line_id %v, want int64(11)", got)
	}

	sameAnswers(t, "order 1001 (sqlite)", d1Answers(t, world, observed.Execution), []string{
		"sales.order_line.quantity_positive: rows satisfied, satisfied, not-satisfied",
		"sales.order.lines.line_number_unique: relation satisfied",
		"sales.order_line.line_number_positive: rows satisfied, satisfied, satisfied",
	})
}

// d1CountTarget and d1CountContract are the declaration the extension read
// answers: the reference Workspace's second query, whose contract carries two
// inputs and a many result.
func d1CountTarget() realization.ContractQueryTarget {
	return realization.ContractQueryTarget{
		Database: "sales_core",
		Contract: "sales_core.order_line",
		Query:    "find_by_order_from_day",
	}
}

func d1CountContract() database.QueryContract {
	return database.QueryContract{
		Name: "find_by_order_from_day",
		Inputs: []database.QueryInput{
			{Name: "order_id", Type: "sales.order_id"},
			{Name: "ordered_on", Type: "std.date"},
		},
		Result:            "sales.order_line",
		ResultCardinality: database.QueryResultMany,
	}
}

// TestD1ExtensionCountViaCTEAnswersTheSameOnBothProviders is the D1 extension:
// the same business question 窶・how many lines did each item code contribute to
// one order, among the lines shipped on or after one day 窶・carried through a
// CTE and a COUNT on both providers, with the answers compared.
//
// The counted answers are written by hand from the seed: order 1001 has three
// lines, of which two shipped on or after 2026-04-01 (ITEM-A once, ITEM-C
// once), and ITEM-B shipped without a date so it is not in the answer. SQLite
// reads its own file; PostgreSQL reads the reference Workspace's database.
func TestD1ExtensionCountViaCTEAnswersTheSameOnBothProviders(t *testing.T) {
	// The expected answer is the same table for both providers. This is the D1
	// claim: one requirement, one answer, two providers.
	want := map[string]int64{"ITEM-A": 1, "ITEM-C": 1}

	t.Run("sqlite", func(t *testing.T) {
		world := d1SQLiteWorld(t)
		db := d1SQLiteOpen(t)
		executor := sqlquery.Executor{
			Provider: environment.ProviderSQLite,
			Runner:   sqlitequery.Runner{DB: db},
			Realizations: []realization.ContractQuerySQLRealization{
				d1SQLiteCountRealization(),
			},
		}
		result, err := executor.ExecuteContractQuery(
			context.Background(), d1CountTarget(), d1CountContract(),
			map[string]any{"order_id": int64(1001), "ordered_on": "2026-04-01"},
		)
		if err != nil {
			t.Fatalf("the CTE+COUNT read failed on SQLite: %v", err)
		}
		d1CompareCountRows(t, world, result, want)
	})

	t.Run("postgres", func(t *testing.T) {
		dsn := os.Getenv("TEI_VALIDATION_READ_PG_DSN")
		if dsn == "" {
			t.Skip("D1 extension cross-DB comparison NOT RUN: TEI_VALIDATION_READ_PG_DSN unset")
		}
		if os.Getenv("TEI_VALIDATION_READ_PG_CONFIRM_ISOLATED") != "tei_validation_read_e2e" {
			t.Fatal("refusing to create public.order_lines without the explicit disposable database confirmation")
		}
		world := d1World(t)
		db := d1PostgresOpen(t)
		executor := sqlquery.Executor{
			Provider: environment.ProviderPostgres,
			Runner:   postgresquery.Runner{DB: db},
			Realizations: []realization.ContractQuerySQLRealization{
				d1PostgresCountRealization(),
			},
		}
		result, err := executor.ExecuteContractQuery(
			context.Background(), d1CountTarget(), d1CountContract(),
			map[string]any{"order_id": int64(1001), "ordered_on": "2026-04-01"},
		)
		if err != nil {
			t.Fatalf("the CTE+COUNT read failed on PostgreSQL: %v", err)
		}
		d1CompareCountRows(t, world, result, want)
	})
}

// d1CompareCountRows reads the mapped rows and requires the counted answer.
func d1CompareCountRows(t *testing.T, world ir.World, result driver.ContractQueryResult, want map[string]int64) {
	t.Helper()
	if len(result.Rows) == 0 {
		t.Fatal("the counted read answered no rows")
	}
	got := map[string]int64{}
	for _, row := range result.Rows {
		code, ok := row.Attributes["sales.order_line.item_code"]
		if !ok {
			t.Fatalf("a row does not carry the item code: %#v", row.Attributes)
		}
		count, ok := row.Attributes["sales.order_line.line_count"]
		if !ok {
			t.Fatalf("a row does not carry the count: %#v", row.Attributes)
		}
		codeText, isText := code.(string)
		if !isText {
			t.Fatalf("item code is %T, want string", code)
		}
		countNumber, isNumber := count.(int64)
		if !isNumber {
			t.Fatalf("count is %T, want int64", count)
		}
		got[codeText] = countNumber
	}
	if len(got) != len(want) {
		t.Fatalf("item codes=%#v, want %#v", got, want)
	}
	for code, wantCount := range want {
		if got[code] != wantCount {
			t.Fatalf("item %s counted %d, want %d", code, got[code], wantCount)
		}
	}
}

// d1PostgresOpen opens the disposable PostgreSQL named by the environment,
// checks it is the isolated one, and seeds the same business rows the direct
// read seeds. The extension reads share that table, so the counted answers
// compare against the same rows.
func d1PostgresOpen(t *testing.T) *sql.DB {
	t.Helper()
	dsn := os.Getenv("TEI_VALIDATION_READ_PG_DSN")
	if dsn == "" {
		t.Skip("D1 extension cross-DB comparison NOT RUN: TEI_VALIDATION_READ_PG_DSN unset")
	}
	if os.Getenv("TEI_VALIDATION_READ_PG_CONFIRM_ISOLATED") != "tei_validation_read_e2e" {
		t.Fatal("refusing to create public.order_lines without the explicit disposable database confirmation")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal("cannot initialize the PostgreSQL driver")
	}
	t.Cleanup(func() { _ = db.Close() })
	var name string
	if err := db.QueryRow(`select current_database()`).Scan(&name); err != nil || name != "tei_validation_read_e2e" {
		t.Fatalf("isolated database check failed: actual=%q err=%v", name, err)
	}
	if _, err := db.Exec(`drop table if exists public.order_lines, public.orders, public.customers cascade`); err != nil {
		t.Fatalf("reset order_lines: %v", err)
	}
	t.Cleanup(func() {
		_, _ = db.ExecContext(context.Background(), `drop table if exists public.order_lines, public.orders, public.customers cascade`)
	})
	seed := `
create table public.customers (
  customer_id   bigint primary key,
  customer_name varchar not null
);
create table public.orders (
  order_id    bigint primary key,
  customer_id bigint not null references public.customers(customer_id),
  status      varchar not null
);
create table public.order_lines (
  order_line_id bigint primary key,
  order_id      bigint not null references public.orders(order_id),
  line_number   bigint not null,
  item_code     varchar not null,
  quantity      numeric(12,3) not null,
  unit_price    numeric(12,2) not null,
  shipped_on    date
);
insert into public.customers values (1, 'Ana');
insert into public.orders values
  (1001, 1, 'submitted'),
  (1002, 1, 'draft');
insert into public.order_lines values
  (11, 1001, 1, 'ITEM-A', 2.5,   1000,   '2026-04-01'),
  (12, 1001, 2, 'ITEM-B', 1,     500.5,  null),
  (13, 1001, 3, 'ITEM-C', 0,     10,     '2026-04-03'),
  (21, 1002, 1, 'ITEM-A', 1,     100,    null);
`
	if _, err := db.Exec(seed); err != nil {
		t.Fatalf("seeding PostgreSQL failed: %v", err)
	}
	return db
}

func TestD1TheSameRequirementAnswersTheSameOnPostgreSQL(t *testing.T) {
	dsn := os.Getenv("TEI_VALIDATION_READ_PG_DSN")
	if dsn == "" {
		t.Skip("D1 cross-DB comparison NOT RUN: TEI_VALIDATION_READ_PG_DSN unset")
	}
	if os.Getenv("TEI_VALIDATION_READ_PG_CONFIRM_ISOLATED") != "tei_validation_read_e2e" {
		t.Fatal("refusing to create public.order_lines without the explicit disposable database confirmation")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal("cannot initialize the PostgreSQL driver")
	}
	t.Cleanup(func() { _ = db.Close() })
	var name string
	if err := db.QueryRow(`select current_database()`).Scan(&name); err != nil || name != "tei_validation_read_e2e" {
		t.Fatalf("isolated database check failed: actual=%q err=%v", name, err)
	}
	if _, err := db.Exec(`drop table if exists public.order_lines, public.orders, public.customers cascade`); err != nil {
		t.Fatalf("reset order_lines: %v", err)
	}
	t.Cleanup(func() {
		_, _ = db.ExecContext(context.Background(), `drop table if exists public.order_lines, public.orders, public.customers cascade`)
	})
	seed := `
create table public.customers (
  customer_id   bigint primary key,
  customer_name varchar not null
);
create table public.orders (
  order_id    bigint primary key,
  customer_id bigint not null references public.customers(customer_id),
  status      varchar not null
);
create table public.order_lines (
  order_line_id bigint primary key,
  order_id      bigint not null references public.orders(order_id),
  line_number   bigint not null,
  item_code     varchar not null,
  quantity      numeric(12,3) not null,
  unit_price    numeric(12,2) not null,
  shipped_on    date
);
insert into public.customers values (1, 'Ana');
insert into public.orders values
  (1001, 1, 'submitted'),
  (1002, 1, 'draft');
insert into public.order_lines values
  (11, 1001, 1, 'ITEM-A', 2.5,   1000,   '2026-04-01'),
  (12, 1001, 2, 'ITEM-B', 1,     500.5,  null),
  (13, 1001, 3, 'ITEM-C', 0,     10,     '2026-04-03'),
  (21, 1002, 1, 'ITEM-A', 1,     100,    null);
`
	if _, err := db.Exec(seed); err != nil {
		t.Fatalf("seeding PostgreSQL failed: %v", err)
	}

	world := d1World(t)
	executor := sqlquery.Executor{
		Provider: environment.ProviderPostgres,
		Runner:   postgresquery.Runner{DB: db},
		Realizations: []realization.ContractQuerySQLRealization{
			d1PostgresRealization(),
		},
	}

	observed := d1Execute(t, world, executor, "database.query.postgres", 1001)
	if len(observed.Execution.Result.Rows) != 3 {
		t.Fatalf("rows=%#v", observed.Execution.Result.Rows)
	}
	// numeric(12,3) arrives with its declared scale: 2.5 is "2.500". The value
	// equals SQLite's "2.5" after the scale each declaration gave it; that
	// equality of value, not of rendering, is what D1 compares.
	if got := observed.Execution.Result.Rows[0].Attributes["sales.order_line.quantity"]; got != "2.500" {
		t.Fatalf("PostgreSQL handed over quantity %v, want \"2.500\"", got)
	}

	sameAnswers(t, "order 1001 (postgres)", d1Answers(t, world, observed.Execution), []string{
		"sales.order_line.quantity_positive: rows satisfied, satisfied, not-satisfied",
		"sales.order.lines.line_number_unique: relation satisfied",
		"sales.order_line.line_number_positive: rows satisfied, satisfied, satisfied",
	})
}

// d1PostgresRealization is the PostgreSQL reading: the reference Workspace's
// own file, namespace and all.
func d1PostgresRealization() realization.ContractQuerySQLRealization {
	return realization.ContractQuerySQLRealization{
		Target: realization.ContractQueryTarget{
			Database: "sales_core",
			Contract: "sales_core.order_line",
			Query:    "find_by_order",
		},
		Provider: environment.ProviderPostgres,
		Source: `SELECT
    order_line_id,
    line_number,
    item_code,
    quantity,
    unit_price,
    shipped_on
FROM public.order_lines
WHERE order_id = :order_id
ORDER BY line_number, order_line_id;`,
		Inputs: []realization.ContractQueryInputParameterMapping{
			{Input: "order_id", Parameter: "order_id"},
		},
		ResultColumns: d1ResultColumns(),
	}
}

// d1PostgresCountRealization is the PostgreSQL reading of the same CTE+COUNT
// requirement. The CTE and the aggregation are written the way PostgreSQL
// carries them; the day comparison reads a real `date` column. The counted
// answer is what D1 compares against SQLite's.
func d1PostgresCountRealization() realization.ContractQuerySQLRealization {
	return realization.ContractQuerySQLRealization{
		Target: realization.ContractQueryTarget{
			Database: "sales_core",
			Contract: "sales_core.order_line",
			Query:    "find_by_order_from_day",
		},
		Provider: environment.ProviderPostgres,
		Source: `WITH shipped AS (
    SELECT item_code, quantity
    FROM public.order_lines
    WHERE order_id = :order_id AND shipped_on >= :ordered_on::date
)
SELECT item_code, count(*) AS line_count
FROM shipped
GROUP BY item_code
ORDER BY item_code;`,
		Inputs: []realization.ContractQueryInputParameterMapping{
			{Input: "order_id", Parameter: "order_id"},
			{Input: "ordered_on", Parameter: "ordered_on"},
		},
		ResultColumns: []query.ResultColumnMapping{
			{Column: "item_code", Attribute: "sales.order_line.item_code"},
			{Column: "line_count", Attribute: "sales.order_line.line_count"},
		},
	}
}

// d1PostgresJoinRealization is the PostgreSQL reading of the same JOIN fanout.
// The join itself is standard SQL; what differs from SQLite is the namespace
// (public) and the column types the driver hands back (bigint for the counted
// total is the same, but the date-like columns arrive as moments).
func d1PostgresJoinRealization() realization.ContractQuerySQLRealization {
	return realization.ContractQuerySQLRealization{
		Target: realization.ContractQueryTarget{
			Database: "sales_core",
			Contract: "sales_core.order",
			Query:    "find_by_customer",
		},
		Provider: environment.ProviderPostgres,
		Source: `SELECT
    o.order_id,
    o.status,
    count(*) AS line_total
FROM public.customers AS c
JOIN public.orders AS o ON o.customer_id = c.customer_id
JOIN public.order_lines AS l ON l.order_id = o.order_id
WHERE c.customer_id = :customer_id
GROUP BY o.order_id, o.status
ORDER BY o.order_id;`,
		Inputs: []realization.ContractQueryInputParameterMapping{
			{Input: "customer_id", Parameter: "customer_id"},
		},
		ResultColumns: []query.ResultColumnMapping{
			{Column: "order_id", Attribute: "sales.order.order_id"},
			{Column: "status", Attribute: "sales.order.status"},
			{Column: "line_total", Attribute: "sales.order.line_total"},
		},
	}
}

// d1World loads the shipped reference Workspace, the one whose requirement both
// halves realize. PostgreSQL needs no variant: the declarations already name
// public.* and provider postgres.
func d1World(t *testing.T) ir.World {
	t.Helper()
	loaded, err := workspace.Load(filepath.Join(repositoryRoot(t), "reference", "workspace"))
	if err != nil {
		t.Fatalf("the reference Workspace did not load: %v", err)
	}
	return loaded.World
}

// d1SQLiteWorld loads the reference Workspace with its database instance
// declared as provider sqlite: the same declarations as the shipped Workspace,
// with the one line a person changes when they run the same database on SQLite.
// Everything else 窶・the mappings that name public.*, the rules, the SQL
// realization 窶・is untouched, which is the point: the same standard
// description must resolve on both providers.
func d1SQLiteWorld(t *testing.T) ir.World {
	t.Helper()
	root := sqliteVariantWorkspace(t)
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatalf("the SQLite-variant Workspace did not load: %v", err)
	}
	return loaded.World
}

// sqliteVariantWorkspace copies the reference Workspace to a temporary
// directory and points the same declarations at SQLite. Four lines change, and
// they are the four a person changes to run the same database on SQLite; the
// mappings, rules, contracts and queries stay byte-identical:
//
//   - the instance's provider becomes sqlite;
//   - a plugin declaring the sqlite contract-query capability is added and
//     joined to the bundle, because a capability is provider-owned;
//   - the executor binding names that capability;
//   - the SQL realization names its provider and its table's namespace.
func sqliteVariantWorkspace(t *testing.T) string {
	t.Helper()
	source := filepath.Join(repositoryRoot(t), "reference", "workspace")
	root := filepath.Join(t.TempDir(), "d1-sqlite-workspace")
	if err := os.CopyFS(root, os.DirFS(source)); err != nil {
		t.Fatalf("copying the reference Workspace failed: %v", err)
	}

	// 1. The instance runs on SQLite.
	envPath := filepath.Join(root, "environments", "development", "environment.tei")
	if err := replaceInFile(envPath, "provider postgres", "provider sqlite"); err != nil {
		t.Fatal(err)
	}

	// 2. The capability is provider-owned, so SQLite has one of its own.
	pluginDir := filepath.Join(root, "plugins", "tei-database-sqlite", "1.0.0")
	if err := os.MkdirAll(pluginDir, 0o755); err != nil {
		t.Fatal(err)
	}
	plugin := "plugin tei.database.sqlite v1.0.0 {\n\truntime builtin\n\n\tprovides database-provider database.sqlite {\n\t\tprovider sqlite\n\t}\n\n\tprovides contract-query-executor database.query.sqlite {\n\t\tprovider sqlite\n\t}\n}\n"
	if err := os.WriteFile(filepath.Join(pluginDir, "plugin.tei"), []byte(plugin), 0o644); err != nil {
		t.Fatal(err)
	}
	bundlePath := filepath.Join(root, "bundles", "tei-reference-providers", "1.0.0", "bundle.tei")
	if err := replaceInFile(bundlePath, "    plugin tei.database.postgres ^1", "    plugin tei.database.postgres ^1\n    plugin tei.database.sqlite ^1"); err != nil {
		t.Fatal(err)
	}

	// 3. The executor binding names the SQLite capability.
	bindingPath := filepath.Join(root, "environments", "development", "contract-query-executors", "order-line-find-by-order.tei")
	if err := replaceInFile(bindingPath, "executor database.query.postgres", "executor database.query.sqlite"); err != nil {
		t.Fatal(err)
	}

	// 4. The realization names its provider and the namespace SQLite holds.
	realizationPath := filepath.Join(root, "databases", "sales-core", "query-realizations", "order-line-find-by-order.tei")
	if err := replaceInFile(realizationPath, `sql postgres file`, `sql sqlite file`); err != nil {
		t.Fatal(err)
	}
	sqlPath := filepath.Join(root, "databases", "sales-core", "query-realizations", "order-line-find-by-order.sql")
	if err := replaceInFile(sqlPath, "FROM public.order_lines", "FROM main.order_lines"); err != nil {
		t.Fatal(err)
	}
	return root
}

// replaceInFile replaces one exact occurrence and fails when the text is not
// there, so a Workspace whose shape changed stops the test instead of passing
// with a half-switched copy.
func replaceInFile(path, old, new string) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	switched := strings.Replace(string(raw), old, new, 1)
	if switched == string(raw) {
		return fmt.Errorf("%s does not contain %q", filepath.Base(path), old)
	}
	return os.WriteFile(path, []byte(switched), 0o644)
}

// d1Execute runs the reference header-detail Pattern through the given
// executor. The registry key is the executor capability the Workspace variant
// declares, so the lookup is the one the product resolves and not a key only
// the test knows.
func d1Execute(t *testing.T, world ir.World, executor sqlquery.Executor, capability string, orderID int64) driver.HeaderDetailContractQueryEnvironmentExecution {
	t.Helper()
	execution, err := driver.NewResolver(world).ExecuteHeaderDetailContractQueryInEnvironment(
		context.Background(),
		"development", "order_entry", "order_entry.order_lines",
		orderHeader(orderID), 0,
		driver.ContractQueryExecutorMap{
			{Environment: "development", Instance: "sales_core.dev", Capability: core.MustCanonicalID(capability)}: executor,
		},
	)
	if err != nil {
		t.Fatalf("the order lines were not read: %v", err)
	}
	return execution
}

// d1Answers asks every rule the Application uses and formats the answers the
// same way both halves write them.
func d1Answers(t *testing.T, world ir.World, execution driver.HeaderDetailContractQueryExecution) []string {
	t.Helper()
	detail, err := validationread.FromHeaderDetail(world.Semantics, execution, validationeval.CoverageComplete)
	if err != nil {
		t.Fatal(err)
	}
	rules, err := driver.NewResolver(world).ResolveApplicationValidations("order_entry")
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, rule := range rules {
		decisions, err := detail.Decide(rule, validationeval.Operators{})
		if err != nil {
			t.Fatalf("%s: %v", rule.ID, err)
		}
		if decisions.Relation != nil {
			out = append(out, string(rule.ID)+": relation "+told(*decisions.Relation))
			continue
		}
		rows := make([]string, 0, len(decisions.Rows))
		for _, decision := range decisions.Rows {
			rows = append(rows, told(decision))
		}
		out = append(out, string(rule.ID)+": rows "+strings.Join(rows, ", "))
	}
	return out
}

// TestD1ExtensionJoinFanoutAnswersTheSameOnBothProviders is the third D1
// extension: one customer's orders, each with its counted lines, joined from
// the header tables on both providers. The fanout is the business shape the
// read must handle: joining the header to the lines repeats the header once per
// line, so the read groups by order and counts instead of returning the
// repeated rows raw. The counted answers are written by hand from the seed:
// customer 1 holds order 1001 (three lines) and order 1002 (one line, seeded
// by the JOIN fixture), so the answer is submitted/3 and draft/1.
func TestD1ExtensionJoinFanoutAnswersTheSameOnBothProviders(t *testing.T) {
	want := map[string]int64{"submitted": 3, "draft": 1}

	t.Run("sqlite", func(t *testing.T) {
		world := d1SQLiteWorld(t)
		_ = world
		db := d1SQLiteOpen(t)
		executor := sqlquery.Executor{
			Provider: environment.ProviderSQLite,
			Runner:   sqlitequery.Runner{DB: db},
			Realizations: []realization.ContractQuerySQLRealization{
				d1SQLiteJoinRealization(),
			},
		}
		result, err := executor.ExecuteContractQuery(
			context.Background(), d1JoinTarget(), d1JoinContract(),
			map[string]any{"customer_id": int64(1)},
		)
		if err != nil {
			t.Fatalf("the JOIN fanout read failed on SQLite: %v", err)
		}
		d1CompareJoinRows(t, result, want)
	})

	t.Run("postgres", func(t *testing.T) {
		dsn := os.Getenv("TEI_VALIDATION_READ_PG_DSN")
		if dsn == "" {
			t.Skip("D1 extension cross-DB comparison NOT RUN: TEI_VALIDATION_READ_PG_DSN unset")
		}
		if os.Getenv("TEI_VALIDATION_READ_PG_CONFIRM_ISOLATED") != "tei_validation_read_e2e" {
			t.Fatal("refusing to create tables without the explicit disposable database confirmation")
		}
		db := d1PostgresOpen(t)
		executor := sqlquery.Executor{
			Provider: environment.ProviderPostgres,
			Runner:   postgresquery.Runner{DB: db},
			Realizations: []realization.ContractQuerySQLRealization{
				d1PostgresJoinRealization(),
			},
		}
		result, err := executor.ExecuteContractQuery(
			context.Background(), d1JoinTarget(), d1JoinContract(),
			map[string]any{"customer_id": int64(1)},
		)
		if err != nil {
			t.Fatalf("the JOIN fanout read failed on PostgreSQL: %v", err)
		}
		d1CompareJoinRows(t, result, want)
	})
}

// d1JoinTarget and d1JoinContract are the declaration the JOIN fanout read
// answers. The reference Workspace's own contract file declares
// `query find_by_id` on sales_core.order without a customer input, so this
// extension names the query it realizes rather than reusing a declaration that
// does not match.
func d1JoinTarget() realization.ContractQueryTarget {
	return realization.ContractQueryTarget{
		Database: "sales_core",
		Contract: "sales_core.order",
		Query:    "find_by_customer",
	}
}

func d1JoinContract() database.QueryContract {
	return database.QueryContract{
		Name: "find_by_customer",
		Inputs: []database.QueryInput{
			{Name: "customer_id", Type: "sales.customer_id"},
		},
		Result:            "sales.order",
		ResultCardinality: database.QueryResultMany,
	}
}

// d1CompareJoinRows reads the joined rows and requires the counted answer per
// order status. A join that dropped a line or counted one twice fails here.
func d1CompareJoinRows(t *testing.T, result driver.ContractQueryResult, want map[string]int64) {
	t.Helper()
	if len(result.Rows) != len(want) {
		t.Fatalf("rows=%d, want %d: %#v", len(result.Rows), len(want), result.Rows)
	}
	for _, row := range result.Rows {
		status, ok := row.Attributes["sales.order.status"]
		if !ok {
			t.Fatalf("a row does not carry the order status: %#v", row.Attributes)
		}
		statusText, isText := status.(string)
		if !isText {
			t.Fatalf("order status is %T, want string", status)
		}
		total, ok := row.Attributes["sales.order.line_total"]
		if !ok {
			t.Fatalf("a row does not carry the line total: %#v", row.Attributes)
		}
		totalNumber, isNumber := total.(int64)
		if !isNumber {
			t.Fatalf("line total is %T, want int64", total)
		}
		if want[statusText] != totalNumber {
			t.Fatalf("order %s counted %d lines, want %d", statusText, totalNumber, want[statusText])
		}
	}
}

// d1SQLiteOrderRealization and d1PostgresOrderRealization read the lines of one
// order ordered by the amount instead of by line number. Each names the same
// query the direct read targets, so the Workspace's binding and result mapping
// apply unchanged; only the ORDER BY differs.
func d1SQLiteOrderRealization() realization.ContractQuerySQLRealization {
	r := d1SQLiteRealization()
	r.Source = strings.ReplaceAll(r.Source, "ORDER BY line_number, order_line_id", "ORDER BY unit_price")
	r.Source = strings.ReplaceAll(r.Source, ";", "") + ";"
	return r
}

func d1PostgresOrderRealization() realization.ContractQuerySQLRealization {
	r := d1PostgresRealization()
	r.Source = strings.ReplaceAll(r.Source, "ORDER BY line_number, order_line_id", "ORDER BY unit_price")
	r.Source = strings.ReplaceAll(r.Source, ";", "") + ";"
	return r
}

// TestD1TheAmountOrderDiffersBetweenProviders is D1's ORDER comparison on three
// engines. The same lines of order 1001 are read with the same statement shape
// (identical apart from the namespace) and ordered by the amount, and what the
// engines do with that ORDER is measured rather than assumed:
//
//   - PostgreSQL's numeric(12,2) and MySQL's DECIMAL(12,2) compare as numbers,
//     so the order is 10.00, 500.50, 1000.00 — lines 13, 12, 11;
//   - SQLite stores the amount as TEXT (its only faithful carrier), so ORDER BY
//     compares the strings: "10" < "1000" < "500.5" — lines 13, 11, 12.
//
// The row set is the same on every engine; the order is not. That difference is
// the point of D1: a common SQL shape does not make the answers equivalent, and
// a caller that needs amount order on SQLite has to say so.
func TestD1TheAmountOrderDiffersBetweenProviders(t *testing.T) {
	const (
		wantNumericOrder = "13, 12, 11"
		wantTextOrder    = "13, 11, 12"
	)
	wantSet := []int64{11, 12, 13}
	orders := map[string][]int64{}

	t.Run("sqlite", func(t *testing.T) {
		world := d1SQLiteWorld(t)
		db := d1SQLiteOpen(t)
		executor := sqlquery.Executor{
			Provider: environment.ProviderSQLite,
			Runner:   sqlitequery.Runner{DB: db},
			Realizations: []realization.ContractQuerySQLRealization{
				d1SQLiteOrderRealization(),
			},
		}
		observed := d1Execute(t, world, executor, "database.query.sqlite", 1001)
		got := d1OrderedLineIDs(t, observed.Execution)
		orders["sqlite"] = got
		if formatted := formatIDs(got); formatted != wantTextOrder {
			t.Fatalf("SQLite ordered the lines %s, want the text order %s (TEXT comparison is lexicographic)", formatted, wantTextOrder)
		}
	})

	t.Run("postgres", func(t *testing.T) {
		if os.Getenv("TEI_VALIDATION_READ_PG_DSN") == "" {
			t.Skip("D1 order comparison NOT RUN on PostgreSQL: TEI_VALIDATION_READ_PG_DSN unset")
		}
		world := d1World(t)
		db := d1PostgresOpen(t)
		executor := sqlquery.Executor{
			Provider: environment.ProviderPostgres,
			Runner:   postgresquery.Runner{DB: db},
			Realizations: []realization.ContractQuerySQLRealization{
				d1PostgresOrderRealization(),
			},
		}
		observed := d1Execute(t, world, executor, "database.query.postgres", 1001)
		got := d1OrderedLineIDs(t, observed.Execution)
		orders["postgres"] = got
		if formatted := formatIDs(got); formatted != wantNumericOrder {
			t.Fatalf("PostgreSQL ordered the lines %s, want the numeric order %s", formatted, wantNumericOrder)
		}
	})

	t.Run("mysql", func(t *testing.T) {
		if os.Getenv("TEI_VALIDATION_READ_MYSQL_DSN") == "" {
			t.Skip("D1 order comparison NOT RUN on MySQL: TEI_VALIDATION_READ_MYSQL_DSN unset")
		}
		world := d1MySQLWorld(t)
		db := d1MySQLOpen(t)
		executor := sqlquery.Executor{
			Provider: environment.ProviderMySQL,
			Runner:   mysqlquery.Runner{DB: db},
			Realizations: []realization.ContractQuerySQLRealization{
				d1MySQLOrderRealization(),
			},
		}
		observed := d1Execute(t, world, executor, "database.query.mysql", 1001)
		got := d1OrderedLineIDs(t, observed.Execution)
		orders["mysql"] = got
		if formatted := formatIDs(got); formatted != wantNumericOrder {
			t.Fatalf("MySQL ordered the lines %s, want the numeric order %s", formatted, wantNumericOrder)
		}
	})

	// Whatever the order, the engines must have answered about the same rows.
	// Comparing the sets (not the sequences) is what lets the ORDER differ while
	// the requirement stays one requirement.
	sqlite, ok := orders["sqlite"]
	if !ok {
		t.Fatal("the SQLite half did not run, so the comparison has no baseline")
	}
	for name, got := range orders {
		t.Run("same set "+name, func(t *testing.T) {
			if !sameIDSet(got, wantSet) {
				t.Fatalf("%s answered about %s, want the same rows %s", name, formatIDs(got), formatIDs(wantSet))
			}
		})
	}
	_ = sqlite
}

// d1OrderedLineIDs reads the ordered line identifiers the Contract Query
// answered, in the order the engine returned them.
func d1OrderedLineIDs(t *testing.T, execution driver.HeaderDetailContractQueryExecution) []int64 {
	t.Helper()
	var out []int64
	for _, row := range execution.Result.Rows {
		value, ok := row.Attributes["sales.order_line.order_line_id"]
		if !ok {
			t.Fatalf("a row does not carry the line identifier: %#v", row.Attributes)
		}
		id, isInt := value.(int64)
		if !isInt {
			t.Fatalf("the line identifier is %T, want int64", value)
		}
		out = append(out, id)
	}
	if len(out) == 0 {
		t.Fatal("the ordered read answered no rows")
	}
	return out
}

func formatIDs(ids []int64) string {
	parts := make([]string, len(ids))
	for i, id := range ids {
		parts[i] = fmt.Sprintf("%d", id)
	}
	return strings.Join(parts, ", ")
}

func sameIDSet(got, want []int64) bool {
	if len(got) != len(want) {
		return false
	}
	gotCopy := append([]int64(nil), got...)
	wantCopy := append([]int64(nil), want...)
	sort.Slice(gotCopy, func(i, j int) bool { return gotCopy[i] < gotCopy[j] })
	sort.Slice(wantCopy, func(i, j int) bool { return wantCopy[i] < wantCopy[j] })
	for i := range gotCopy {
		if gotCopy[i] != wantCopy[i] {
			return false
		}
	}
	return true
}
