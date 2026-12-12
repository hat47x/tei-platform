package validationread_test

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"testing"

	_ "github.com/go-sql-driver/mysql"

	mysqlquery "tei/internal/driver/queryruntime/mysql"
	sqlquery "tei/internal/driver/queryruntime/sql"
	"tei/internal/environment"
	"tei/internal/ir"
	"tei/internal/query"
	"tei/internal/realization"
	"tei/internal/workspace"
)

// D1's third engine: the same business requirement — the reference Workspace's
// `find_by_order` read of an order's lines — realized on MySQL, with the
// answers compared against the same independent Expected the SQLite and
// PostgreSQL halves pin.
//
// Why a third engine adds information rather than repeats the second: the
// answer each provider gives depends on the value shape its driver hands over,
// and MySQL's differs from both measured providers. Measured on MySQL 8.4.11
// with go-sql-driver/mysql v1.9.3, a DECIMAL(12,3) arrives as "2.500" — the
// declared scale is preserved, exactly as PostgreSQL's numeric(12,3) does and
// unlike SQLite's TEXT, which keeps the digits but not the scale ("2.5"). The
// test states that difference and still requires the same three-valued Rule
// answers, because D1 compares answers, not value spellings.
const (
	d1MySQLDatabaseName = "tei_mysql_e2e"
	d1MySQLDSNVariable  = "TEI_VALIDATION_READ_MYSQL_DSN"
	d1MySQLConfirmation = "TEI_VALIDATION_READ_MYSQL_CONFIRM_ISOLATED"
)

// d1MySQLRealization is the MySQL reading of the same business requirement.
//
// The columns and the parameter name are the reference declaration's, and the
// SQL text is the same as PostgreSQL's except for the namespace: MySQL's schema
// is the database itself, so the table is named by the database the disposable
// fixture provides. The `:order_id` token is TEI's named parameter; the MySQL
// Runner rewrites it to the positional `?` the driver requires (measured: the
// driver refuses sql.Named with "does not support the use of Named
// Parameters").
func d1MySQLRealization() realization.ContractQuerySQLRealization {
	return realization.ContractQuerySQLRealization{
		Target: realization.ContractQueryTarget{
			Database: "sales_core",
			Contract: "sales_core.order_line",
			Query:    "find_by_order",
		},
		Provider: environment.ProviderMySQL,
		Source: `SELECT
    order_line_id,
    line_number,
    item_code,
    quantity,
    unit_price,
    shipped_on
FROM tei_mysql_e2e.order_lines
WHERE order_id = :order_id
ORDER BY line_number, order_line_id;`,
		Inputs: []realization.ContractQueryInputParameterMapping{
			{Input: "order_id", Parameter: "order_id"},
		},
		ResultColumns: d1ResultColumns(),
	}
}

// d1MySQLOpen opens the disposable MySQL database, checks it is the isolated
// one, and seeds the same business rows in the same declared shapes the
// PostgreSQL half seeds: BIGINT identifiers, DECIMAL(12,3)/DECIMAL(12,2)
// amounts, VARCHAR codes and a DATE.
//
// The seed is hand-written rather than rendered from the mappings, the same way
// the PostgreSQL half seeds its table: what D1 compares is the answer, and the
// renderer's DDL for these declarations is fixed separately by
// internal/database/providers/mysql's convergence round trip.
func d1MySQLOpen(t *testing.T) *sql.DB {
	t.Helper()
	dsn := os.Getenv(d1MySQLDSNVariable)
	if dsn == "" {
		t.Skip("D1 MySQL third engine NOT RUN: " + d1MySQLDSNVariable + " unset")
	}
	if os.Getenv(d1MySQLConfirmation) != d1MySQLDatabaseName {
		t.Fatal("refusing to create order_lines without the explicit disposable database confirmation (want " +
			d1MySQLConfirmation + "=" + d1MySQLDatabaseName + ")")
	}
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		t.Fatalf("cannot initialize the MySQL driver: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	var name string
	if err := db.QueryRow("SELECT DATABASE()").Scan(&name); err != nil || name != d1MySQLDatabaseName {
		t.Fatalf("isolated database check failed: actual=%q err=%v", name, err)
	}
	drops := []string{
		"DROP TABLE IF EXISTS `tei_mysql_e2e`.`order_lines`",
		"DROP TABLE IF EXISTS `tei_mysql_e2e`.`orders`",
		"DROP TABLE IF EXISTS `tei_mysql_e2e`.`customers`",
	}
	for _, statement := range drops {
		if _, err := db.Exec(statement); err != nil {
			t.Fatalf("reset order_lines: %v", err)
		}
	}
	t.Cleanup(func() {
		for _, statement := range drops {
			_, _ = db.ExecContext(context.Background(), statement)
		}
	})
	seed := []string{
		"CREATE TABLE `tei_mysql_e2e`.`customers` (customer_id BIGINT PRIMARY KEY, customer_name VARCHAR(50) NOT NULL)",
		"CREATE TABLE `tei_mysql_e2e`.`orders` (order_id BIGINT PRIMARY KEY, customer_id BIGINT NOT NULL, status VARCHAR(20) NOT NULL, CONSTRAINT orders_customer_fk FOREIGN KEY (customer_id) REFERENCES `tei_mysql_e2e`.`customers`(customer_id))",
		"CREATE TABLE `tei_mysql_e2e`.`order_lines` (order_line_id BIGINT PRIMARY KEY, order_id BIGINT NOT NULL, line_number BIGINT NOT NULL, item_code VARCHAR(20) NOT NULL, quantity DECIMAL(12,3) NOT NULL, unit_price DECIMAL(12,2) NOT NULL, shipped_on DATE, CONSTRAINT order_lines_order_fk FOREIGN KEY (order_id) REFERENCES `tei_mysql_e2e`.`orders`(order_id))",
		"INSERT INTO `tei_mysql_e2e`.`customers` VALUES (1, 'Ana')",
		"INSERT INTO `tei_mysql_e2e`.`orders` VALUES (1001, 1, 'submitted'), (1002, 1, 'draft')",
		"INSERT INTO `tei_mysql_e2e`.`order_lines` VALUES (11, 1001, 1, 'ITEM-A', 2.5, 1000, '2026-04-01'), (12, 1001, 2, 'ITEM-B', 1, 500.5, NULL), (13, 1001, 3, 'ITEM-C', 0, 10, '2026-04-03'), (21, 1002, 1, 'ITEM-A', 1, 100, NULL)",
	}
	for _, statement := range seed {
		if _, err := db.Exec(statement); err != nil {
			t.Fatalf("seeding MySQL failed:\n  %s\n%v", statement, err)
		}
	}
	return db
}

// TestD1TheSameRequirementAnswersTheSameOnMySQL is the third engine's half of
// D1: the same business requirement, realized on MySQL, answering the same
// three-valued Rule results the other two providers answer.
func TestD1TheSameRequirementAnswersTheSameOnMySQL(t *testing.T) {
	world := d1MySQLWorld(t)
	db := d1MySQLOpen(t)
	executor := sqlquery.Executor{
		Provider: environment.ProviderMySQL,
		Runner:   mysqlquery.Runner{DB: db},
		Realizations: []realization.ContractQuerySQLRealization{
			d1MySQLRealization(),
		},
	}

	observed := d1Execute(t, world, executor, "database.query.mysql", 1001)
	if len(observed.Execution.Result.Rows) != 3 {
		t.Fatalf("rows=%#v", observed.Execution.Result.Rows)
	}

	// The declared scale is preserved by MySQL where SQLite's TEXT is not:
	// DECIMAL(12,3) hands over "2.500", while SQLite handed over "2.5". The
	// difference is stated rather than smoothed away, and the Rule answers
	// below must still agree.
	if got := observed.Execution.Result.Rows[0].Attributes["sales.order_line.quantity"]; got != "2.500" {
		t.Fatalf("MySQL handed over quantity %v, want the declared scale \"2.500\" (PostgreSQL's numeric(12,3) form)", got)
	}
	if got := observed.Execution.Result.Rows[0].Attributes["sales.order_line.order_line_id"]; got != int64(11) {
		t.Fatalf("MySQL handed over order_line_id %v, want int64(11)", got)
	}
	// A DATE arrives as its text with no time and no zone: measured on 8.4.11,
	// DATE hands over []byte "2026-04-01", which the semantic boundary reads as
	// the same calendar day SQLite's TEXT and PostgreSQL's date carry.
	if got := observed.Execution.Result.Rows[0].Attributes["sales.order_line.shipped_on"]; got != "2026-04-01" {
		t.Fatalf("MySQL handed over shipped_on %v, want the calendar day text \"2026-04-01\"", got)
	}

	sameAnswers(t, "order 1001 (mysql)", d1Answers(t, world, observed.Execution), []string{
		"sales.order_line.quantity_positive: rows satisfied, satisfied, not-satisfied",
		"sales.order.lines.line_number_unique: relation satisfied",
		"sales.order_line.line_number_positive: rows satisfied, satisfied, satisfied",
	})
}

// d1MySQLWorld loads the MySQL variant of the reference Workspace.
func d1MySQLWorld(t *testing.T) ir.World {
	t.Helper()
	root := mysqlVariantWorkspace(t)
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatalf("the MySQL-variant Workspace did not load: %v", err)
	}
	return loaded.World
}

// mysqlVariantWorkspace copies the reference Workspace to a temporary directory
// and points the same declarations at MySQL. The changes are the ones a person
// makes to run the same database on MySQL; the mappings, rules, contracts and
// queries stay byte-identical:
//
//   - the instance's provider becomes mysql;
//   - a plugin declaring the MySQL contract-query capability is added and
//     joined to the bundle, because a capability is provider-owned;
//   - the executor binding names that capability;
//   - the SQL realization names its provider and its table's namespace, which
//     on MySQL is the disposable database itself.
func mysqlVariantWorkspace(t *testing.T) string {
	t.Helper()
	source := filepath.Join(repositoryRoot(t), "reference", "workspace")
	root := filepath.Join(t.TempDir(), "d1-mysql-workspace")
	if err := os.CopyFS(root, os.DirFS(source)); err != nil {
		t.Fatalf("copying the reference Workspace failed: %v", err)
	}

	// 1. The instance runs on MySQL.
	envPath := filepath.Join(root, "environments", "development", "environment.tei")
	if err := replaceInFile(envPath, "provider postgres", "provider mysql"); err != nil {
		t.Fatal(err)
	}

	// 2. The capability is provider-owned, so MySQL has one of its own.
	pluginDir := filepath.Join(root, "plugins", "tei-database-mysql", "1.0.0")
	if err := os.MkdirAll(pluginDir, 0o755); err != nil {
		t.Fatal(err)
	}
	plugin := "plugin tei.database.mysql v1.0.0 {\n\truntime builtin\n\n\tprovides database-provider database.mysql {\n\t\tprovider mysql\n\t}\n\n\tprovides contract-query-executor database.query.mysql {\n\t\tprovider mysql\n\t}\n}\n"
	if err := os.WriteFile(filepath.Join(pluginDir, "plugin.tei"), []byte(plugin), 0o644); err != nil {
		t.Fatal(err)
	}
	bundlePath := filepath.Join(root, "bundles", "tei-reference-providers", "1.0.0", "bundle.tei")
	if err := replaceInFile(bundlePath, "    plugin tei.database.postgres ^1", "    plugin tei.database.postgres ^1\n    plugin tei.database.mysql ^1"); err != nil {
		t.Fatal(err)
	}

	// 3. The executor binding names the MySQL capability.
	bindingPath := filepath.Join(root, "environments", "development", "contract-query-executors", "order-line-find-by-order.tei")
	if err := replaceInFile(bindingPath, "executor database.query.postgres", "executor database.query.mysql"); err != nil {
		t.Fatal(err)
	}

	// 4. The realization names its provider and the namespace MySQL holds: the
	// database itself, which the disposable fixture is confirmed to be.
	realizationPath := filepath.Join(root, "databases", "sales-core", "query-realizations", "order-line-find-by-order.tei")
	if err := replaceInFile(realizationPath, `sql postgres file`, `sql mysql file`); err != nil {
		t.Fatal(err)
	}
	sqlPath := filepath.Join(root, "databases", "sales-core", "query-realizations", "order-line-find-by-order.sql")
	if err := replaceInFile(sqlPath, "FROM public.order_lines", "FROM tei_mysql_e2e.order_lines"); err != nil {
		t.Fatal(err)
	}
	return root
}

// d1MySQLCountRealization is the MySQL reading of the CTE+COUNT requirement:
// the lines of one order shipped on or after one day, counted per item code.
//
// The CTE and the count are the same shapes the SQLite and PostgreSQL halves
// write. The one place MySQL differs is the day comparison: measured on
// 8.4.11, a DATE column compared with the string the Contract input carries
// (`shipped_on >= '2026-04-01'`) answers the same rows as the explicit
// `CAST(... AS DATE)` form, so the realization carries no cast and the
// comparison is the database's own.
func d1MySQLCountRealization() realization.ContractQuerySQLRealization {
	return realization.ContractQuerySQLRealization{
		Target: realization.ContractQueryTarget{
			Database: "sales_core",
			Contract: "sales_core.order_line",
			Query:    "find_by_order_from_day",
		},
		Provider: environment.ProviderMySQL,
		Source: `WITH shipped AS (
    SELECT item_code, quantity
    FROM tei_mysql_e2e.order_lines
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

// d1MySQLJoinRealization is the MySQL reading of the JOIN fanout requirement:
// one customer's orders, each with its counted lines.
//
// MySQL runs with ONLY_FULL_GROUP_BY in its default sql_mode (measured on
// 8.4.11: the mode list includes it), so every selected column that is not
// aggregated must be named in GROUP BY. The realization groups by the order's
// key and its status — the two header columns it selects — and counts the joined
// lines, which satisfies the rule; the same statement under an incomplete GROUP
// BY would be refused by MySQL rather than answered.
func d1MySQLJoinRealization() realization.ContractQuerySQLRealization {
	return realization.ContractQuerySQLRealization{
		Target: realization.ContractQueryTarget{
			Database: "sales_core",
			Contract: "sales_core.order",
			Query:    "find_by_customer",
		},
		Provider: environment.ProviderMySQL,
		Source: `SELECT
    o.order_id,
    o.status,
    count(*) AS line_total
FROM tei_mysql_e2e.customers AS c
JOIN tei_mysql_e2e.orders AS o ON o.customer_id = c.customer_id
JOIN tei_mysql_e2e.order_lines AS l ON l.order_id = o.order_id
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

// TestD1ExtensionCountViaCTEAnswersTheSameOnMySQL is the CTE+COUNT extension on
// the third engine. The expected answer is the one the SQLite and PostgreSQL
// halves pin by hand from the seed — ITEM-A once, ITEM-C once, ITEM-B absent
// because it shipped without a date — and the counted answer must match it.
func TestD1ExtensionCountViaCTEAnswersTheSameOnMySQL(t *testing.T) {
	want := map[string]int64{"ITEM-A": 1, "ITEM-C": 1}
	world := d1MySQLWorld(t)
	db := d1MySQLOpen(t)
	executor := sqlquery.Executor{
		Provider: environment.ProviderMySQL,
		Runner:   mysqlquery.Runner{DB: db},
		Realizations: []realization.ContractQuerySQLRealization{
			d1MySQLCountRealization(),
		},
	}
	result, err := executor.ExecuteContractQuery(
		context.Background(), d1CountTarget(), d1CountContract(),
		map[string]any{"order_id": int64(1001), "ordered_on": "2026-04-01"},
	)
	if err != nil {
		t.Fatalf("the CTE+COUNT read failed on MySQL: %v", err)
	}
	d1CompareCountRows(t, world, result, want)
}

// TestD1ExtensionJoinFanoutAnswersTheSameOnMySQL is the JOIN fanout extension on
// the third engine: customer 1's two orders, each with its counted lines, where
// order 1001 has three lines and order 1002 has one.
func TestD1ExtensionJoinFanoutAnswersTheSameOnMySQL(t *testing.T) {
	want := map[string]int64{"submitted": 3, "draft": 1}
	db := d1MySQLOpen(t)
	executor := sqlquery.Executor{
		Provider: environment.ProviderMySQL,
		Runner:   mysqlquery.Runner{DB: db},
		Realizations: []realization.ContractQuerySQLRealization{
			d1MySQLJoinRealization(),
		},
	}
	result, err := executor.ExecuteContractQuery(
		context.Background(), d1JoinTarget(), d1JoinContract(),
		map[string]any{"customer_id": int64(1)},
	)
	if err != nil {
		t.Fatalf("the JOIN fanout read failed on MySQL: %v", err)
	}
	d1CompareJoinRows(t, result, want)
}

// d1MySQLOrderRealization reads the same lines of one order ordered by the
// amount (unit_price) instead of by line number. It names the same query the
// direct read targets, so the Workspace's binding and result mapping apply
// unchanged; only the ORDER BY differs.
func d1MySQLOrderRealization() realization.ContractQuerySQLRealization {
	return realization.ContractQuerySQLRealization{
		Target: realization.ContractQueryTarget{
			Database: "sales_core",
			Contract: "sales_core.order_line",
			Query:    "find_by_order",
		},
		Provider: environment.ProviderMySQL,
		Source: `SELECT
    order_line_id,
    line_number,
    item_code,
    quantity,
    unit_price,
    shipped_on
FROM tei_mysql_e2e.order_lines
WHERE order_id = :order_id
ORDER BY unit_price;`,
		Inputs: []realization.ContractQueryInputParameterMapping{
			{Input: "order_id", Parameter: "order_id"},
		},
		ResultColumns: d1ResultColumns(),
	}
}
