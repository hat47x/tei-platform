// Command derived_execute_reader reads public.school_students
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
// With -all it prints a complete ordered array, preserving decimal text and NULL.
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
	all := flag.Bool("all", false, "Read all student rows for independent verification")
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

	if *all {
		if err := readAll(pool); err != nil {
			fmt.Fprintf(os.Stderr, "derived_execute_reader: %v\n", err)
			os.Exit(1)
		}
		return
	}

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

func readAll(pool *sql.DB) error {
	rows, err := pool.QueryContext(context.Background(),
		`SELECT student_id::text, class_id::text, full_name, score::text, status
		FROM public.school_students ORDER BY student_id`)
	if err != nil {
		return err
	}
	defer rows.Close()
	out := make([]map[string]*string, 0)
	seen := make(map[string]bool)
	for rows.Next() {
		var id, classID, name, score, status *string
		if err := rows.Scan(&id, &classID, &name, &score, &status); err != nil {
			return err
		}
		if id == nil || seen[*id] {
			return fmt.Errorf("missing or duplicate student identity")
		}
		seen[*id] = true
		out = append(out, map[string]*string{
			"student_id": id, "class_id": classID, "full_name": name,
			"score": score, "status": status,
		})
	}
	if err := rows.Err(); err != nil {
		return err
	}
	data, err := json.Marshal(out)
	if err != nil {
		return err
	}
	_, err = fmt.Println(string(data))
	return err
}
