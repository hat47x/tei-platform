package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"tei/internal/operations"
	"tei/internal/realization"
)

// TestDBMeasureCommandMeasuresBothFormsOnRealPostgres is the real-database
// acceptance of the measurement producer: one CLI process measures the declared
// native SQL and database function against the caller-supplied independent
// Expected rows, inside a read-only transaction, and the emitted records share
// dataset, workload, Expected and sample count.
func TestDBMeasureCommandMeasuresBothFormsOnRealPostgres(t *testing.T) {
	dsn := os.Getenv("TEI_VIEW_PG_DSN")
	if dsn == "" {
		t.Skip("TEI_VIEW_PG_DSN is unset; the db-measure real PostgreSQL run was not run")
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
	ctx := context.Background()

	const schema = "tei_db_measure_slice"
	for _, statement := range []string{
		"DROP SCHEMA IF EXISTS " + schema + " CASCADE",
		"CREATE SCHEMA " + schema,
		"CREATE TABLE " + schema + ".customer (customer_id bigint PRIMARY KEY, name text NOT NULL)",
		"INSERT INTO " + schema + ".customer (customer_id, name) VALUES (42, 'Ada'), (43, 'Grace'), (9007199254740992, 'Large')",
		"CREATE FUNCTION " + schema + ".find_customer(p_customer_id bigint) RETURNS TABLE (customer_id bigint, name text) LANGUAGE sql STABLE AS $$ SELECT c.customer_id, c.name FROM " + schema + ".customer c WHERE c.customer_id = $1 $$",
		"CREATE PROCEDURE " + schema + ".read_customer(p_customer_id bigint) LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'procedure must not execute'; END; $$",
	} {
		if _, err := db.ExecContext(ctx, statement); err != nil {
			t.Fatalf("cannot prepare the db-measure fixture: %v", err)
		}
	}
	defer func() {
		if _, err := db.ExecContext(context.Background(), "DROP SCHEMA IF EXISTS "+schema+" CASCADE"); err != nil {
			t.Logf("could not drop the db-measure schema: %v", err)
		}
	}()

	root := t.TempDir()
	writeDBRealizationFixture(t, filepath.Join(root, "tei.workspace.yaml"), "workspace: fixture\nformatVersion: 1\nsources:\n  - databases\n")
	writeDBRealizationFixture(t, filepath.Join(root, "databases", "master-data", "database.tei"), "database master_data {\n    kind relational\n    ownership external-observed\n}\n")
	writeDBRealizationFixture(t, filepath.Join(root, "databases", "master-data", "contracts", "customer.tei"), `contract master_data.customer v1.0 {
    query find_by_id {
        input id type customer.customer_id
        result customer.customer zero-or-one
    }
}
`)
	writeDBRealizationFixture(t, filepath.Join(root, "databases", "master-data", "query-realizations", "find-by-id-sql.tei"), fmt.Sprintf(`contract-query-sql-realization {
    database master_data
    contract master_data.customer
    query find_by_id
    sql postgres {
        SELECT customer_id, name FROM %s.customer WHERE customer_id = :customer_id
    }
    input id -> customer_id
    result {
        column customer_id -> customer.customer.customer_id
        column name -> customer.customer.name
    }
}
`, schema))
	writeDBRealizationFixture(t, filepath.Join(root, "databases", "master-data", "query-realizations", "find-by-id-function.tei"), fmt.Sprintf(`contract-query-database-function-realization {
    database master_data
    contract master_data.customer
    query find_by_id
    function postgres "%s.find_customer"
    input id -> p_customer_id
    result {
        column customer_id -> customer.customer.customer_id
        column name -> customer.customer.name
    }
}
`, schema))
	writeDBRealizationFixture(t, filepath.Join(root, "databases", "master-data", "query-realizations", "find-by-id-procedure.tei"), fmt.Sprintf(`contract-query-stored-procedure-realization {
    database master_data
    contract master_data.customer
    query find_by_id
    procedure postgres "%s.read_customer"
    input id -> p_customer_id
    result {
        column customer_id -> customer.customer.customer_id
        column name -> customer.customer.name
    }
}
`, schema))
	inputPath := filepath.Join(root, "inputs.json")
	writeDBRealizationFixture(t, inputPath, `{"id": 42}`)
	expectedPath := filepath.Join(root, "expected.json")
	expectedContent := fmt.Sprintf(`[{"customer.customer.customer_id": 42, "customer.customer.name": "Ada"}]`)
	writeDBRealizationFixture(t, expectedPath, expectedContent)

	previousDSN, hadDSN := os.LookupEnv("TEI_DB_CALL_PG_DSN")
	if err := os.Setenv("TEI_DB_CALL_PG_DSN", dsn); err != nil {
		t.Fatalf("cannot set the db-measure DSN for the test: %v", err)
	}
	defer func() {
		if hadDSN {
			_ = os.Setenv("TEI_DB_CALL_PG_DSN", previousDSN)
			return
		}
		_ = os.Unsetenv("TEI_DB_CALL_PG_DSN")
	}()

	outPath := filepath.Join(root, "measurement.json")
	const samples = 5
	recordsDirA := filepath.Join(root, "records-a")
	if err := runDBMeasureCommand(root, "master_data", "find_by_id", "postgres", inputPath, expectedPath,
		"sha256:dataset-db-measure", "sha256:workload-db-measure", samples, outPath, recordsDirA); err != nil {
		t.Fatalf("db-measure failed on two declared forms: %v", err)
	}
	encoded, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("the db-measure answer was not written: %v", err)
	}
	var surface struct {
		SchemaVersion    string                                `json:"schemaVersion"`
		Effect           string                                `json:"effect"`
		DatasetDigest    string                                `json:"datasetDigest"`
		WorkloadDigest   string                                `json:"workloadDigest"`
		ExpectedDigest   string                                `json:"expectedDigest"`
		Samples          int                                   `json:"samples"`
		Records          []operations.DBRealizationMeasurement `json:"records"`
		Comparisons      []operations.DBRealizationComparison  `json:"comparisons"`
		UnavailableForms []dbMeasureUnavailableForm            `json:"unavailableForms"`
	}
	if err := json.Unmarshal(encoded, &surface); err != nil {
		t.Fatalf("the db-measure answer is not valid JSON: %v", err)
	}
	if surface.SchemaVersion != DBMeasureSchemaVersion || surface.Effect != "declared-observation" {
		t.Fatalf("the db-measure envelope changed: %#v", surface)
	}
	if surface.ExpectedDigest != digestOfText(expectedContent) {
		t.Fatalf("the Expected digest is not the caller file digest: %s", surface.ExpectedDigest)
	}
	if surface.DatasetDigest != "sha256:dataset-db-measure" || surface.WorkloadDigest != "sha256:workload-db-measure" {
		t.Fatalf("dataset/workload digests changed: %#v", surface)
	}
	if surface.Samples != samples || len(surface.Records) != 2 {
		t.Fatalf("records or samples changed: samples=%d records=%d", surface.Samples, len(surface.Records))
	}
	if len(surface.UnavailableForms) != 1 || surface.UnavailableForms[0].Form != realization.DBExecutionFormStoredProcedure || surface.UnavailableForms[0].Reason != "form-has-no-executor" {
		t.Fatalf("only the declared procedure should be unavailable: %#v", surface.UnavailableForms)
	}
	forms := map[realization.DBExecutionForm]bool{}
	for _, record := range surface.Records {
		forms[record.Form] = true
		if record.SchemaVersion != operations.DBRealizationRevisionMeasurementSchemaVersion || record.ContractSignature == "" || record.DeclarationFingerprint == "" {
			t.Fatalf("producer lost declaration attribution: %#v", record)
		}
		if record.SampleCount != samples {
			t.Fatalf("record sample count changed: %#v", record)
		}
		if record.P50Microseconds < 0 || record.P95Microseconds < 0 || record.P50Microseconds > record.P95Microseconds {
			t.Fatalf("record percentiles are not ordered: %#v", record)
		}
		if record.DatasetDigest != surface.DatasetDigest || record.WorkloadDigest != surface.WorkloadDigest || record.ExpectedDigest != surface.ExpectedDigest {
			t.Fatalf("records disagree on the comparison conditions: %#v", record)
		}
		// The record the command emitted must be accepted by the plan's intake.
		recordBytes, err := json.Marshal(record)
		if err != nil {
			t.Fatalf("cannot encode a record: %v", err)
		}
		if _, err := operations.ReadDBRealizationMeasurementsFromBytes([][]byte{recordBytes}); err != nil {
			t.Fatalf("an emitted record was not accepted by the intake: %v", err)
		}
	}
	if !forms[realization.DBExecutionFormNativeSQL] || !forms[realization.DBExecutionFormDatabaseFunction] {
		t.Fatalf("both declared forms were not measured: %#v", forms)
	}

	// The two records share the comparison conditions, so they form one
	// comparable group; the group lists both entries and does not rank them.
	if len(surface.Comparisons) != 1 {
		t.Fatalf("comparisons = %d, want 1: %#v", len(surface.Comparisons), surface.Comparisons)
	}
	comparison := surface.Comparisons[0]
	if comparison.Status != operations.DBRealizationComparisonComparable || len(comparison.Entries) != 2 {
		t.Fatalf("the comparable group changed: %#v", comparison)
	}
	for _, entry := range comparison.Entries {
		for _, record := range surface.Records {
			if entry.Form == record.Form && (record.ProviderVersion == "" || entry.ProviderVersion != record.ProviderVersion || entry.Host != record.Host) {
				t.Fatalf("comparison lost the observed host or PostgreSQL version: %#v / %#v", entry, record)
			}
		}
	}
	if !slices.Contains(comparison.Reasons, "recorded-host-and-provider-version-do-not-establish-equivalent-execution-environments") {
		t.Fatalf("comparison promoted matching recorded facts to environment equivalence: %#v", comparison)
	}
	if comparison.DatasetDigest != surface.DatasetDigest || comparison.ExpectedDigest != surface.ExpectedDigest || comparison.WorkloadDigest != surface.WorkloadDigest {
		t.Fatalf("the comparison conditions differ from the surface: %#v", comparison)
	}

	// A second measurement under a different dataset/workload digest is a
	// different question. The plan's comparison groups must keep it apart from
	// the first run instead of comparing numbers across datasets.
	secondOut := filepath.Join(root, "measurement-b.json")
	recordsDirB := filepath.Join(root, "records-b")
	if err := runDBMeasureCommand(root, "master_data", "find_by_id", "postgres", inputPath, expectedPath,
		"sha256:dataset-db-measure-b", "sha256:workload-db-measure-b", samples, secondOut, recordsDirB); err != nil {
		t.Fatalf("the second db-measure run failed: %v", err)
	}
	// The plan's intake reads measurement records, one record per file; this
	// test writes the records the producer emitted (the producer's answer is an
	// envelope, so the records are extracted here rather than treating the
	// envelope as a record).
	// The producer writes one plan-intake-ready record file per form; both run
	// directories are passed to the plan without extracting the envelope.
	var measurementPaths []string
	for _, dir := range []string{recordsDirA, recordsDirB} {
		matches, err := filepath.Glob(filepath.Join(dir, "*.json"))
		if err != nil || len(matches) != 2 {
			t.Fatalf("records dir %s = %v (err=%v), want 2 record files", dir, matches, err)
		}
		measurementPaths = append(measurementPaths, matches...)
	}
	if _, err := operations.ReadDBRealizationMeasurements(measurementPaths); err != nil {
		t.Fatalf("the producer's record files were not accepted by the intake: %v", err)
	}
	planOut := filepath.Join(root, "plan.json")
	if err := runDBRealizationPlanCommand(root, "", "", "", measurementPaths, planOut); err != nil {
		t.Fatalf("db-realization-plan with two measurement conditions failed: %v", err)
	}
	planEncoded, err := os.ReadFile(planOut)
	if err != nil {
		t.Fatalf("the plan answer was not written: %v", err)
	}
	var plan struct {
		Plans []struct {
			Status     string `json:"status"`
			Candidates []struct {
				Form        string `json:"form"`
				Performance *struct {
					Measured     bool                                  `json:"measured"`
					Measurements []operations.DBRealizationMeasuredRun `json:"measurements"`
				} `json:"performance"`
			} `json:"candidates"`
		} `json:"plans"`
		Comparisons []operations.DBRealizationComparison `json:"comparisons"`
	}
	if err := json.Unmarshal(planEncoded, &plan); err != nil {
		t.Fatalf("the plan answer is not valid JSON: %v", err)
	}
	if len(plan.Comparisons) != 2 {
		t.Fatalf("comparison groups = %d, want 2 (different datasets are different questions): %#v",
			len(plan.Comparisons), plan.Comparisons)
	}
	digests := map[string]bool{}
	for _, group := range plan.Comparisons {
		if group.Status != operations.DBRealizationComparisonComparable || len(group.Entries) != 2 {
			t.Fatalf("a condition group changed: %#v", group)
		}
		digests[group.DatasetDigest] = true
	}
	if len(digests) != 2 || !digests["sha256:dataset-db-measure"] || !digests["sha256:dataset-db-measure-b"] {
		t.Fatalf("the plan merged conditions across datasets: %#v", digests)
	}
	// Both declared forms are executable for postgres, so the plan states the
	// ambiguity instead of picking one; the performance records are still
	// attached to both candidates.
	if len(plan.Plans) != 1 || plan.Plans[0].Status != "ambiguous" {
		t.Fatalf("two executable forms were not reported ambiguous: %#v", plan.Plans)
	}
	if len(plan.Plans[0].Candidates) != 3 {
		t.Fatalf("the unexecuted procedure declaration disappeared: %#v", plan.Plans[0].Candidates)
	}
	for _, candidate := range plan.Plans[0].Candidates {
		wantMeasured := candidate.Form != string(realization.DBExecutionFormStoredProcedure)
		if candidate.Performance == nil || candidate.Performance.Measured != wantMeasured {
			t.Fatalf("candidate %s measurement attribution changed: %#v", candidate.Form, candidate)
		}
		if wantMeasured && len(candidate.Performance.Measurements) != 2 {
			t.Fatalf("both measured conditions must retain their runs: %#v", candidate)
		}
		for _, run := range candidate.Performance.Measurements {
			if run.DeclarationMatch != "matched-declaration" {
				t.Fatalf("producer record did not match its declaration: %#v", run)
			}
		}
	}

	// A wrong Expected rows file stops the measurement instead of producing a
	// record of a wrong answer.
	wrongPath := filepath.Join(root, "wrong.json")
	writeDBRealizationFixture(t, wrongPath, `[{"customer.customer.customer_id": 42, "customer.customer.name": "Grace"}]`)
	wrongOut := filepath.Join(root, "wrong-measurement.json")
	err = runDBMeasureCommand(root, "master_data", "find_by_id", "postgres", inputPath, wrongPath,
		"sha256:dataset-db-measure", "sha256:workload-db-measure", samples, wrongOut, "")
	if err == nil || !strings.Contains(err.Error(), "independent Expected") {
		t.Fatalf("a wrong Expected did not stop the measurement: %v", err)
	}
	if _, statErr := os.Stat(wrongOut); statErr == nil {
		t.Fatalf("a wrong Expected still produced a measurement file")
	}
	// Both physical forms must accept the exact bigint result. A negative
	// in this combined fixture stops at the native SQL form, so repeat
	// the same independent Expected cases below with only the function
	// executable.
	largeInput := filepath.Join(root, "large-input.json")
	writeDBRealizationFixture(t, largeInput, `{"id":9007199254740992}`)
	numericCases := []struct {
		name string
		body string
		want bool
	}{
		{"exact", `[{"customer.customer.customer_id":9007199254740992,"customer.customer.name":"Large"}]`, true},
		{"adjacent", `[{"customer.customer.customer_id":9007199254740993,"customer.customer.name":"Large"}]`, false},
		{"fraction", `[{"customer.customer.customer_id":9007199254740992.1,"customer.customer.name":"Large"}]`, false},
	}
	for _, tc := range numericCases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			expected := filepath.Join(dir, "expected.json")
			out := filepath.Join(dir, "measurement.json")
			records := filepath.Join(dir, "records")
			writeDBRealizationFixture(t, expected, tc.body)
			err := runDBMeasureCommand(root, "master_data", "find_by_id", "postgres", largeInput, expected,
				"sha256:dataset-large", "sha256:workload-large", 1, out, records)
			if tc.want {
				if err != nil {
					t.Fatalf("exact bigint was refused: %v", err)
				}
				files, err := filepath.Glob(filepath.Join(records, "*.json"))
				if err != nil || len(files) != 2 {
					t.Fatalf("exact bigint measurement records = %v, %v", files, err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), "independent Expected") {
				t.Fatalf("incorrect numeric Expected was not refused: %v", err)
			}
			for _, path := range []string{out, records} {
				if _, err := os.Stat(path); !os.IsNotExist(err) {
					t.Fatalf("incorrect Expected produced %s or unexpected file error: %v", path, err)
				}
			}
		})
	}
	// Remove the SQL declaration only after completing the combined-form
	// tests. The physical table/function and all Expected values remain
	// unchanged; the unexecutable procedure remains declared.
	sqlPath := filepath.Join(root, "databases", "master-data", "query-realizations", "find-by-id-sql.tei")
	if err := os.Remove(sqlPath); err != nil {
		t.Fatal(err)
	}
	for _, tc := range numericCases {
		t.Run("function-only/"+tc.name, func(t *testing.T) {
			dir := t.TempDir()
			expected := filepath.Join(dir, "expected.json")
			out := filepath.Join(dir, "measurement.json")
			records := filepath.Join(dir, "records")
			writeDBRealizationFixture(t, expected, tc.body)
			err := runDBMeasureCommand(root, "master_data", "find_by_id", "postgres", largeInput, expected,
				"sha256:dataset-large", "sha256:workload-large", 1, out, records)
			if tc.want {
				if err != nil {
					t.Fatalf("function-only exact bigint was refused: %v", err)
				}
				files, err := filepath.Glob(filepath.Join(records, "*.json"))
				if err != nil || len(files) != 1 {
					t.Fatalf("function-only records = %v, %v", files, err)
				}
				observations, err := operations.ReadDBRealizationMeasurements(files)
				if err != nil || len(observations) != 1 ||
					observations[0].Form != realization.DBExecutionFormDatabaseFunction ||
					observations[0].Callable != schema+".find_customer" {
					t.Fatalf("function-only observation = %#v, %v", observations, err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), "database-function form returned rows that differ from the independent Expected") {
				t.Fatalf("function-only numeric mismatch was not observed: %v", err)
			}
			for _, path := range []string{out, records} {
				if _, err := os.Stat(path); !os.IsNotExist(err) {
					t.Fatalf("incorrect Expected produced %s or unexpected file error: %v", path, err)
				}
			}
		})
	}
	_ = time.Microsecond
}
