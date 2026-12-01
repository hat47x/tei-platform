// Command reference-order-confirm-slice is the first vertical slice of the
// cross-issue review on #5798: one order confirmation that checks, in one run,
//
//   - S1 operation context: the business date, actor, entry and tenant are
//     fixed once and every step reads them instead of the clock;
//   - S2 commit unit: the order number is issued in the commit unit the
//     numbering declaration names (gaps: not-allowed = the business
//     transaction, gaps: allowed = a separate short transaction);
//   - S3 result product: input, execution and business outcome are separate
//     axes; the exit code and stderr are lossy projections of the stdout JSON.
//
// It is a reference tool for the sample, not the product implementation.
package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"strconv"

	"tei/internal/failure"
	"tei/tools/internal/postgresdb"
)

func main() {
	os.Exit(run(context.Background(), os.Args[1:], os.LookupEnv, os.Stdout, os.Stderr))
}

type lookupEnvFunc func(string) (string, bool)

func run(ctx context.Context, args []string, lookupEnv lookupEnvFunc, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("reference-order-confirm-slice", flag.ContinueOnError)
	flags.SetOutput(stderr)
	mode := flags.String("mode", "", "prepare | confirm | read | seed-counter | cleanup")
	schema := flags.String("schema", defaultSchema, "fixture schema inside the dedicated database")
	orderID := flags.String("order", "", "order id (confirm, read)")
	businessDate := flags.String("business-date", "", "business date YYYY-MM-DD (confirm); never taken from the clock")
	actor := flags.String("actor", "", "who confirms (confirm)")
	entry := flags.String("entry", "cli", "entry point (confirm)")
	tenant := flags.String("tenant", "", "tenant (confirm)")
	gaps := flags.String("numbering-gaps", "", "allowed | not-allowed; required, no default")
	reset := flags.String("numbering-reset", "", "never | yearly | monthly | daily; required, no default")
	storeKey := flags.String("store-key", "", "counter row (seed-counter)")
	value := flags.Int("value", 0, "counter value (seed-counter)")
	if err := flags.Parse(args); err != nil {
		if *mode == "confirm" {
			return inputRefused("invalid-arguments", err.Error()).Emit(stdout, stderr)
		}
		return ExitInputRefused
	}

	if *mode == "confirm" {
		// Everything a confirm needs from its caller is checked before a
		// connection is opened, so an input refusal never touches the database.
		id, err := strconv.ParseInt(*orderID, 10, 64)
		if err != nil || id <= 0 {
			return inputRefused("invalid-order-id", fmt.Sprintf("order id %q is not a positive integer", *orderID)).Emit(stdout, stderr)
		}
		op, err := FixOperationContext(*businessDate, *actor, *entry, *tenant)
		if err != nil {
			return inputRefused("invalid-operation-context", err.Error()).Emit(stdout, stderr)
		}
		contract, err := resolveOrderNumbering(*gaps, *reset)
		if err != nil {
			return inputRefused("numbering-declaration-incomplete", err.Error()).Emit(stdout, stderr)
		}
		if err := checkSchemaName(*schema); err != nil {
			return inputRefused("invalid-schema", err.Error()).Emit(stdout, stderr)
		}
		db, err := open(lookupEnv)
		if err != nil {
			r := technical(newResult(), "connect-failed", err)
			r.Input = InputAxis{State: InputAccepted}
			r.OperationContext = op.View()
			r.Business.OrderID = id
			return r.Emit(stdout, stderr)
		}
		defer db.Close()
		if err := checkDedicatedDatabase(ctx, db); err != nil {
			r := technical(newResult(), "database-refused", err)
			r.Input = InputAxis{State: InputAccepted}
			r.OperationContext = op.View()
			r.Business.OrderID = id
			r.Execution.Retry = failure.NotRetryable
			return r.Emit(stdout, stderr)
		}
		return confirmer{db: db, schema: *schema, contract: contract}.Confirm(ctx, op, id).Emit(stdout, stderr)
	}

	db, err := open(lookupEnv)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return ExitTechnicalFailure
	}
	defer db.Close()
	switch *mode {
	case "prepare":
		err = prepare(ctx, db, *schema)
	case "cleanup":
		err = cleanup(ctx, db, *schema)
	case "seed-counter":
		err = setCounter(ctx, db, *schema, *storeKey, *value)
	case "read":
		var id int64
		id, err = strconv.ParseInt(*orderID, 10, 64)
		if err == nil {
			var row orderRow
			row, err = readOrder(ctx, db, *schema, id)
			if err == nil {
				err = json.NewEncoder(stdout).Encode(struct {
					OrderID int64 `json:"orderId"`
					orderRow
				}{id, row})
			}
		}
	default:
		fmt.Fprintf(stderr, "unknown -mode %q\n", *mode)
		return ExitInputRefused
	}
	if err != nil {
		fmt.Fprintln(stderr, err)
		return ExitTechnicalFailure
	}
	return 0
}

func open(lookupEnv lookupEnvFunc) (*sql.DB, error) {
	dsn, ok := lookupEnv(dsnEnv)
	if !ok || dsn == "" {
		return nil, fmt.Errorf("%s is not set: point it at a dedicated, disposable database named %s", dsnEnv, expectedDatabaseName)
	}
	return postgresdb.OpenSQL(dsn)
}
