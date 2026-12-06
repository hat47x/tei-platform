// Command derived_execute_reader reads one row of public.school_students
// through its own database connection.
//
// It exists so the browser smoke (smoke_derived_execute.py) can verify what the
// Studio's run control wrote without sharing a pool with the Host: the reader
// is a separate process with its own connection, so a value it returns came
// from the database rather than from the Host's session.
//
// It prints one JSON object {"full_name": ..., "status": ...} for the row with
// student_id = 1, or {"full_name": null, "status": null} when the row is
// absent, and exits non-zero when the query itself fails.
package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"flag"
	"fmt"
	"os"

	_ "github.com/jackc/pgx/v5/stdlib"
)

func main() {
	dsn := flag.String("dsn", "", "PostgreSQL DSN to read through")
	flag.Parse()
	if *dsn == "" {
		fmt.Fprintln(os.Stderr, "derived_execute_reader: -dsn is required")
		os.Exit(2)
	}
	pool, err := sql.Open("pgx", *dsn)
	if err != nil {
		fmt.Fprintf(os.Stderr, "derived_execute_reader: %v\n", err)
		os.Exit(1)
	}
	defer pool.Close()

	row := pool.QueryRowContext(context.Background(),
		`SELECT full_name, status FROM public.school_students WHERE student_id = 1`)
	var fullName, status *string
	if err := row.Scan(&fullName, &status); err != nil {
		if err.Error() == "sql: no rows in result set" {
			fmt.Println(`{"full_name": null, "status": null}`)
			return
		}
		fmt.Fprintf(os.Stderr, "derived_execute_reader: %v\n", err)
		os.Exit(1)
	}
	out, err := json.Marshal(map[string]*string{"full_name": fullName, "status": status})
	if err != nil {
		fmt.Fprintf(os.Stderr, "derived_execute_reader: %v\n", err)
		os.Exit(1)
	}
	fmt.Println(string(out))
}
