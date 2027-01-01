package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"time"

	"tei/internal/core"
	"tei/internal/database"
	"tei/internal/driver"
	postgresquery "tei/internal/driver/queryruntime/postgres"
	"tei/internal/environment"
	"tei/internal/ir"
	"tei/internal/operations"
	"tei/internal/realization"
	"tei/internal/workspace"
)

// DBMeasureSchemaVersion identifies the answer `tei db-measure` writes.
const DBMeasureSchemaVersion = "tei.cli.db-measure/v0"

// measureWarmups is how many untimed executions precede the samples. Warmups
// are not part of any record: a measured duration includes a warm cache.
const measureWarmups = 3

// dbMeasureUnavailableForm names a form this World does not declare for the
// target, so "not measured" is never silent.
type dbMeasureUnavailableForm struct {
	Form   realization.DBExecutionForm `json:"form"`
	Reason string                      `json:"reason"`
}

type dbMeasureSurface struct {
	SchemaVersion  string                                `json:"schemaVersion"`
	Effect         string                                `json:"effect"`
	Database       core.CanonicalID                      `json:"database"`
	Contract       core.CanonicalID                      `json:"contract"`
	Query          core.LocalName                        `json:"query"`
	Provider       environment.DatabaseProvider          `json:"provider"`
	DatasetDigest  string                                `json:"datasetDigest"`
	WorkloadDigest string                                `json:"workloadDigest"`
	ExpectedDigest string                                `json:"expectedDigest"`
	Samples        int                                   `json:"samples"`
	Warmups        int                                   `json:"warmups"`
	Records        []operations.DBRealizationMeasurement `json:"records"`
	// RecordsDir is the directory the per-form record files were written to
	// (when -records-dir is given); each file is accepted by the plan intake.
	RecordsDir       string                               `json:"recordsDir,omitempty"`
	WrittenRecords   []string                             `json:"writtenRecords,omitempty"`
	Comparisons      []operations.DBRealizationComparison `json:"comparisons,omitempty"`
	UnavailableForms []dbMeasureUnavailableForm           `json:"unavailableForms,omitempty"`
	AuthorityLimits  []string                             `json:"authorityLimits"`
}

// runDBMeasureCommand measures the declared realizations of one Contract Query
// on a real PostgreSQL database against a caller-supplied independent Expected
// row set.
//
// It measures every form the Workspace declares exactly once (native SQL and
// database function). It does not compare the forms to declare one faster; it
// reports one measurement record per form with the same dataset, workload,
// Expected and sample count so a later comparison has a common basis.
func runDBMeasureCommand(
	workspacePath, databaseFilter, queryFilter, providerFlag,
	inputJSONPath, expectedRowsPath, datasetDigest, workloadDigest string,
	samples int, outPath, recordsDir string,
) error {
	if workspacePath == "" {
		return fmt.Errorf("db-measure requires -workspace")
	}
	if databaseFilter == "" || queryFilter == "" {
		return fmt.Errorf("db-measure requires -database and -query")
	}
	if expectedRowsPath == "" {
		return fmt.Errorf("db-measure requires -expected-rows: measuring without an independent Expected is not accepted")
	}
	if datasetDigest == "" || workloadDigest == "" {
		return fmt.Errorf("db-measure requires -dataset-digest and -workload-digest")
	}
	if samples <= 0 {
		return fmt.Errorf("db-measure -samples must be positive, not %d", samples)
	}
	provider := environment.ProviderPostgres
	if providerFlag != "" {
		provider = environment.DatabaseProvider(providerFlag)
	}
	if provider != environment.ProviderPostgres {
		return fmt.Errorf("db-measure composes PostgreSQL realizations only, not provider %q", provider)
	}
	loaded, err := workspace.Load(workspacePath)
	if err != nil {
		return err
	}
	target, contract, err := resolveDBMeasureTarget(loaded.World, databaseFilter, queryFilter)
	if err != nil {
		return err
	}
	rawInputs, err := readDBCallInputs(inputJSONPath)
	if err != nil {
		return err
	}
	inputs, err := convertDBCallInputs(contract, rawInputs)
	if err != nil {
		return err
	}
	expectedRows, expectedDigest, err := readDBMeasureExpectedRows(expectedRowsPath)
	if err != nil {
		return err
	}
	forms := dbMeasureForms(loaded.World, target, provider)
	if len(forms.records) == 0 {
		return fmt.Errorf("db-measure matched no executable realization for %s / provider %s: %v", target.Identity(), provider, forms.unavailable)
	}

	dsn := os.Getenv("TEI_DB_CALL_PG_DSN")
	if dsn == "" {
		return fmt.Errorf("TEI_DB_CALL_PG_DSN must be set outside the Workspace")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		return fmt.Errorf("PostgreSQL connection initialization failed")
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(30+samples*10)*time.Second)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		return fmt.Errorf("PostgreSQL connection failed")
	}

	host, hostErr := os.Hostname()
	if hostErr != nil || host == "" {
		host = "unknown-host"
	}
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if err != nil {
		return fmt.Errorf("cannot begin a read-only PostgreSQL transaction")
	}
	defer tx.Rollback()
	var providerVersion string
	_ = tx.QueryRowContext(ctx, "SELECT current_setting('server_version')").Scan(&providerVersion)

	measuredAt := time.Now()
	runner := postgresquery.Runner{DB: tx}
	records := make([]operations.DBRealizationMeasurement, 0, len(forms.records))
	for _, plan := range forms.records {
		executor, err := composeContractQueryExecutor(
			loaded.World,
			realization.ContractQueryExecutorBinding{
				Environment: "db-measure",
				Instance:    "db-measure",
				Target:      target,
				Executor:    "database.query.postgres",
				Form:        plan.form,
			},
			provider,
			runner,
		)
		if err != nil {
			return err
		}
		durations, err := measureDBCallForm(ctx, plan.form, executor, target, contract, inputs, expectedRows, samples)
		if err != nil {
			return err
		}
		measurement, err := operations.BuildDBRealizationMeasurement(
			target, provider, plan.form, plan.callable,
			datasetDigest, workloadDigest, expectedDigest,
			durations, measuredAt, host, providerVersion,
			"db-measure: caller-supplied independent Expected; read-only transaction",
		)
		if err != nil {
			return err
		}
		measurement.SchemaVersion = operations.DBRealizationRevisionMeasurementSchemaVersion
		measurement.ContractSignature = realization.ContractSignature(contract)
		measurement.DeclarationFingerprint = plan.declarationFingerprint
		measurement.InputFingerprint = dbMeasureInputFingerprint(contract, inputs, rawInputs)
		if err := operations.ValidateDBRealizationMeasurement(measurement); err != nil {
			return err
		}
		records = append(records, measurement)
	}
	if len(records) == 0 {
		return fmt.Errorf("db-measure matched no declared realization for %s / provider %s", target.Identity(), provider)
	}

	var writtenRecordPaths []string
	if recordsDir != "" {
		if err := os.MkdirAll(recordsDir, 0o755); err != nil {
			return fmt.Errorf("cannot create the records directory: %w", err)
		}
		for index, record := range records {
			recordPath := filepath.Join(recordsDir, fmt.Sprintf("record-%02d-%s.json", index, record.Form))
			encoded, err := json.MarshalIndent(record, "", "  ")
			if err != nil {
				return fmt.Errorf("cannot encode measurement record %d: %w", index, err)
			}
			if err := os.WriteFile(recordPath, append(encoded, byte(10)), 0o644); err != nil {
				return fmt.Errorf("cannot write measurement record %d: %w", index, err)
			}
			writtenRecordPaths = append(writtenRecordPaths, recordPath)
		}
	}

	surface := dbMeasureSurface{
		SchemaVersion:    DBMeasureSchemaVersion,
		Effect:           "declared-observation",
		Database:         target.Database,
		Contract:         target.Contract,
		Query:            target.Query,
		Provider:         provider,
		DatasetDigest:    datasetDigest,
		WorkloadDigest:   workloadDigest,
		ExpectedDigest:   expectedDigest,
		Samples:          samples,
		Warmups:          measureWarmups,
		Records:          records,
		RecordsDir:       recordsDir,
		WrittenRecords:   writtenRecordPaths,
		Comparisons:      operations.CompareDBRealizationMeasurements(records),
		UnavailableForms: forms.unavailable,
		AuthorityLimits: []string{
			"a-measurement-is-an-observation-on-the-named-host-and-dataset-not-a-general-performance-claim",
			"no-form-is-declared-faster-or-slower-here; the records share dataset/workload/Expected so a later comparison has one basis",
			"the-independent-Expected-is-supplied-by-the-caller-and-is-not-accepted-semantics",
			"comparison-basis-matching-does-not-establish-equivalent-execution-environments",
			"declaration-fingerprints-do-not-observe-live-database-bodies-or-dependencies",
			"a-read-only-transaction-is-not-evidence-that-the-function-is-semantically-read-only",
		},
	}
	if outPath == "" {
		writeJSON(surface)
		return nil
	}
	encoded, err := json.MarshalIndent(surface, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(outPath, append(encoded, byte(10)), 0o644)
}

// dbMeasurePlan is one form to measure, with the callable identity that goes
// into its measurement record.
type dbMeasurePlan struct {
	form                   realization.DBExecutionForm
	callable               realization.ContractQueryCallable
	declarationFingerprint string
}

type dbMeasureFormsResult struct {
	records     []dbMeasurePlan
	unavailable []dbMeasureUnavailableForm
}

// dbMeasureForms finds each supported execution form declared exactly once for
// the target and provider. A duplicate within one form or a declared but
// unsupported procedure is reported unavailable, not executed or substituted.
func dbMeasureForms(world ir.World, target realization.ContractQueryTarget, provider environment.DatabaseProvider) dbMeasureFormsResult {
	var out dbMeasureFormsResult
	sqlCount := 0
	var sqlRealization realization.ContractQuerySQLRealization
	for _, candidate := range world.ContractQuerySQLRealizations {
		if candidate.Target == target && candidate.Provider == provider {
			sqlRealization = candidate
			sqlCount++
		}
	}
	switch {
	case sqlCount == 1:
		out.records = append(out.records, dbMeasurePlan{form: realization.DBExecutionFormNativeSQL, declarationFingerprint: operations.DBSQLDeclarationFingerprint(sqlRealization)})
	case sqlCount > 1:
		out.unavailable = append(out.unavailable, dbMeasureUnavailableForm{Form: realization.DBExecutionFormNativeSQL, Reason: "more-than-one-realization-declared"})
	default:
		out.unavailable = append(out.unavailable, dbMeasureUnavailableForm{Form: realization.DBExecutionFormNativeSQL, Reason: "no-realization-declared"})
	}

	functionCount := 0
	procedureDeclared := false
	var function realization.ContractQueryCallableRealization
	for _, candidate := range world.ContractQueryCallableRealizations {
		if candidate.Target != target || candidate.Provider != provider {
			continue
		}
		switch candidate.Form {
		case realization.DBExecutionFormDatabaseFunction:
			function = candidate
			functionCount++
		case realization.DBExecutionFormStoredProcedure:
			procedureDeclared = true
		}
	}
	switch {
	case functionCount == 1:
		out.records = append(out.records, dbMeasurePlan{form: realization.DBExecutionFormDatabaseFunction, callable: function.Callable, declarationFingerprint: operations.DBCallableDeclarationFingerprint(function)})
	case functionCount > 1:
		out.unavailable = append(out.unavailable, dbMeasureUnavailableForm{Form: realization.DBExecutionFormDatabaseFunction, Reason: "more-than-one-callable-realization-declared"})
	default:
		out.unavailable = append(out.unavailable, dbMeasureUnavailableForm{Form: realization.DBExecutionFormDatabaseFunction, Reason: "no-callable-realization-declared"})
	}
	if procedureDeclared {
		out.unavailable = append(out.unavailable, dbMeasureUnavailableForm{Form: realization.DBExecutionFormStoredProcedure, Reason: "form-has-no-executor"})
	}
	return out
}

// measureDBCallForm runs warmups and samples of one executor, checking every
// result against the caller's Expected rows. A wrong answer stops the
// measurement: a duration of a wrong answer is not a measurement of this form.
func measureDBCallForm(
	ctx context.Context,
	form realization.DBExecutionForm,
	executor driver.ContractQueryExecutor,
	target realization.ContractQueryTarget,
	contract database.QueryContract,
	inputs map[string]any,
	expectedRows []map[string]any,
	samples int,
) ([]time.Duration, error) {
	for i := 0; i < measureWarmups; i++ {
		if err := executeAndCompareDBCallForm(ctx, form, executor, target, contract, inputs, expectedRows); err != nil {
			return nil, err
		}
	}
	durations := make([]time.Duration, 0, samples)
	for i := 0; i < samples; i++ {
		start := time.Now()
		if err := executeAndCompareDBCallForm(ctx, form, executor, target, contract, inputs, expectedRows); err != nil {
			return nil, err
		}
		durations = append(durations, time.Since(start))
	}
	return durations, nil
}

func executeAndCompareDBCallForm(
	ctx context.Context,
	form realization.DBExecutionForm,
	executor driver.ContractQueryExecutor,
	target realization.ContractQueryTarget,
	contract database.QueryContract,
	inputs map[string]any,
	expectedRows []map[string]any,
) error {
	result, err := executor.ExecuteContractQuery(ctx, target, contract, inputs)
	if err != nil {
		return fmt.Errorf("%s form failed: %w", form, err)
	}
	actual := make([]map[string]any, 0, len(result.Rows))
	for _, row := range result.Rows {
		attributes := make(map[string]any, len(row.Attributes))
		for attribute, value := range row.Attributes {
			attributes[string(attribute)] = value
		}
		actual = append(actual, attributes)
	}
	if !rowsEqualDBCall(actual, expectedRows) {
		return fmt.Errorf("%s form returned rows that differ from the independent Expected", form)
	}
	return nil
}

// resolveDBMeasureTarget resolves the database/contract/query triple and its
// Query signature exactly once.
func resolveDBMeasureTarget(world ir.World, databaseID, queryName string) (realization.ContractQueryTarget, database.QueryContract, error) {
	contractID := contractIDForDBCall(world, databaseID, queryName)
	if contractID == "" {
		return realization.ContractQueryTarget{}, database.QueryContract{}, fmt.Errorf("cannot resolve database %q and query %q to exactly one Contract Query", databaseID, queryName)
	}
	target := realization.ContractQueryTarget{
		Database: core.CanonicalID(databaseID),
		Contract: contractID,
		Query:    core.LocalName(queryName),
	}
	contract, err := contractForDBCall(world, target)
	if err != nil {
		return realization.ContractQueryTarget{}, database.QueryContract{}, err
	}
	return target, contract, nil
}

// readDBMeasureExpectedRows reads the caller's independent Expected rows and
// derives the Expected digest from the file bytes. The digest is of what the
// caller supplied, not of what the command observed.
func readDBMeasureExpectedRows(path string) ([]map[string]any, string, error) {
	encoded, err := os.ReadFile(path)
	if err != nil {
		return nil, "", fmt.Errorf("cannot read the Expected rows file: %w", err)
	}
	var rows []map[string]any
	decoder := json.NewDecoder(bytes.NewReader(encoded))
	decoder.UseNumber()
	if err := decoder.Decode(&rows); err != nil {
		return nil, "", fmt.Errorf("Expected rows are not a JSON array of objects: %w", err)
	}
	if err := decoder.Decode(new(json.RawMessage)); err != io.EOF {
		return nil, "", fmt.Errorf("Expected rows file must contain exactly one JSON array")
	}
	if len(rows) == 0 {
		return nil, "", fmt.Errorf("Expected rows are empty: an empty answer is not a measurement basis")
	}
	normalized := make([]map[string]any, 0, len(rows))
	for i, row := range rows {
		if row == nil {
			return nil, "", fmt.Errorf("Expected row %d is null, not an object", i+1)
		}
		out := make(map[string]any, len(row))
		for attribute, value := range row {
			// Retain non-int64 JSON numbers as their original spelling. The
			// input-parameter conversion is not the Expected comparator.
			if number, ok := value.(json.Number); ok {
				if integer, err := number.Int64(); err == nil {
					value = integer
				}
			}
			out[attribute] = value
		}
		normalized = append(normalized, out)
	}
	sum := sha256.Sum256(encoded)
	return normalized, "sha256:" + hex.EncodeToString(sum[:]), nil
}

// rowsEqualDBCall compares row sets by attribute value. The order of rows is
// not compared: the measurement does not assume the query has a declared order.
func rowsEqualDBCall(actual, expected []map[string]any) bool {
	if len(actual) != len(expected) {
		return false
	}
	used := make([]bool, len(expected))
	for _, actualRow := range actual {
		matched := false
		for i, expectedRow := range expected {
			if used[i] {
				continue
			}
			if attributeRowsEqual(actualRow, expectedRow) {
				used[i] = true
				matched = true
				break
			}
		}
		if !matched {
			return false
		}
	}
	return true
}

func attributeRowsEqual(a, b map[string]any) bool {
	if len(a) != len(b) {
		return false
	}
	for attribute, aValue := range a {
		bValue, exists := b[attribute]
		if !exists || !equalDBCallValue(aValue, bValue) {
			return false
		}
	}
	return true
}

// equalDBCallValue compares represented scalar values, not rounded
// approximations. JSON decimals retain their spelling; binary floats have
// their exact represented value, not an inferred decimal meaning. Numeric
// text is still text. No tolerance or semantic type is inferred here.
func equalDBCallValue(a, b any) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	// Keep the ordinary integer path allocation-free.
	if integerA, ok := a.(int64); ok {
		if integerB, ok := b.(int64); ok {
			return integerA == integerB
		}
	}
	numberA, numericA := numericDBCallValue(a)
	numberB, numericB := numericDBCallValue(b)
	if numericA || numericB {
		return numericA && numericB && numberA != nil && numberB != nil && numberA.Cmp(numberB) == 0
	}
	if textA, ok := textDBCallValue(a); ok {
		textB, okB := textDBCallValue(b)
		return okB && textA == textB
	}
	if booleanA, ok := a.(bool); ok {
		booleanB, okB := b.(bool)
		return okB && booleanA == booleanB
	}
	return reflect.DeepEqual(a, b)
}

// numericDBCallValue distinguishes a non-numeric value from a numeric
// representation that cannot be compared (nil rational). In particular,
// non-finite floats and unparseable numbers must not fall through to text or
// reflect equality.
func numericDBCallValue(value any) (*big.Rat, bool) {
	switch number := value.(type) {
	case int:
		return new(big.Rat).SetInt64(int64(number)), true
	case int32:
		return new(big.Rat).SetInt64(int64(number)), true
	case int64:
		return new(big.Rat).SetInt64(number), true
	case float32:
		return new(big.Rat).SetFloat64(float64(number)), true
	case float64:
		return new(big.Rat).SetFloat64(number), true
	case json.Number:
		if !json.Valid([]byte(number)) {
			return nil, true
		}
		parsed, ok := new(big.Rat).SetString(string(number))
		if !ok {
			return nil, true
		}
		return parsed, true
	default:
		return nil, false
	}
}

func textDBCallValue(value any) (string, bool) {
	switch text := value.(type) {
	case string:
		return text, true
	case []byte:
		return string(text), true
	default:
		return "", false
	}
}

// dbMeasureInputFingerprint digests the inputs as they are bound: name, declared
// type, whether each was given, the bound representation and its value. It
// returns "" when an input the Contract does not declare was given, because its
// type is then unknown. The values themselves are not recorded.
func dbMeasureInputFingerprint(contract database.QueryContract, bound, given map[string]any) string {
	type input struct {
		Name  core.LocalName   `json:"name"`
		Type  core.CanonicalID `json:"type"`
		Given bool             `json:"given"`
		Kind  string           `json:"kind"`
		Value any              `json:"value"`
	}
	declared := slices.Clone(contract.Inputs)
	slices.SortFunc(declared, func(a, b database.QueryInput) int { return strings.Compare(string(a.Name), string(b.Name)) })
	list, known := make([]input, 0, len(declared)), 0
	for _, in := range declared {
		_, ok := given[string(in.Name)]
		if ok {
			known++
		}
		value := bound[string(in.Name)]
		list = append(list, input{Name: in.Name, Type: in.Type, Given: ok, Kind: fmt.Sprintf("%T", value), Value: value})
	}
	encoded, err := json.Marshal(list)
	if err != nil || known != len(given) {
		return ""
	}
	digest := sha256.Sum256(encoded)
	return "sha256:" + hex.EncodeToString(digest[:])
}
