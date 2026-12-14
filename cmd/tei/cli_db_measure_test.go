package main

import (
	"context"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/database"
	"tei/internal/driver"
	"tei/internal/environment"
	"tei/internal/realization"
)

func TestDBMeasureSchemaVersionIsPinned(t *testing.T) {
	if DBMeasureSchemaVersion != "tei.cli.db-measure/v0" {
		t.Fatalf("db-measure schema version changed: %q", DBMeasureSchemaVersion)
	}
}

func TestReadDBMeasureExpectedRowsKeepsTheCallerFileDigest(t *testing.T) {
	root := t.TempDir()
	good := filepath.Join(root, "expected.json")
	content := `[{"customer.customer.customer_id": 42, "customer.customer.name": "Ada"}]`
	if err := os.WriteFile(good, []byte(content), 0o644); err != nil {
		t.Fatalf("cannot write Expected rows: %v", err)
	}
	rows, digest, err := readDBMeasureExpectedRows(good)
	if err != nil {
		t.Fatalf("valid Expected rows were refused: %v", err)
	}
	if len(rows) != 1 || rows[0]["customer.customer.customer_id"] != int64(42) {
		t.Fatalf("Expected rows changed: %#v", rows)
	}
	if digest != digestOfText(content) {
		t.Fatalf("the Expected digest is not the caller file digest: %s", digest)
	}

	empty := filepath.Join(root, "empty.json")
	if err := os.WriteFile(empty, []byte(`[]`), 0o644); err != nil {
		t.Fatalf("cannot write the empty fixture: %v", err)
	}
	if _, _, err := readDBMeasureExpectedRows(empty); err == nil {
		t.Fatalf("empty Expected rows were accepted as a measurement basis")
	}
	bad := filepath.Join(root, "bad.json")
	if err := os.WriteFile(bad, []byte(`{"id": 42}`), 0o644); err != nil {
		t.Fatalf("cannot write the bad fixture: %v", err)
	}
	if _, _, err := readDBMeasureExpectedRows(bad); err == nil {
		t.Fatalf("a JSON object was accepted as Expected rows")
	}
}

func TestReadDBMeasureExpectedRowsRequiresOneCompleteDocument(t *testing.T) {
	path := filepath.Join(t.TempDir(), "expected.json")
	for _, tc := range []struct {
		name string
		body string
		want string
	}{
		{"trailing whitespace", "[{\"id\":42}] \n\t", ""},
		{"null attribute", `[{"id":null}]`, ""},
		{"second array", `[{"id":42}][{"id":43}]`, "exactly one JSON array"},
		{"invalid suffix", `[{"id":42}]x`, "exactly one JSON array"},
		{"null row", `[null]`, "row 1 is null"},
		{"mixed null row", `[{"id":42},null]`, "row 2 is null"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := os.WriteFile(path, []byte(tc.body), 0o644); err != nil {
				t.Fatal(err)
			}
			rows, digest, err := readDBMeasureExpectedRows(path)
			if tc.want != "" {
				if err == nil || !strings.Contains(err.Error(), tc.want) {
					t.Fatalf("Expected intake error = %v, want %q", err, tc.want)
				}
				return
			}
			if err != nil || len(rows) != 1 || digest != digestOfText(tc.body) {
				t.Fatalf("valid Expected changed: %#v, %s, %v", rows, digest, err)
			}
			value, exists := rows[0]["id"]
			var want any
			if tc.name == "trailing whitespace" {
				want = int64(42)
			}
			if !exists || len(rows[0]) != 1 || value != want {
				t.Fatalf("Expected attribute changed: %#v, want id=%v", rows[0], want)
			}
		})
	}
}

func TestDBMeasureExpectedPreservesNumericPrecision(t *testing.T) {
	path := filepath.Join(t.TempDir(), "expected.json")
	const body = `[{"id":9007199254740992,"fraction":9007199254740992.1,"wide":9223372036854775808}]`
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	rows, digest, err := readDBMeasureExpectedRows(path)
	if err != nil || len(rows) != 1 || digest != digestOfText(body) {
		t.Fatalf("Expected input = %#v, %s, %v", rows, digest, err)
	}
	if rows[0]["id"] != int64(9007199254740992) ||
		rows[0]["fraction"] != json.Number("9007199254740992.1") ||
		rows[0]["wide"] != json.Number("9223372036854775808") {
		t.Fatalf("Expected lost exact numbers: %#v", rows)
	}
}

func TestDBMeasureNumericComparisonDoesNotRound(t *testing.T) {
	for _, tc := range []struct {
		name string
		a, b any
		want bool
	}{
		{"same large integer", int64(9007199254740993), int64(9007199254740993), true},
		{"adjacent large integers", int64(9007199254740992), int64(9007199254740993), false},
		{"max int64", int64(9223372036854775807), int64(9223372036854775806), false},
		{"min int64", int64(-9223372036854775808), int64(-9223372036854775807), false},
		{"exact mixed", int64(42), float64(42), true},
		{"rounded mixed", int64(9007199254740993), float64(9007199254740992), false},
		{"max int64 and float", int64(9223372036854775807), float64(9223372036854775808), false},
		{"decimal whole", int64(42), json.Number("42.0"), true},
		{"exponent whole", int64(42), json.Number("4.2e1"), true},
		{"fraction lost by float", int64(9007199254740992), json.Number("9007199254740992.1"), false},
		{"different decimals", json.Number("0.10000000000000001"), json.Number("0.1"), false},
		{"same decimal", json.Number("0.10"), json.Number("0.1"), true},
		{"exact binary fraction", float64(0.5), json.Number("0.5"), true},
		{"approximate binary fraction", float64(0.1), json.Number("0.1"), false},
		{"numeric text", int64(42), "42", false},
		{"text bytes", "Ada", []byte("Ada"), true},
		{"null zero", nil, int64(0), false},
		{"infinity", math.Inf(1), math.Inf(1), false},
		{"nan", math.NaN(), math.NaN(), false},
		{"invalid numeric token", json.Number("1/2"), json.Number("1/2"), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, pair := range [][2]any{{tc.a, tc.b}, {tc.b, tc.a}} {
				if got := equalDBCallValue(pair[0], pair[1]); got != tc.want {
					t.Fatalf("comparison of %T(%v) and %T(%v) = %v, want %v", pair[0], pair[0], pair[1], pair[1], got, tc.want)
				}
			}
		})
	}
}

func TestRowsEqualDBCallComparesAttributesNotPosition(t *testing.T) {
	first := map[string]any{"customer.customer.customer_id": int64(42), "customer.customer.name": "Ada"}
	second := map[string]any{"customer.customer.customer_id": int64(43), "customer.customer.name": "Grace"}
	cases := []struct {
		name   string
		actual []map[string]any
		want   bool
	}{
		{"same order", []map[string]any{first, second}, true},
		{"reordered rows", []map[string]any{second, first}, true},
		{"numeric type difference", []map[string]any{{"customer.customer.customer_id": float64(42), "customer.customer.name": "Ada"}, second}, true},
		{"text as bytes", []map[string]any{{"customer.customer.customer_id": int64(42), "customer.customer.name": []byte("Ada")}, second}, true},
		{"wrong value", []map[string]any{{"customer.customer.customer_id": int64(7), "customer.customer.name": "Ada"}, second}, false},
		{"missing row", []map[string]any{first}, false},
		{"extra attribute", []map[string]any{{"customer.customer.customer_id": int64(42), "customer.customer.name": "Ada", "x": 1}, second}, false},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			expected := []map[string]any{first, second}
			if got := rowsEqualDBCall(testCase.actual, expected); got != testCase.want {
				t.Fatalf("rowsEqualDBCall = %v, want %v", got, testCase.want)
			}
		})
	}
}

type fakeMeasureExecutor struct {
	rows  []driver.ContractQueryRow
	err   error
	calls int
}

func (f *fakeMeasureExecutor) ExecuteContractQuery(context.Context, realization.ContractQueryTarget, database.QueryContract, map[string]any) (driver.ContractQueryResult, error) {
	f.calls++
	if f.err != nil {
		return driver.ContractQueryResult{}, f.err
	}
	return driver.ContractQueryResult{Rows: f.rows}, nil
}

func measureTarget() realization.ContractQueryTarget {
	return realization.ContractQueryTarget{Database: "master_data", Contract: "master_data.customer", Query: "find_by_id"}
}

func measureContract() database.QueryContract {
	return database.QueryContract{Name: "find_by_id"}
}

func measureExpectedRows() []map[string]any {
	return []map[string]any{{"customer.customer.customer_id": int64(42), "customer.customer.name": "Ada"}}
}

func TestMeasureDBCallFormKeepsOnlyCorrectAnswers(t *testing.T) {
	executor := &fakeMeasureExecutor{rows: []driver.ContractQueryRow{{
		Attributes: map[core.CanonicalID]any{
			"customer.customer.customer_id": int64(42),
			"customer.customer.name":        "Ada",
		},
	}}}
	durations, err := measureDBCallForm(
		context.Background(), realization.DBExecutionFormNativeSQL, executor,
		measureTarget(), measureContract(), map[string]any{}, measureExpectedRows(), 5,
	)
	if err != nil {
		t.Fatalf("a correct form failed to measure: %v", err)
	}
	if len(durations) != 5 {
		t.Fatalf("measured samples = %d, want 5", len(durations))
	}
	if executor.calls != measureWarmups+5 {
		t.Fatalf("executor calls = %d, want warmups+samples", executor.calls)
	}

	wrong := &fakeMeasureExecutor{rows: []driver.ContractQueryRow{{
		Attributes: map[core.CanonicalID]any{
			"customer.customer.customer_id": int64(7),
			"customer.customer.name":        "Ada",
		},
	}}}
	if _, err := measureDBCallForm(
		context.Background(), realization.DBExecutionFormNativeSQL, wrong,
		measureTarget(), measureContract(), map[string]any{}, measureExpectedRows(), 5,
	); err == nil || !strings.Contains(err.Error(), "differ from the independent Expected") {
		t.Fatalf("a wrong answer was measured: %v", err)
	}

	failing := &fakeMeasureExecutor{err: context.DeadlineExceeded}
	if _, err := measureDBCallForm(
		context.Background(), realization.DBExecutionFormNativeSQL, failing,
		measureTarget(), measureContract(), map[string]any{}, measureExpectedRows(), 5,
	); err == nil {
		t.Fatalf("an execution error was accepted as a measurement")
	}
}

func TestMeasureDBCallFormReturnsSamplesInOrder(t *testing.T) {
	executor := &fakeMeasureExecutor{rows: []driver.ContractQueryRow{{
		Attributes: map[core.CanonicalID]any{
			"customer.customer.customer_id": int64(42),
			"customer.customer.name":        "Ada",
		},
	}}}
	durations, err := measureDBCallForm(context.Background(), realization.DBExecutionFormNativeSQL, executor, measureTarget(), measureContract(), map[string]any{}, measureExpectedRows(), 3)
	if err != nil {
		t.Fatalf("measure failed: %v", err)
	}
	for _, duration := range durations {
		if duration < 0 {
			t.Fatalf("a negative duration was recorded: %v", durations)
		}
	}
}

func TestDBMeasureFormsNamesEveryDeclaredAndMissingForm(t *testing.T) {
	world := dbCallWorldFixture()
	world.ContractQuerySQLRealizations = []realization.ContractQuerySQLRealization{{
		Target:   measureTarget(),
		Provider: environment.ProviderPostgres,
	}}
	forms := dbMeasureForms(world, measureTarget(), environment.ProviderPostgres)
	if len(forms.records) != 2 {
		t.Fatalf("both declared forms were not planned: %#v", forms)
	}
	if len(forms.unavailable) != 0 {
		t.Fatalf("fully declared forms were reported unavailable: %#v", forms.unavailable)
	}

	sqlOnly := dbCallWorldFixture()
	sqlOnly.ContractQueryCallableRealizations = nil
	sqlOnly.ContractQuerySQLRealizations = []realization.ContractQuerySQLRealization{{
		Target:   measureTarget(),
		Provider: environment.ProviderPostgres,
	}}
	forms = dbMeasureForms(sqlOnly, measureTarget(), environment.ProviderPostgres)
	if len(forms.records) != 1 || len(forms.unavailable) != 1 || forms.unavailable[0].Form != realization.DBExecutionFormDatabaseFunction {
		t.Fatalf("a missing callable form was not named: %#v", forms)
	}

	ambiguous := dbCallWorldFixture()
	ambiguous.ContractQuerySQLRealizations = []realization.ContractQuerySQLRealization{
		{Target: measureTarget(), Provider: environment.ProviderPostgres},
		{Target: measureTarget(), Provider: environment.ProviderPostgres},
	}
	forms = dbMeasureForms(ambiguous, measureTarget(), environment.ProviderPostgres)
	for _, planned := range forms.records {
		if planned.form == realization.DBExecutionFormNativeSQL {
			t.Fatalf("one of two native SQL realizations was chosen: %#v", forms)
		}
	}
}

func TestDBMeasureFormsKeepSupportedFormsWhenProcedureIsDeclared(t *testing.T) {
	world := dbCallWorldFixture()
	function := world.ContractQueryCallableRealizations[0]
	procedure := function
	procedure.Form = realization.DBExecutionFormStoredProcedure
	procedure.Callable.Name = "read_customer"
	world.ContractQuerySQLRealizations = []realization.ContractQuerySQLRealization{{
		Target: measureTarget(), Provider: environment.ProviderPostgres,
	}}
	world.ContractQueryCallableRealizations = []realization.ContractQueryCallableRealization{procedure, function}
	forms := dbMeasureForms(world, measureTarget(), environment.ProviderPostgres)
	if len(forms.records) != 2 || forms.records[0].form != realization.DBExecutionFormNativeSQL || forms.records[1].form != realization.DBExecutionFormDatabaseFunction || forms.records[1].callable.Name != "find_customer" {
		t.Fatalf("procedure declaration changed the executable forms: %#v", forms)
	}
	if len(forms.unavailable) != 1 || forms.unavailable[0].Form != realization.DBExecutionFormStoredProcedure || forms.unavailable[0].Reason != "form-has-no-executor" {
		t.Fatalf("procedure refusal was not named: %#v", forms)
	}
	world.ContractQueryCallableRealizations = []realization.ContractQueryCallableRealization{procedure}
	forms = dbMeasureForms(world, measureTarget(), environment.ProviderPostgres)
	if len(forms.records) != 1 || forms.records[0].form != realization.DBExecutionFormNativeSQL {
		t.Fatalf("procedure-only callable declaration blocked native measurement: %#v", forms)
	}
	world.ContractQueryCallableRealizations = []realization.ContractQueryCallableRealization{function, function, procedure}
	forms = dbMeasureForms(world, measureTarget(), environment.ProviderPostgres)
	if len(forms.records) != 1 || forms.records[0].form != realization.DBExecutionFormNativeSQL || len(forms.unavailable) != 2 {
		t.Fatalf("duplicate function was chosen or blocked the independent SQL form: %#v", forms)
	}
}

func TestDBMeasureCommandRefusesMissingArguments(t *testing.T) {
	cases := []struct {
		name string
		run  func() error
		want string
	}{
		{"missing workspace", func() error {
			return runDBMeasureCommand("", "master_data", "find_by_id", "", "", "expected.json", "d", "w", 30, "", "")
		}, "-workspace"},
		{"missing expected rows", func() error {
			return runDBMeasureCommand("somewhere", "master_data", "find_by_id", "", "", "", "d", "w", 30, "", "")
		}, "-expected-rows"},
		{"missing digests", func() error {
			return runDBMeasureCommand("somewhere", "master_data", "find_by_id", "", "", "expected.json", "", "w", 30, "", "")
		}, "-dataset-digest"},
		{"non-positive samples", func() error {
			return runDBMeasureCommand("somewhere", "master_data", "find_by_id", "", "", "expected.json", "d", "w", 0, "", "")
		}, "-samples"},
		{"unsupported provider", func() error {
			return runDBMeasureCommand("somewhere", "master_data", "find_by_id", "sqlite", "", "expected.json", "d", "w", 30, "", "")
		}, "PostgreSQL"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			err := testCase.run()
			if err == nil || !strings.Contains(err.Error(), testCase.want) {
				t.Fatalf("expected a refusal naming %q, got %v", testCase.want, err)
			}
		})
	}
}
