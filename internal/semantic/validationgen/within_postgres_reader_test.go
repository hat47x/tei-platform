package validationgen_test

import (
	"context"
	"database/sql"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"

	"tei/internal/core"
	"tei/internal/database"
	postgresquery "tei/internal/driver/queryruntime/postgres"
	sqlquery "tei/internal/driver/queryruntime/sql"
	"tei/internal/driver/validationread"
	"tei/internal/environment"
	"tei/internal/query"
	"tei/internal/realization"
	"tei/internal/semantic"
	"tei/internal/semantic/validationeval"
)

// Reuse the product SQL Executor and Row source. The generated executable
// receives exactly the readings those paths produced, including attempt IDs.
func testWithinPostgresReader(t *testing.T, binary string, namespaces []semantic.Namespace, rule semantic.Validation, operators validationeval.Operators, highID core.CanonicalID) {
	t.Helper()
	dsn := os.Getenv("TEI_VALIDATION_READ_PG_DSN")
	if dsn == "" {
		t.Skip("real PostgreSQL not run: TEI_VALIDATION_READ_PG_DSN is unset")
	}
	const databaseName = "tei_validation_read_e2e"
	if os.Getenv("TEI_VALIDATION_READ_PG_CONFIRM_ISOLATED") != databaseName {
		t.Fatal("expected disposable PostgreSQL confirmation for this test")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal("initialize PostgreSQL test connection")
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	var confirmed string
	if err := db.QueryRowContext(ctx, "select current_database()").Scan(&confirmed); err != nil || confirmed != databaseName {
		t.Fatal("connect to the disposable PostgreSQL test database")
	}
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()

	var targetData semantic.Data
	var relation semantic.Relation
	for _, namespace := range namespaces {
		for _, data := range namespace.Data {
			if data.ID == "sales.order_line" {
				targetData = data
			}
			for _, candidate := range data.Relations {
				if candidate.ID == "sales.order.lines" {
					relation = candidate
				}
			}
		}
	}
	if targetData.ID == "" || relation.ID == "" {
		t.Fatal("the authored comparison Workspace must declare Order.lines")
	}

	// SELECT-only fixture. A narrow query omits the upper bound altogether;
	// the full query returns a known SQL NULL in its third row.
	const sqlRows = " from (values (1, 2.5::numeric, 2.5::numeric), (2, 2.5000000000000000001, 2.5), (3, 0, null), (4, 0, -1)) as r(n, qty, maximum) order by n"
	const rangeError = "the range specification is wrong"
	for _, tc := range []struct {
		name, selectList string
		columns          []query.ResultColumnMapping
		want             []withinReaderOutcome
		highStates       []validationeval.ValueState
	}{
		{
			name: "full", selectList: "qty, maximum",
			columns:    []query.ResultColumnMapping{{Column: "qty", Attribute: rule.Attribute}, {Column: "maximum", Attribute: highID}},
			want:       []withinReaderOutcome{{result: "satisfied"}, {result: "not-satisfied"}, {result: "satisfied"}, {errorContains: rangeError}},
			highStates: []validationeval.ValueState{validationeval.ValuePresent, validationeval.ValuePresent, validationeval.ValueNull, validationeval.ValuePresent},
		},
		{
			name: "narrow", selectList: "qty",
			columns: []query.ResultColumnMapping{{Column: "qty", Attribute: rule.Attribute}},
			want: []withinReaderOutcome{
				{result: "undecided", reason: "value-not-fetched"}, {result: "undecided", reason: "value-not-fetched"},
				{result: "undecided", reason: "value-not-fetched"}, {result: "undecided", reason: "value-not-fetched"},
			},
			highStates: []validationeval.ValueState{validationeval.ValueNotFetched, validationeval.ValueNotFetched, validationeval.ValueNotFetched, validationeval.ValueNotFetched},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			target := realization.ContractQueryTarget{Database: "testdb", Contract: "testdb.within", Query: core.LocalName(tc.name)}
			contract := database.QueryContract{Name: tc.name, Result: targetData.ID, ResultCardinality: database.QueryResultMany}
			executor := sqlquery.Executor{
				Provider: environment.ProviderPostgres,
				Runner:   postgresquery.Runner{DB: tx},
				Realizations: []realization.ContractQuerySQLRealization{{
					Target: target, Provider: environment.ProviderPostgres, Source: "select " + tc.selectList + sqlRows, ResultColumns: tc.columns,
				}},
			}
			result, err := executor.ExecuteContractQuery(ctx, target, contract, nil)
			if err != nil {
				t.Fatal(err)
			}
			detail, err := validationread.NewDetail(namespaces, relation, targetData, result.Rows, validationeval.CoverageComplete)
			if err != nil {
				t.Fatal(err)
			}
			if detail.Len() != len(tc.want) {
				t.Fatalf("got %d rows, want %d", detail.Len(), len(tc.want))
			}
			for index, want := range tc.want {
				row, err := detail.Row(index)
				if err != nil {
					t.Fatal(err)
				}
				checked, checkErr := validationeval.Decide(rule, row, operators)
				var evaluator withinReaderOutcome
				switch {
				case checkErr != nil:
					evaluator.errorContains = checkErr.Error()
				case checked.Undecided != nil:
					evaluator.result, evaluator.reason = "undecided", string(checked.Undecided.Reason)
				default:
					evaluator.result = string(checked.Result)
				}
				if !want.matches(evaluator) {
					t.Fatalf("row %d evaluator: got %+v, want %+v", index, evaluator, want)
				}

				input := withinProcessInput{Rule: string(rule.ID), Attributes: map[string]withinProcessReading{}}
				for _, attribute := range []core.CanonicalID{rule.Attribute, highID} {
					reading, err := row.ReadNumber(attribute)
					if err != nil {
						t.Fatal(err)
					}
					attempt, known := row.ReadAttempt(attribute)
					observed := withinProcessReading{State: string(reading.State), Attempt: attempt, AttemptKnown: known}
					if reading.Value != nil {
						observed.Number = reading.Value.RatString()
					}
					input.Attributes[string(attribute)] = observed
				}
				value, upper := input.Attributes[string(rule.Attribute)], input.Attributes[string(highID)]
				if value.State != string(validationeval.ValuePresent) || upper.State != string(tc.highStates[index]) ||
					!value.AttemptKnown || !upper.AttemptKnown || value.Attempt == "" || value.Attempt != upper.Attempt {
					t.Fatalf("row %d returned wrong acquisition evidence: %+v", index, input.Attributes)
				}
				got := runWithinProcess(t, binary, input)
				if !want.matches(withinReaderOutcome{got.Result, got.Reason, got.Error}) ||
					!slices.Equal(got.Reads, []string{string(rule.Attribute), string(highID)}) {
					t.Fatalf("row %d generated executable: got %+v, want %+v", index, got, want)
				}
			}
		})
	}
}

type withinReaderOutcome struct{ result, reason, errorContains string }

func (want withinReaderOutcome) matches(got withinReaderOutcome) bool {
	return got.result == want.result && got.reason == want.reason &&
		(got.errorContains == "" && want.errorContains == "" ||
			want.errorContains != "" && strings.Contains(got.errorContains, want.errorContains))
}
