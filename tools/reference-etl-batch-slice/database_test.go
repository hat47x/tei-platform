package etlbatchslice_test

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"
	_ "modernc.org/sqlite"

	"tei/internal/semantic"
	"tei/internal/workspace"
	etlbatchslice "tei/tools/reference-etl-batch-slice"
)

// This is a REAL database read: rows are inserted into a SQLite file and read
// back through database/sql, then run through the same Filter 竊・Convert 竊・// Aggregate pipeline the file path uses.
//
// The expected summary below is the same hand-computed expectation the fixed TSV
// produces, because the database is seeded with the same business rows. That is
// the point: the pipeline's answer does not depend on whether its input came from
// a file or a database. A second expectation computed differently would be a
// second rule.
//
// SQLite is the repository's "local" provider (plan/NOW.md: 繧ｵ繝ｼ繝舌・縺ｯPostgreSQL縲・// 謇句・縺ｯSQLite). This does not substitute for a real PostgreSQL read; it is the
// provider that is actually reachable here.

// seedOrders creates a SQLite database holding the same seven orders the fixed
// TSV holds, in the same values.
func seedOrders(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "orders.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatalf("open the database: %v", err)
	}
	defer db.Close()
	if _, err := db.Exec(`CREATE TABLE orders (
		order_id TEXT PRIMARY KEY,
		customer TEXT NOT NULL,
		status TEXT NOT NULL,
		quantity INTEGER NOT NULL,
		unit_price TEXT NOT NULL,
		currency TEXT NOT NULL
	)`); err != nil {
		t.Fatalf("create the table: %v", err)
	}
	// decimal is stored as TEXT so the exact spelling survives the round trip.
	// A REAL column would have lost the scale the contract requires, which is
	// the difference this test would otherwise hide.
	rows := [][6]string{
		{"O-1001", "ACME", "accepted", "2", "1500.000", "JPY"},
		{"O-1002", "ACME", "accepted", "3", "1200.000", "JPY"},
		{"O-1003", "BETA", "accepted", "1", "10.000", "USD"},
		{"O-1004", "BETA", "draft", "5", "900.000", "JPY"},
		{"O-1005", "GAMMA", "accepted", "4", "2500.000", "EUR"},
		{"O-1006", "ACME", "cancelled", "7", "100.000", "JPY"},
		{"O-1007", "DELTA", "accepted", "2", "300.000", "USD"},
	}
	for _, row := range rows {
		if _, err := db.Exec(
			`INSERT INTO orders (order_id, customer, status, quantity, unit_price, currency) VALUES (?, ?, ?, ?, ?, ?)`,
			row[0], row[1], row[2], row[3], row[4], row[5],
		); err != nil {
			t.Fatalf("seed %s: %v", row[0], err)
		}
	}
	return path
}

// A real database read produces the same summary the hand-computed expectation
// names, so the pipeline's answer does not depend on the input being a file.
func TestARealDatabaseReadProducesTheExpectedSummary(t *testing.T) {
	databasePath := seedOrders(t)
	loaded, err := workspace.Load(workspaceRoot)
	if err != nil {
		t.Fatalf("load Workspace: %v", err)
	}
	data, err := etlbatchslice.DataOf(loaded.World, etlbatchslice.DefaultContractSpec().DataID)
	if err != nil {
		t.Fatal(err)
	}
	databaseReading, err := etlbatchslice.ReadDatabase(context.Background(), etlbatchslice.DatabaseSource{
		Driver: "sqlite",
		DSN:    databasePath,
		// The query selects the declared columns; the order is deliberately
		// different from the file's header so the header matching is exercised.
		Query: `SELECT order_id, customer, status, quantity, unit_price, currency FROM orders`,
	}, data, etlbatchslice.TypesOf(loaded.World.Semantics), etlbatchslice.ReadOptions{})
	if err != nil {
		t.Fatalf("read the database: %v", err)
	}

	reading := databaseReading.Reading
	if reading.Completeness != etlbatchslice.VComplete {
		t.Fatalf("completeness=%s, want complete; findings=%v", reading.Completeness, reading.Findings)
	}
	if reading.Counts.InputRows != 7 {
		t.Fatalf("inputRows=%d, want 7", reading.Counts.InputRows)
	}
	// The database read names the query and the database it was given.
	if databaseReading.QueryDigest == "" {
		t.Fatal("the read did not name its query")
	}
	if databaseReading.DatabaseRevision == "" {
		t.Fatal("the read did not name its database")
	}

	// Run the same transform the file path runs.
	contract := etlbatchslice.DefaultContract(mustRates(t))
	transformed, err := etlbatchslice.Transform(reading, contract)
	if err != nil {
		t.Fatalf("transform: %v", err)
	}
	summary := renderGroups(transformed.Groups)
	if summary != expectedSummary {
		t.Fatalf("a database read produced:\n%q\nwant:\n%q", summary, expectedSummary)
	}
	if transformed.Counts.Accepted != 5 || transformed.Counts.Filtered != 2 {
		t.Fatalf("counts=%+v, want 5 accepted and 2 filtered", transformed.Counts)
	}
}

// The database path and the file path agree about NULL: a NULL cell is an absent
// value, which makes the row undecided rather than rejected and is never read as
// zero.
func TestTheDatabasePathTreatsNullAsAbsent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nulls.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer db.Close()
	if _, err := db.Exec(`CREATE TABLE orders (
		order_id TEXT PRIMARY KEY, customer TEXT, status TEXT,
		quantity INTEGER, unit_price TEXT, currency TEXT)`); err != nil {
		t.Fatalf("create: %v", err)
	}
	// unit_price is NULL for this row.
	if _, err := db.Exec(`INSERT INTO orders (order_id, customer, status, quantity, unit_price, currency)
		VALUES ('O-9001', 'ACME', 'accepted', 2, NULL, 'JPY')`); err != nil {
		t.Fatalf("seed: %v", err)
	}
	loaded, err := workspace.Load(workspaceRoot)
	if err != nil {
		t.Fatal(err)
	}
	data, err := etlbatchslice.DataOf(loaded.World, etlbatchslice.DefaultContractSpec().DataID)
	if err != nil {
		t.Fatal(err)
	}
	databaseReading, err := etlbatchslice.ReadDatabase(context.Background(), etlbatchslice.DatabaseSource{
		Driver: "sqlite", DSN: path,
		Query: `SELECT order_id, customer, status, quantity, unit_price, currency FROM orders`,
	}, data, etlbatchslice.TypesOf(loaded.World.Semantics), etlbatchslice.ReadOptions{})
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	reading := databaseReading.Reading
	// The row is undecided (a value is absent) rather than rejected (a value was
	// the wrong type). NULL is not a type error and not a zero.
	if reading.Counts.Undecided != 1 {
		t.Fatalf("undecided=%d, want 1 for the NULL unit_price; outcomes=%+v",
			reading.Counts.Undecided, reading.Outcomes)
	}
	if reading.Counts.Rejected != 0 {
		t.Fatalf("rejected=%d, want 0: a NULL is not a wrong type", reading.Counts.Rejected)
	}
	var thoughtZero bool
	for _, group := range mustTransform(t, reading).Groups {
		if group.Key == "ACME" && group.AmountJPY != "0.000" {
			thoughtZero = true
		}
	}
	if thoughtZero {
		t.Fatal("a NULL price was converted to an amount; NULL is not zero")
	}
}

// A query whose columns do not match the Data reports the same finding the file
// path reports, because both go through Read.
func TestADatabaseColumnMismatchUsesTheSameFindings(t *testing.T) {
	path := filepath.Join(t.TempDir(), "wrong.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer db.Close()
	if _, err := db.Exec(`CREATE TABLE orders (order_id TEXT, customer TEXT, note TEXT)`); err != nil {
		t.Fatalf("create: %v", err)
	}
	loaded, err := workspace.Load(workspaceRoot)
	if err != nil {
		t.Fatal(err)
	}
	data, err := etlbatchslice.DataOf(loaded.World, etlbatchslice.DefaultContractSpec().DataID)
	if err != nil {
		t.Fatal(err)
	}
	databaseReading, err := etlbatchslice.ReadDatabase(context.Background(), etlbatchslice.DatabaseSource{
		Driver: "sqlite", DSN: path,
		Query: `SELECT order_id, customer, note FROM orders`,
	}, data, etlbatchslice.TypesOf(loaded.World.Semantics), etlbatchslice.ReadOptions{})
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	var unknown, missing int
	for _, finding := range databaseReading.Reading.Findings {
		switch finding.Code {
		case "unknown-column":
			unknown++
		case "declared-column-missing":
			missing++
		}
	}
	if unknown != 1 {
		t.Fatalf("unknown-column findings=%d, want 1 (note); findings=%v",
			unknown, databaseReading.Reading.Findings)
	}
	if missing == 0 {
		t.Fatalf("no declared-column-missing finding; findings=%v", databaseReading.Reading.Findings)
	}
	// A read whose declared shape did not match is not a complete one.
	if databaseReading.Reading.Completeness != etlbatchslice.VPartial {
		t.Fatalf("completeness=%s, want partial after a header mismatch",
			databaseReading.Reading.Completeness)
	}
}

// An unreadable database is an error, not an empty result. "The database would
// not open" must not become "there were no rows".
func TestAnUnreadableDatabaseIsAnErrorNotAnEmptyRead(t *testing.T) {
	_, err := etlbatchslice.ReadDatabase(context.Background(), etlbatchslice.DatabaseSource{
		Driver: "sqlite",
		DSN:    filepath.Join(t.TempDir(), "does", "not", "exist", "x.db"),
		Query:  "SELECT 1",
	}, nil, nil, etlbatchslice.ReadOptions{})
	// A missing directory fails at open or at query time; either is an error.
	if err == nil {
		t.Fatal("an unreadable database produced a reading instead of an error")
	}
}

// The declared quality gate evaluates the database rows with the same answer it
// gives the file rows, because both paths run one Read. The expectation is the
// same 7/0/0 the file path produces: the database is seeded with the same
// business rows, so a second expectation computed differently would be a second
// rule.
func TestTheQualityGateEvaluatesTheDatabaseRowsLikeTheFileRows(t *testing.T) {
	databasePath := seedOrders(t)
	loaded, err := workspace.Load(workspaceRoot)
	if err != nil {
		t.Fatalf("load Workspace: %v", err)
	}
	data, err := etlbatchslice.DataOf(loaded.World, etlbatchslice.DefaultContractSpec().DataID)
	if err != nil {
		t.Fatal(err)
	}
	databaseReading, err := etlbatchslice.ReadDatabase(context.Background(), etlbatchslice.DatabaseSource{
		Driver: "sqlite", DSN: databasePath,
		Query: `SELECT order_id, customer, status, quantity, unit_price, currency FROM orders`,
	}, data, etlbatchslice.TypesOf(loaded.World.Semantics), etlbatchslice.ReadOptions{})
	if err != nil {
		t.Fatalf("read the database: %v", err)
	}
	quality, err := etlbatchslice.Quality(
		etlbatchslice.NamespaceSourceOf(loaded.World),
		data,
		etlbatchslice.RuleIDsOf(etlbatchslice.NamespaceSourceOf(loaded.World), data),
		databaseReading.Reading,
	)
	if err != nil {
		t.Fatalf("evaluate the quality gate: %v", err)
	}
	if len(quality.Rules) != 1 {
		t.Fatalf("rules=%d, want 1", len(quality.Rules))
	}
	rule := quality.Rules[0]
	if rule.Satisfied != 7 || rule.NotSatisfied != 0 || rule.Undecided != 0 {
		t.Fatalf("satisfied=%d notSatisfied=%d undecided=%d, want 7/0/0",
			rule.Satisfied, rule.NotSatisfied, rule.Undecided)
	}
	if len(quality.Rows) != 7 {
		t.Fatalf("quality rows=%d, want 7", len(quality.Rows))
	}
}

// A zero quantity in the database refuses the declared rule exactly as the file
// path refuses it: the gate is a property of the rows, not of where the rows
// came from.
func TestTheDatabasePathRefusesAZeroQuantityLikeTheFilePath(t *testing.T) {
	path := filepath.Join(t.TempDir(), "zero.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer db.Close()
	if _, err := db.Exec(`CREATE TABLE orders (
		order_id TEXT PRIMARY KEY, customer TEXT, status TEXT,
		quantity INTEGER, unit_price TEXT, currency TEXT)`); err != nil {
		t.Fatalf("create: %v", err)
	}
	if _, err := db.Exec(`INSERT INTO orders (order_id, customer, status, quantity, unit_price, currency)
		VALUES ('O-7001', 'ACME', 'accepted', 0, '100.000', 'JPY')`); err != nil {
		t.Fatalf("seed: %v", err)
	}
	loaded, err := workspace.Load(workspaceRoot)
	if err != nil {
		t.Fatal(err)
	}
	data, err := etlbatchslice.DataOf(loaded.World, etlbatchslice.DefaultContractSpec().DataID)
	if err != nil {
		t.Fatal(err)
	}
	databaseReading, err := etlbatchslice.ReadDatabase(context.Background(), etlbatchslice.DatabaseSource{
		Driver: "sqlite", DSN: path,
		Query: `SELECT order_id, customer, status, quantity, unit_price, currency FROM orders`,
	}, data, etlbatchslice.TypesOf(loaded.World.Semantics), etlbatchslice.ReadOptions{})
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	quality, err := etlbatchslice.Quality(
		etlbatchslice.NamespaceSourceOf(loaded.World),
		data,
		etlbatchslice.RuleIDsOf(etlbatchslice.NamespaceSourceOf(loaded.World), data),
		databaseReading.Reading,
	)
	if err != nil {
		t.Fatalf("evaluate the quality gate: %v", err)
	}
	if quality.Rules[0].NotSatisfied != 1 {
		t.Fatalf("notSatisfied=%d, want 1 for the zero quantity; %+v",
			quality.Rules[0].NotSatisfied, quality.Rules[0])
	}
	var refused bool
	for _, answer := range quality.Rows {
		for _, code := range answer.Codes {
			if code == "quality:etl.order_row.quantity_positive:not-satisfied" {
				refused = true
			}
		}
	}
	if !refused {
		t.Fatalf("no row carries the refusal: %+v", quality.Rows)
	}
}

// The read names its query, so two reads with the same rows but different SQL are
// distinguishable.
func TestTheQueryIsPartOfTheProvenance(t *testing.T) {
	path := seedOrders(t)
	loaded, err := workspace.Load(workspaceRoot)
	if err != nil {
		t.Fatal(err)
	}
	data, err := etlbatchslice.DataOf(loaded.World, etlbatchslice.DefaultContractSpec().DataID)
	if err != nil {
		t.Fatal(err)
	}
	first, err := etlbatchslice.ReadDatabase(context.Background(), etlbatchslice.DatabaseSource{
		Driver: "sqlite", DSN: path,
		Query: "SELECT order_id, customer, status, quantity, unit_price, currency FROM orders",
	}, data, etlbatchslice.TypesOf(loaded.World.Semantics), etlbatchslice.ReadOptions{})
	if err != nil {
		t.Fatal(err)
	}
	second, err := etlbatchslice.ReadDatabase(context.Background(), etlbatchslice.DatabaseSource{
		Driver: "sqlite", DSN: path,
		Query: "SELECT order_id, customer, status, quantity, unit_price, currency FROM orders WHERE status <> 'draft'",
	}, data, etlbatchslice.TypesOf(loaded.World.Semantics), etlbatchslice.ReadOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if first.QueryDigest == second.QueryDigest {
		t.Fatal("two different queries produced the same query digest")
	}
}

// mustRates reads the declared conversion table.
func mustRates(t *testing.T) etlbatchslice.RateTable {
	t.Helper()
	loaded, err := workspace.Load(workspaceRoot)
	if err != nil {
		t.Fatalf("load Workspace: %v", err)
	}
	rateData, err := etlbatchslice.DataOf(loaded.World, etlbatchslice.RateDataID)
	if err != nil {
		t.Fatal(err)
	}
	content, err := os.ReadFile(ratesInputPath)
	if err != nil {
		t.Fatalf("read rates: %v", err)
	}
	table, err := etlbatchslice.ReadRateTable(rateData, etlbatchslice.TypesOf(loaded.World.Semantics),
		content, etlbatchslice.DefaultRateOptions())
	if err != nil {
		t.Fatalf("read the rate table: %v", err)
	}
	return table
}

// mustTransform runs the transform over a reading.
func mustTransform(t *testing.T, reading etlbatchslice.Reading) etlbatchslice.TransformResult {
	t.Helper()
	transformed, err := etlbatchslice.Transform(reading, etlbatchslice.DefaultContract(mustRates(t)))
	if err != nil {
		t.Fatalf("transform: %v", err)
	}
	return transformed
}

// renderGroups writes the summary the same way the pipeline does, so the
// comparison is against the pipeline's own rendering and not a second format.
func renderGroups(groups []etlbatchslice.Group) string {
	out := "customer\tquantity\tamount_jpy\n"
	for _, group := range groups {
		out += group.Key + "\t" + itoa64(group.Quantity) + "\t" + group.AmountJPY + "\n"
	}
	return out
}

func itoa64(value int64) string {
	if value == 0 {
		return "0"
	}
	var digits []byte
	for value > 0 {
		digits = append([]byte{byte('0' + value%10)}, digits...)
		value /= 10
	}
	return string(digits)
}

// The declared quality gate over a REAL PostgreSQL read. The database is seeded
// with the fixed input's seven business rows plus one zero-quantity row, so the
// hand-computed expectation is 6/1/0 with the zero row refused under the same
// not-satisfied code the file and SQLite paths use. Three paths, one gate.
//
// A missing DSN skips the test; a skip is not a pass. The disposable-database
// name is confirmed before any DDL runs, and the table is dropped on the way
// out.
func TestTheQualityGateAnswersARealPostgreSQLReadLikeTheOtherPaths(t *testing.T) {
	const databaseName = "tei_etl_quality_e2e"
	dsn := os.Getenv("TEI_ETL_QUALITY_PG_DSN")
	if dsn == "" {
		t.Skip("TEI_ETL_QUALITY_PG_DSN is unset; the real PostgreSQL quality-gate read was not run")
	}
	if os.Getenv("TEI_ETL_QUALITY_PG_CONFIRM_ISOLATED") != databaseName {
		t.Fatal("refusing to modify a database without explicit disposable database confirmation")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal("cannot initialize the isolated PostgreSQL database")
	}
	t.Cleanup(func() { _ = db.Close() })
	var actualName string
	if err := db.QueryRow("select current_database()").Scan(&actualName); err != nil || actualName != databaseName {
		t.Fatalf("isolated PostgreSQL database check failed: actual=%q err=%v", actualName, err)
	}

	loaded, err := workspace.Load(workspaceRoot)
	if err != nil {
		t.Fatalf("load Workspace: %v", err)
	}
	data, err := etlbatchslice.DataOf(loaded.World, etlbatchslice.DefaultContractSpec().DataID)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := db.Exec(`DROP TABLE IF EXISTS etl_probe_orders`); err != nil {
		t.Fatalf("cannot reset etl_probe_orders: %v", err)
	}
	if _, err := db.Exec(`CREATE TABLE etl_probe_orders (
		order_id TEXT PRIMARY KEY, customer TEXT, status TEXT,
		quantity INTEGER, unit_price TEXT, currency TEXT)`); err != nil {
		t.Fatalf("create: %v", err)
	}
	t.Cleanup(func() {
		if _, err := db.Exec(`DROP TABLE IF EXISTS etl_probe_orders`); err != nil {
			t.Errorf("cannot clean up etl_probe_orders: %v", err)
		}
	})
	// The same seven rows the fixed TSV holds, with the GAMMA row's quantity
	// set to zero: five positive accepted rows, two filtered rows, one refusal.
	rows := [][6]string{
		{"O-1001", "ACME", "accepted", "2", "1500.000", "JPY"},
		{"O-1002", "ACME", "accepted", "3", "1200.000", "JPY"},
		{"O-1003", "BETA", "accepted", "1", "10.000", "USD"},
		{"O-1004", "BETA", "draft", "5", "900.000", "JPY"},
		{"O-1005", "GAMMA", "accepted", "0", "2500.000", "EUR"},
		{"O-1006", "ACME", "cancelled", "7", "100.000", "JPY"},
		{"O-1007", "DELTA", "accepted", "2", "300.000", "USD"},
	}
	for _, row := range rows {
		if _, err := db.Exec(
			`INSERT INTO etl_probe_orders (order_id, customer, status, quantity, unit_price, currency)
			 VALUES ($1, $2, $3, $4, $5, $6)`,
			row[0], row[1], row[2], row[3], row[4], row[5],
		); err != nil {
			t.Fatalf("seed %s: %v", row[0], err)
		}
	}

	databaseReading, err := etlbatchslice.ReadDatabase(context.Background(), etlbatchslice.DatabaseSource{
		Driver: "pgx", DSN: dsn,
		Query: `SELECT order_id, customer, status, quantity, unit_price, currency FROM etl_probe_orders`,
	}, data, etlbatchslice.TypesOf(loaded.World.Semantics), etlbatchslice.ReadOptions{})
	if err != nil {
		t.Fatalf("read the database: %v", err)
	}
	if databaseReading.Reading.Completeness != etlbatchslice.VComplete {
		t.Fatalf("completeness=%s, want complete; findings=%v",
			databaseReading.Reading.Completeness, databaseReading.Reading.Findings)
	}
	quality, err := etlbatchslice.Quality(
		etlbatchslice.NamespaceSourceOf(loaded.World),
		data,
		etlbatchslice.RuleIDsOf(etlbatchslice.NamespaceSourceOf(loaded.World), data),
		databaseReading.Reading,
	)
	if err != nil {
		t.Fatalf("evaluate the quality gate: %v", err)
	}
	if len(quality.Rules) != 1 {
		t.Fatalf("rules=%d, want 1", len(quality.Rules))
	}
	rule := quality.Rules[0]
	if rule.Satisfied != 6 || rule.NotSatisfied != 1 || rule.Undecided != 0 {
		t.Fatalf("satisfied=%d notSatisfied=%d undecided=%d, want 6/1/0",
			rule.Satisfied, rule.NotSatisfied, rule.Undecided)
	}
	refused := false
	for _, answer := range quality.Rows {
		for _, code := range answer.Codes {
			if code == "quality:etl.order_row.quantity_positive:not-satisfied" {
				refused = true
			}
		}
	}
	if !refused {
		t.Fatalf("the zero row was not refused: %+v", quality.Rows)
	}
}

// The conversion table's declared quality rule answers the same over a REAL
// PostgreSQL read as it does over the file bytes: the gate is a property of the
// rows, not of where they came from. The table is seeded into the same
// disposable database and read back through pgx, then judged by
// ReadRateTableWithQuality. Hand-computed expectation: the fixed rates file's
// four rows are all positive, so 4/0/0.
func TestTheRateTableQualityRuleAnswersARealPostgreSQLRead(t *testing.T) {
	const databaseName = "tei_etl_quality_e2e"
	dsn := os.Getenv("TEI_ETL_QUALITY_PG_DSN")
	if dsn == "" {
		t.Skip("TEI_ETL_QUALITY_PG_DSN is unset; the real PostgreSQL rate-table quality read was not run")
	}
	if os.Getenv("TEI_ETL_QUALITY_PG_CONFIRM_ISOLATED") != databaseName {
		t.Fatal("refusing to modify a database without explicit disposable database confirmation")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal("cannot initialize the isolated PostgreSQL database")
	}
	t.Cleanup(func() { _ = db.Close() })
	var actualName string
	if err := db.QueryRow("select current_database()").Scan(&actualName); err != nil || actualName != databaseName {
		t.Fatalf("isolated PostgreSQL database check failed: actual=%q err=%v", actualName, err)
	}
	loaded, err := workspace.Load(workspaceRoot)
	if err != nil {
		t.Fatalf("load Workspace: %v", err)
	}
	rateData, err := etlbatchslice.DataOf(loaded.World, etlbatchslice.RateDataID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`DROP TABLE IF EXISTS etl_probe_rates`); err != nil {
		t.Fatalf("cannot reset etl_probe_rates: %v", err)
	}
	if _, err := db.Exec(`CREATE TABLE etl_probe_rates (
		currency TEXT, fiscal_year INTEGER, month_sequence INTEGER,
		rate TEXT, base_currency TEXT)`); err != nil {
		t.Fatalf("create: %v", err)
	}
	t.Cleanup(func() {
		if _, err := db.Exec(`DROP TABLE IF EXISTS etl_probe_rates`); err != nil {
			t.Errorf("cannot clean up etl_probe_rates: %v", err)
		}
	})
	// The same four rows the fixed rates.tsv holds. Decimal is TEXT so the
	// exact spelling survives the round trip.
	rateRows := [][5]string{
		{"JPY", "2026", "4", "1.000000", "JPY"},
		{"USD", "2026", "4", "150.000000", "JPY"},
		{"EUR", "2026", "4", "160.000000", "JPY"},
		{"USD", "2026", "5", "148.000000", "JPY"},
	}
	for _, row := range rateRows {
		if _, err := db.Exec(
			`INSERT INTO etl_probe_rates (currency, fiscal_year, month_sequence, rate, base_currency)
			 VALUES ($1, $2, $3, $4, $5)`,
			row[0], row[1], row[2], row[3], row[4],
		); err != nil {
			t.Fatalf("seed %s: %v", row[0], err)
		}
	}
	databaseReading, err := etlbatchslice.ReadDatabase(context.Background(), etlbatchslice.DatabaseSource{
		Driver: "pgx", DSN: dsn,
		Query: `SELECT currency, fiscal_year, month_sequence, rate, base_currency FROM etl_probe_rates`,
	}, rateData, etlbatchslice.TypesOf(loaded.World.Semantics), etlbatchslice.ReadOptions{})
	if err != nil {
		t.Fatalf("read the rate table from the database: %v", err)
	}
	if databaseReading.Reading.Completeness != etlbatchslice.VComplete {
		t.Fatalf("completeness=%s, want complete; findings=%v",
			databaseReading.Reading.Completeness, databaseReading.Reading.Findings)
	}
	quality, err := etlbatchslice.Quality(
		etlbatchslice.NamespaceSourceOf(loaded.World),
		rateData,
		etlbatchslice.RuleIDsOf(etlbatchslice.NamespaceSourceOf(loaded.World), rateData),
		databaseReading.Reading,
	)
	if err != nil {
		t.Fatalf("evaluate the rate table's quality gate: %v", err)
	}
	if len(quality.Rules) != 1 {
		t.Fatalf("rules=%d, want 1", len(quality.Rules))
	}
	rule := quality.Rules[0]
	if rule.ID != "etl.rate_row.rate_positive" {
		t.Fatalf("rule=%q, want etl.rate_row.rate_positive", rule.ID)
	}
	if rule.Satisfied != 4 || rule.NotSatisfied != 0 || rule.Undecided != 0 {
		t.Fatalf("satisfied=%d notSatisfied=%d undecided=%d, want 4/0/0",
			rule.Satisfied, rule.NotSatisfied, rule.Undecided)
	}
}

// A relation-unique rule answers the same over a REAL PostgreSQL read: the
// duplicate the read refuses still enters the relation, because the observation
// was kept before the exclusion. The fixture Data's relation resolves to the
// order Data read here only through the observations, so this pins the
// observation path over a real database — the same hand-computed expectation
// the fixture test pins over a hand-built Reading.
func TestTheRelationUniqueRuleSeesARefusedDuplicateInARealPostgreSQLRead(t *testing.T) {
	const databaseName = "tei_etl_quality_e2e"
	dsn := os.Getenv("TEI_ETL_QUALITY_PG_DSN")
	if dsn == "" {
		t.Skip("TEI_ETL_QUALITY_PG_DSN is unset; the real PostgreSQL relation-unique read was not run")
	}
	if os.Getenv("TEI_ETL_QUALITY_PG_CONFIRM_ISOLATED") != databaseName {
		t.Fatal("refusing to modify a database without explicit disposable database confirmation")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal("cannot initialize the isolated PostgreSQL database")
	}
	t.Cleanup(func() { _ = db.Close() })
	var actualName string
	if err := db.QueryRow("select current_database()").Scan(&actualName); err != nil || actualName != databaseName {
		t.Fatalf("isolated PostgreSQL database check failed: actual=%q err=%v", actualName, err)
	}
	loaded, err := workspace.Load(workspaceRoot)
	if err != nil {
		t.Fatalf("load Workspace: %v", err)
	}
	data, err := etlbatchslice.DataOf(loaded.World, etlbatchslice.DefaultContractSpec().DataID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`DROP TABLE IF EXISTS etl_probe_skus`); err != nil {
		t.Fatalf("cannot reset etl_probe_skus: %v", err)
	}
	if _, err := db.Exec(`CREATE TABLE etl_probe_skus (
		order_id TEXT, customer TEXT, status TEXT,
		quantity INTEGER, unit_price TEXT, currency TEXT)`); err != nil {
		t.Fatalf("create: %v", err)
	}
	t.Cleanup(func() {
		if _, err := db.Exec(`DROP TABLE IF EXISTS etl_probe_skus`); err != nil {
			t.Errorf("cannot clean up etl_probe_skus: %v", err)
		}
	})
	// Two rows whose order_id repeats: the read refuses the second as a
	// duplicate key. The relation-unique rule over order_id must still see
	// both values — the refused row is a row of the relation.
	skuRows := [][6]string{
		{"O-8001", "ACME", "accepted", "2", "100.000", "JPY"},
		{"O-8001", "BETA", "accepted", "1", "50.000", "JPY"},
	}
	for _, row := range skuRows {
		if _, err := db.Exec(
			`INSERT INTO etl_probe_skus (order_id, customer, status, quantity, unit_price, currency)
			 VALUES ($1, $2, $3, $4, $5, $6)`,
			row[0], row[1], row[2], row[3], row[4], row[5],
		); err != nil {
			t.Fatalf("seed %s: %v", row[0], err)
		}
	}
	databaseReading, err := etlbatchslice.ReadDatabase(context.Background(), etlbatchslice.DatabaseSource{
		Driver: "pgx", DSN: dsn,
		Query: `SELECT order_id, customer, status, quantity, unit_price, currency FROM etl_probe_skus`,
	}, data, etlbatchslice.TypesOf(loaded.World.Semantics),
		etlbatchslice.ReadOptions{ObserveAttribute: "order_id"})
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	// The read refused the second row as a duplicate of the first.
	if databaseReading.Reading.Counts.DuplicateKeys != 1 {
		t.Fatalf("duplicateKeys=%d, want 1", databaseReading.Reading.Counts.DuplicateKeys)
	}
	// The relation fixture aims its rule at a relation resolving to the read
	// Data; the observations the real read kept are the relation's rows.
	namespaces := relationFixtureNamespaces()
	// The fixture rule reads sku; the real table's repeated column is
	// order_id, so the rule is re-aimed at the observed attribute. The slice
	// element is written through its index: a local copy would leave the
	// declared rule reading sku and the gate would refuse it as unobserved.
	namespaces[0].Validations[0].Attribute = "etl.item.order_id"
	namespaces[0].Data[0].Attributes = []semantic.Attribute{
		{ID: "etl.item.order_id", Symbol: "order_id"},
	}
	result, err := etlbatchslice.QualityRelationRules(
		etlbatchslice.NamespacesSource(namespaces),
		&namespaces[0].Data[0],
		[]string{"etl.item.skus_unique"},
		databaseReading.Reading,
	)
	if err != nil {
		t.Fatalf("evaluate the relation-unique rule: %v", err)
	}
	if len(result.Rules) != 1 {
		t.Fatalf("rules=%d, want 1; unchecked=%v", len(result.Rules), result.Unchecked)
	}
	if result.Rules[0].State != "not-satisfied" {
		t.Fatalf("state=%q, want not-satisfied (the refused duplicate is a row of the relation)",
			result.Rules[0].State)
	}
	if result.Rules[0].ObservedKeys != 2 {
		t.Fatalf("observedKeys=%d, want 2", result.Rules[0].ObservedKeys)
	}
}
