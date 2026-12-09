package main

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"tei/internal/database"
	"tei/internal/driver"
	postgresquery "tei/internal/driver/queryruntime/postgres"
	"tei/internal/environment"
	"tei/internal/ir"
	"tei/internal/operations"
	"tei/internal/query"
	"tei/internal/realization"
)

// TestCallableFunctionReadsRealPostgresThroughTheComposedExecutor is the
// real-database acceptance of the database-function form: a declared function
// realization is composed by the product executor composition, the PostgreSQL
// function is called by the same SQL runner native SQL uses, and the raw result
// is mapped to Semantic rows.
//
// The expected values are written from the seed below, not from the command's
// output. A second, independent SQL query reads the seeded row back, so the
// function's answer is not taken as its own evidence.
func TestCallableFunctionReadsRealPostgresThroughTheComposedExecutor(t *testing.T) {
	dsn := os.Getenv("TEI_VIEW_PG_DSN")
	if dsn == "" {
		t.Skip("TEI_VIEW_PG_DSN is unset; the callable real PostgreSQL read was not run")
	}
	confirm := os.Getenv("TEI_VIEW_PG_CONFIRM_ISOLATED")
	parsed, err := url.Parse(dsn)
	if err != nil {
		t.Fatalf("cannot parse the PostgreSQL DSN")
	}
	databaseName := strings.TrimPrefix(parsed.Path, "/")
	if confirm == "" || confirm != databaseName {
		t.Fatalf("refusing to create a schema without disposable database confirmation: DSN database %q, confirmation %q", databaseName, confirm)
	}

	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal("cannot initialize the isolated PostgreSQL database")
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	const schema = "tei_callable_slice"
	if _, err := db.ExecContext(ctx, "DROP SCHEMA IF EXISTS "+schema+" CASCADE"); err != nil {
		t.Fatalf("cannot clear the callable test schema: %v", err)
	}
	defer func() {
		if _, err := db.ExecContext(context.Background(), "DROP SCHEMA IF EXISTS "+schema+" CASCADE"); err != nil {
			t.Logf("could not drop the callable test schema: %v", err)
		}
	}()

	// The seed and the function are written here. The expected answers below
	// come from this seed: 42 -> "Ada", 43 -> "Grace", and no row for 999.
	setup := []string{
		"CREATE SCHEMA " + schema,
		"CREATE TABLE " + schema + ".customer (customer_id bigint PRIMARY KEY, name text NOT NULL)",
		"INSERT INTO " + schema + ".customer (customer_id, name) VALUES (42, 'Ada'), (43, 'Grace')",
		"CREATE FUNCTION " + schema + ".find_customer(p_customer_id bigint) RETURNS TABLE (customer_id bigint, name text) " +
			"LANGUAGE sql STABLE AS $$ SELECT c.customer_id, c.name FROM " + schema + ".customer c WHERE c.customer_id = $1 $$",
	}
	for _, statement := range setup {
		if _, err := db.ExecContext(ctx, statement); err != nil {
			t.Fatalf("cannot prepare the callable fixture: %v", err)
		}
	}

	target := realization.ContractQueryTarget{Database: "master_data", Contract: "master_data.customer", Query: "find_by_id"}
	contract := database.QueryContract{
		Name: "find_by_id",
		Inputs: []database.QueryInput{
			{Name: "id", Type: "customer.customer_id"},
		},
		Result:            "customer.customer",
		ResultCardinality: database.QueryResultZeroOrOne,
	}
	realizationDef := realization.ContractQueryCallableRealization{
		Target:   target,
		Provider: environment.ProviderPostgres,
		Form:     realization.DBExecutionFormDatabaseFunction,
		Callable: realization.ContractQueryCallable{Schema: schema, Name: "find_customer"},
		Inputs: []realization.ContractQueryInputParameterMapping{
			{Input: "id", Parameter: "p_customer_id"},
		},
		ResultColumns: []query.ResultColumnMapping{
			{Column: "customer_id", Attribute: "customer.customer.customer_id"},
			{Column: "name", Attribute: "customer.customer.name"},
		},
	}
	world := ir.World{ContractQueryCallableRealizations: []realization.ContractQueryCallableRealization{realizationDef}}
	binding := realization.ContractQueryExecutorBinding{
		Environment: "development",
		Instance:    "master_data.dev",
		Target:      target,
		Executor:    "database.query.postgres",
		Form:        realization.DBExecutionFormDatabaseFunction,
	}

	executor, err := composeContractQueryExecutor(world, binding, environment.ProviderPostgres, postgresquery.Runner{DB: db})
	if err != nil {
		t.Fatalf("the database-function form did not compose: %v", err)
	}
	result, err := executor.ExecuteContractQuery(ctx, target, contract, map[string]any{"id": int64(42)})
	if err != nil {
		t.Fatalf("the composed executor could not call the real function: %v", err)
	}
	if len(result.Rows) != 1 {
		t.Fatalf("the real function returned %d rows, want 1", len(result.Rows))
	}
	if result.Rows[0].Attributes["customer.customer.customer_id"] != int64(42) {
		t.Fatalf("the mapped customer id is not the seeded one: %#v", result.Rows[0].Attributes)
	}
	if result.Rows[0].Attributes["customer.customer.name"] != "Ada" {
		t.Fatalf("the mapped name is not the seeded one: %#v", result.Rows[0].Attributes)
	}

	// Independent read of the same seeded row: the function's answer above is
	// not the only evidence that the database holds this value.
	var name string
	if err := db.QueryRowContext(ctx, "SELECT name FROM "+schema+".customer WHERE customer_id = 42").Scan(&name); err != nil {
		t.Fatalf("independent read of the seeded row failed: %v", err)
	}
	if name != "Ada" {
		t.Fatalf("the seeded row changed under the test: name=%q", name)
	}

	// A missing key is a normal zero-row answer for a zero-or-one Contract, not
	// an execution error.
	missing, err := executor.ExecuteContractQuery(ctx, target, contract, map[string]any{"id": int64(999)})
	if err != nil {
		t.Fatalf("a missing key became an execution error: %v", err)
	}
	if len(missing.Rows) != 0 {
		t.Fatalf("a missing key returned rows: %#v", missing.Rows)
	}

	// The physical parameter name is the function's argument name: a
	// declaration that renames it must fail against the database instead of
	// being silently bound by position. This is the negative half that a
	// synthetic runner cannot prove.
	renamed := realizationDef
	renamed.Inputs = []realization.ContractQueryInputParameterMapping{{Input: "id", Parameter: "customer_id"}}
	renamedWorld := ir.World{ContractQueryCallableRealizations: []realization.ContractQueryCallableRealization{renamed}}
	renamedExecutor, err := composeContractQueryExecutor(renamedWorld, binding, environment.ProviderPostgres, postgresquery.Runner{DB: db})
	if err != nil {
		t.Fatalf("the renamed-parameter realization did not compose: %v", err)
	}
	_, err = renamedExecutor.ExecuteContractQuery(ctx, target, contract, map[string]any{"id": int64(42)})
	if err == nil || !strings.Contains(strings.ToLower(err.Error()), "find_customer") {
		t.Fatalf("a wrong physical parameter name was accepted by the database: %v", err)
	}
}

// TestBothFormsReturnTheSameExpectedRowsAndReportASmallMeasurement measures the
// native SQL form and the database-function form on the same seeded rows, the
// same Contract and the same independent Expected.
//
// It reports the observed p50/p95 in the test log and asserts only that both
// forms returned the expected rows and that the samples are ordered. It does not
// claim which form is faster: a 30-iteration run on one host is an observation,
// not an optimization result.
func TestBothFormsReturnTheSameExpectedRowsAndReportASmallMeasurement(t *testing.T) {
	dsn := os.Getenv("TEI_VIEW_PG_DSN")
	if dsn == "" {
		t.Skip("TEI_VIEW_PG_DSN is unset; the dual-form real PostgreSQL measurement was not run")
	}
	confirm := os.Getenv("TEI_VIEW_PG_CONFIRM_ISOLATED")
	parsed, err := url.Parse(dsn)
	if err != nil {
		t.Fatalf("cannot parse the PostgreSQL DSN")
	}
	databaseName := strings.TrimPrefix(parsed.Path, "/")
	if confirm == "" || confirm != databaseName {
		t.Fatalf("refusing to create a schema without disposable database confirmation: DSN database %q, confirmation %q", databaseName, confirm)
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal("cannot initialize the isolated PostgreSQL database")
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	const schema = "tei_callable_measure"
	for _, statement := range []string{
		"DROP SCHEMA IF EXISTS " + schema + " CASCADE",
		"CREATE SCHEMA " + schema,
		"CREATE TABLE " + schema + ".customer (customer_id bigint PRIMARY KEY, name text NOT NULL)",
		"INSERT INTO " + schema + ".customer (customer_id, name) VALUES (42, 'Ada'), (43, 'Grace')",
		"CREATE FUNCTION " + schema + ".find_customer(p_customer_id bigint) RETURNS TABLE (customer_id bigint, name text) " +
			"LANGUAGE sql STABLE AS $$ SELECT c.customer_id, c.name FROM " + schema + ".customer c WHERE c.customer_id = $1 $$",
	} {
		if _, err := db.ExecContext(ctx, statement); err != nil {
			t.Fatalf("cannot prepare the dual-form fixture: %v", err)
		}
	}
	defer func() {
		if _, err := db.ExecContext(context.Background(), "DROP SCHEMA IF EXISTS "+schema+" CASCADE"); err != nil {
			t.Logf("could not drop the dual-form schema: %v", err)
		}
	}()

	target := realization.ContractQueryTarget{Database: "master_data", Contract: "master_data.customer", Query: "find_by_id"}
	contract := database.QueryContract{
		Name: "find_by_id",
		Inputs: []database.QueryInput{
			{Name: "id", Type: "customer.customer_id"},
		},
		Result:            "customer.customer",
		ResultCardinality: database.QueryResultZeroOrOne,
	}
	columns := []query.ResultColumnMapping{
		{Column: "customer_id", Attribute: "customer.customer.customer_id"},
		{Column: "name", Attribute: "customer.customer.name"},
	}
	inputs := []realization.ContractQueryInputParameterMapping{{Input: "id", Parameter: "p_customer_id"}}
	sqlRealization := realization.ContractQuerySQLRealization{
		Target:        target,
		Provider:      environment.ProviderPostgres,
		Source:        "SELECT customer_id, name FROM " + schema + ".customer WHERE customer_id = :p_customer_id",
		Inputs:        inputs,
		ResultColumns: columns,
	}
	callableRealization := realization.ContractQueryCallableRealization{
		Target:        target,
		Provider:      environment.ProviderPostgres,
		Form:          realization.DBExecutionFormDatabaseFunction,
		Callable:      realization.ContractQueryCallable{Schema: schema, Name: "find_customer"},
		Inputs:        inputs,
		ResultColumns: columns,
	}
	sqlExecutor, err := composeContractQueryExecutor(
		ir.World{ContractQuerySQLRealizations: []realization.ContractQuerySQLRealization{sqlRealization}},
		realization.ContractQueryExecutorBinding{Environment: "development", Instance: "master_data.dev", Target: target, Executor: "database.query.postgres"},
		environment.ProviderPostgres,
		postgresquery.Runner{DB: db},
	)
	if err != nil {
		t.Fatalf("the native SQL form did not compose: %v", err)
	}
	callableExecutor, err := composeContractQueryExecutor(
		ir.World{ContractQueryCallableRealizations: []realization.ContractQueryCallableRealization{callableRealization}},
		realization.ContractQueryExecutorBinding{Environment: "development", Instance: "master_data.dev", Target: target, Executor: "database.query.postgres", Form: realization.DBExecutionFormDatabaseFunction},
		environment.ProviderPostgres,
		postgresquery.Runner{DB: db},
	)
	if err != nil {
		t.Fatalf("the database-function form did not compose: %v", err)
	}

	// Every sample must return the same seeded answer; a measurement of a wrong
	// answer is not a measurement of this form.
	checkExpected := func(form string, executor driver.ContractQueryExecutor) {
		t.Helper()
		result, err := executor.ExecuteContractQuery(ctx, target, contract, map[string]any{"id": int64(42)})
		if err != nil {
			t.Fatalf("%s form failed on the seeded row: %v", form, err)
		}
		if len(result.Rows) != 1 ||
			result.Rows[0].Attributes["customer.customer.customer_id"] != int64(42) ||
			result.Rows[0].Attributes["customer.customer.name"] != "Ada" {
			t.Fatalf("%s form returned an unexpected answer: %#v", form, result.Rows)
		}
	}
	checkExpected("native SQL", sqlExecutor)
	checkExpected("database function", callableExecutor)

	const warmups = 5
	const samples = 30
	measure := func(form string, executor driver.ContractQueryExecutor) []time.Duration {
		t.Helper()
		for i := 0; i < warmups; i++ {
			checkExpected(form, executor)
		}
		durations := make([]time.Duration, 0, samples)
		for i := 0; i < samples; i++ {
			start := time.Now()
			checkExpected(form, executor)
			durations = append(durations, time.Since(start))
		}
		return durations
	}
	sqlDurations := measure("native SQL", sqlExecutor)
	callableDurations := measure("database function", callableExecutor)
	sqlP50, err := operations.NearestRankPercentile(sqlDurations, 50)
	if err != nil {
		t.Fatalf("native SQL p50 failed: %v", err)
	}
	sqlP95, err := operations.NearestRankPercentile(sqlDurations, 95)
	if err != nil {
		t.Fatalf("native SQL p95 failed: %v", err)
	}
	callableP50, err := operations.NearestRankPercentile(callableDurations, 50)
	if err != nil {
		t.Fatalf("database function p50 failed: %v", err)
	}
	callableP95, err := operations.NearestRankPercentile(callableDurations, 95)
	if err != nil {
		t.Fatalf("database function p95 failed: %v", err)
	}
	if sqlP50 > sqlP95 || callableP50 > callableP95 {
		t.Fatalf("percentiles are not ordered: sql=%v/%v callable=%v/%v", sqlP50, sqlP95, callableP50, callableP95)
	}
	t.Logf(`dual-form real-DB observation (same dataset=seed, workload=find_by_id id=42, expected=42/Ada): native-sql samples=%d p50=%dus p95=%dus; database-function samples=%d p50=%dus p95=%dus; this is an observation on one host, not an optimization claim`,
		samples, sqlP50.Microseconds(), sqlP95.Microseconds(), samples, callableP50.Microseconds(), callableP95.Microseconds())

	// The observed samples are also built into the measurement records the plan
	// accepts, read back through the same intake, and attached by identity. This
	// closes the producer→intake→plan loop on real data: the numbers below are
	// the ones measured above, not constants written by hand.
	host, hostErr := os.Hostname()
	if hostErr != nil || host == "" {
		host = "unknown-host"
	}
	var providerVersion string
	_ = db.QueryRowContext(ctx, "SELECT current_setting('server_version')").Scan(&providerVersion)
	datasetDigest := digestOfText(`CREATE TABLE tei_callable_measure.customer (customer_id bigint PRIMARY KEY, name text NOT NULL); INSERT INTO tei_callable_measure.customer (customer_id, name) VALUES (42, 'Ada'), (43, 'Grace')`)
	workloadDigest := digestOfText("find_by_id id=42")
	expectedDigest := digestOfText("customer_id=42 name=Ada")
	measuredAt := time.Now()
	nativeMeasurement, err := operations.BuildDBRealizationMeasurement(
		target, environment.ProviderPostgres, realization.DBExecutionFormNativeSQL, realization.ContractQueryCallable{},
		datasetDigest, workloadDigest, expectedDigest, sqlDurations, measuredAt, host, providerVersion,
		"dual-form observation from TestBothFormsReturnTheSameExpectedRowsAndReportASmallMeasurement",
	)
	if err != nil {
		t.Fatalf("the native SQL measurement was not buildable: %v", err)
	}
	callableMeasurement, err := operations.BuildDBRealizationMeasurement(
		target, environment.ProviderPostgres, realization.DBExecutionFormDatabaseFunction, callableRealization.Callable,
		datasetDigest, workloadDigest, expectedDigest, callableDurations, measuredAt, host, providerVersion,
		"dual-form observation from TestBothFormsReturnTheSameExpectedRowsAndReportASmallMeasurement",
	)
	if err != nil {
		t.Fatalf("the database-function measurement was not buildable: %v", err)
	}
	encodedSQL, err := json.Marshal(nativeMeasurement)
	if err != nil {
		t.Fatalf("cannot encode the native SQL measurement: %v", err)
	}
	encodedCallable, err := json.Marshal(callableMeasurement)
	if err != nil {
		t.Fatalf("cannot encode the database-function measurement: %v", err)
	}
	measurements, err := operations.ReadDBRealizationMeasurementsFromBytes([][]byte{encodedSQL, encodedCallable})
	if err != nil {
		t.Fatalf("a built measurement did not round-trip through the intake: %v", err)
	}
	if len(measurements) != 2 {
		t.Fatalf("round-tripped measurements = %d, want 2", len(measurements))
	}

	planWorld := ir.World{
		Databases: []database.Database{{
			ID:        "master_data",
			Kind:      "relational",
			Ownership: database.OwnershipExternalObserved,
			Contracts: []database.Contract{{
				ID:      "master_data.customer",
				Version: database.ContractVersion{Major: 1, Minor: 0},
				Queries: []database.QueryContract{contract},
			}},
		}},
		ContractQuerySQLRealizations:      []realization.ContractQuerySQLRealization{sqlRealization},
		ContractQueryCallableRealizations: []realization.ContractQueryCallableRealization{callableRealization},
	}
	surface := operations.DeriveDBRealizationPlansWithMeasurements(planWorld, "", "", "", measurements)
	if surface.Declarations.Measurements != 2 {
		t.Fatalf("plan measurement declarations = %d, want 2", surface.Declarations.Measurements)
	}
	if len(surface.UnmatchedMeasurements) != 0 {
		t.Fatalf("the built measurements did not match their own identities: %#v", surface.UnmatchedMeasurements)
	}
	attached := map[realization.DBExecutionForm]*operations.DBRealizationMeasuredRun{}
	for _, plan := range surface.Plans {
		for _, candidate := range plan.Candidates {
			if candidate.Performance == nil || !candidate.Performance.Measured || len(candidate.Performance.Measurements) != 1 {
				t.Fatalf("candidate %s did not receive one measured run: %#v", candidate.Identity, candidate.Performance)
			}
			run := candidate.Performance.Measurements[0]
			attached[candidate.Form] = &run
		}
	}
	if attached[realization.DBExecutionFormNativeSQL] == nil || attached[realization.DBExecutionFormDatabaseFunction] == nil {
		t.Fatalf("both forms were not attached by identity: %#v", attached)
	}
	if attached[realization.DBExecutionFormNativeSQL].P50Microseconds != nativeMeasurement.P50Microseconds ||
		attached[realization.DBExecutionFormDatabaseFunction].P50Microseconds != callableMeasurement.P50Microseconds {
		t.Fatalf("the attached percentiles differ from the built records")
	}
}

func digestOfText(text string) string {
	sum := sha256.Sum256([]byte(text))
	return "sha256:" + hex.EncodeToString(sum[:])
}
