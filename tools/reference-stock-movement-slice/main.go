// Command reference-stock-movement-slice records one stock movement against a
// disposable PostgreSQL through the formal effect-commit boundary, and reports
// the outcome on three separate axes.
//
// It is the second business application's first vertical write slice: the read
// side (header-detail, browse, row rules) is already exercised by
// examples/stock-ledger, and this slice exercises the write side.
//
// It is a REFERENCE TOOL, not the product implementation. The owner routine it
// installs is a fixture; a deployment must install and verify its own. A green
// run against a disposable database is a reference result, not proof of
// production atomicity or durability.
package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"strconv"

	"github.com/jackc/pgx/v5/pgxpool"

	"tei/internal/security/effectcommit"
	effectpostgres "tei/internal/security/effectcommit/postgres"
)

func main() {
	os.Exit(run(context.Background(), os.Args[1:], os.Getenv, os.Stdout, os.Stderr))
}

// run is the whole command, so a test can drive it without a process.
func run(ctx context.Context, args []string, getenv func(string) string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("reference-stock-movement-slice", flag.ContinueOnError)
	flags.SetOutput(stderr)
	mode := flags.String("mode", "", "record | refuse | replay | lookup")
	movementID := flags.String("movement", "", "movement id (record, replay, lookup)")
	warehouseID := flags.String("warehouse", "1", "warehouse id (record, replay)")
	sku := flags.String("sku", "SKU-A", "sku (record, replay)")
	quantity := flags.String("quantity", "10", "quantity as decimal text (record, replay)")
	direction := flags.String("direction", "in", "in | out (record, replay)")
	movedOn := flags.String("moved-on", "2026-11-01", "movement date YYYY-MM-DD")
	countedOn := flags.String("counted-on", "", "count date YYYY-MM-DD; empty for none")
	expectedVersion := flags.Uint64("expected-version", 0, "resource version the write must see")
	confirm := flags.String("confirm-isolated", "", "must equal current_database()")
	if err := flags.Parse(args); err != nil {
		return 2
	}
	if *mode == "" || *confirm == "" {
		fmt.Fprintln(stderr, "-mode and -confirm-isolated are required")
		return 2
	}
	dsn := getenv("TEI_STOCK_MOVEMENT_PG_DSN")
	if dsn == "" {
		fmt.Fprintln(stderr, "TEI_STOCK_MOVEMENT_PG_DSN is empty")
		return 2
	}
	id, err := strconv.ParseInt(*movementID, 10, 64)
	if err != nil || id <= 0 {
		fmt.Fprintln(stderr, "-movement must be a positive integer")
		return 2
	}
	wh, err := strconv.ParseInt(*warehouseID, 10, 64)
	if err != nil || wh <= 0 {
		fmt.Fprintln(stderr, "-warehouse must be a positive integer")
		return 2
	}

	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		fmt.Fprintln(stderr, "cannot open the database")
		return 4
	}
	defer pool.Close()
	var actual string
	if err := pool.QueryRow(ctx, "select current_database()").Scan(&actual); err != nil || actual != *confirm {
		fmt.Fprintf(stderr, "-confirm-isolated %q does not equal current_database() %q\n", *confirm, actual)
		return 2
	}

	provider, err := effectpostgres.NewWithTrustedOwnerRoutine(pool, fixtureSchema)
	if err != nil {
		fmt.Fprintln(stderr, "the effect-commit provider could not be configured")
		return 4
	}
	runner := effectcommit.Runner{Provider: provider}

	var out outcome
	switch *mode {
	case "lookup":
		out = lookup(ctx, runner, movement{
			MovementID:  id,
			WarehouseID: wh,
			SKU:         *sku,
			Quantity:    *quantity,
			Direction:   *direction,
			MovedOn:     *movedOn,
			CountedOn:   *countedOn,
		}, *expectedVersion)
	case "record", "refuse", "replay":
		m := movement{
			MovementID:  id,
			WarehouseID: wh,
			SKU:         *sku,
			Quantity:    *quantity,
			Direction:   *direction,
			MovedOn:     *movedOn,
			CountedOn:   *countedOn,
		}
		out = record(ctx, runner, m, *expectedVersion)
		out.Input = inputAccepted
	default:
		fmt.Fprintf(stderr, "unknown -mode %q\n", *mode)
		return 2
	}
	if out.Input == "" {
		out.Input = inputAccepted
	}
	if err := out.valid(); err != nil {
		fmt.Fprintf(stderr, "the outcome is inconsistent: %v\n", err)
		return 4
	}
	fmt.Fprintln(stdout, out.String())
	fmt.Fprintf(stdout, "json: input=%s execution=%s business=%s\n", out.Input, out.Execution, out.Business)
	return exitCode(out)
}

// exitCode projects the outcome onto this CLI's own exit codes. They do not
// encode the reason; a caller that needs it reads the report.
func exitCode(o outcome) int {
	switch {
	case o.Input == inputRefused:
		return 2
	case o.Execution == executionUnknown:
		return 5
	case o.Execution == executionTechnicalFailure:
		return 4
	case o.Business == businessRefused:
		return 3
	case o.Business == businessRecorded:
		return 0
	}
	return 4
}
