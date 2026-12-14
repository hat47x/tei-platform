// Package etlbatchslice's SQLite source: a real database read for the first
// ETL/Batch slice.
//
// The slice's first form reads a fixed TSV. That proves the pipeline, but a file
// this repository wrote is not data integration: nothing was queried, nothing
// could have been different from what the test expected. This file adds a real
// provider read so the same Filter → Convert → Aggregate pipeline runs over rows
// that came out of a database engine.
//
// The rules that keep this honest:
//
//   - It does not add a second reader. The database rows are rendered as TSV and
//     handed to Read, so header matching, type checking, key duplication and
//     finding codes are the same code the file path uses. A second row reader
//     would be the "second type system" the design forbids.
//   - The business period and the conversion table still come from the caller.
//     A database read does not decide which rate applies.
//   - The query it runs is written by the caller and executed as SQL. This is a
//     database read, not a semantic Query: the semantic model still describes
//     the rows, but TEI does not claim the SQL was derived from it.
package etlbatchslice

import (
	"context"
	"database/sql"
	"encoding/csv"
	"fmt"
	"strings"

	"tei/internal/semantic"
	"tei/internal/sourceindex"
)

// DatabaseSource describes one real-database read.
type DatabaseSource struct {
	// Driver is the database/sql driver name. It is explicit rather than
	// inferred from the DSN so a caller cannot accidentally open something other
	// than what it named.
	Driver string
	// DSN names the database. For SQLite it is a file path.
	DSN string
	// Query is the SQL the caller wants row-shaped input from. It must select
	// the columns the Data declares, in any order.
	Query string
	// Parameters binds the query's placeholders, when it has any.
	Parameters []any
}

// DatabaseReading is a Reading plus what a database read adds: the rows came from
// a live connection, and the query text is part of the provenance.
type DatabaseReading struct {
	Reading Reading `json:"reading"`
	// QueryDigest is the digest of the SQL text, so a reader can tell two reads
	// with the same row bytes but different queries apart.
	QueryDigest string `json:"queryDigest"`
	// DatabaseRevision names the source the reader was given. It is derived from
	// the driver and DSN the caller supplied; it does not prove the server's
	// contents, and it is not a row snapshot.
	DatabaseRevision string `json:"databaseRevision"`
	// AsOf is the source's own notion of "now", when the query returned one.
	// This slice does not read a clock to decide a business period, so the field
	// is a string the query produced, or empty.
	AsOf string `json:"asOf,omitempty"`
	// Unchecked repeats what the database read did not establish, so a clean
	// read is not read as "the table is valid".
	Unchecked []string `json:"unchecked,omitempty"`
}

// ReadDatabase reads rows from a real database and runs them through Read.
//
// The rows are rendered as tab-separated text with the Data's attribute symbols
// as the header, then handed to Read. Rendering is deliberately dumb: it does not
// coerce types, quote, or reorder. A NULL becomes an empty cell, which Read
// already treats as an absent value -- the same distinction the file path makes,
// so the two paths agree about NULL rather than each defining it.
func ReadDatabase(ctx context.Context, source DatabaseSource, data *semantic.Data, types map[string]semantic.Type, opts ReadOptions) (DatabaseReading, error) {
	if source.Driver == "" {
		return DatabaseReading{}, fmt.Errorf("the database source names no driver")
	}
	if source.DSN == "" {
		return DatabaseReading{}, fmt.Errorf("the database source names no database")
	}
	if strings.TrimSpace(source.Query) == "" {
		return DatabaseReading{}, fmt.Errorf("the database source names no query")
	}
	db, err := sql.Open(source.Driver, source.DSN)
	if err != nil {
		return DatabaseReading{}, fmt.Errorf("open the database: %w", err)
	}
	defer db.Close()

	rows, err := db.QueryContext(ctx, source.Query, source.Parameters...)
	if err != nil {
		return DatabaseReading{}, fmt.Errorf("run the query: %w", err)
	}
	defer rows.Close()

	columns, err := rows.Columns()
	if err != nil {
		return DatabaseReading{}, fmt.Errorf("read the result columns: %w", err)
	}
	// The header is the result's own column names, so Read's existing header
	// matching decides whether they name the Data's attributes. Renaming them
	// here would hide a mismatch the file path would report.
	//
	// The rows are written through encoding/csv (tab-delimited), not by raw
	// concatenation. A string cell that contains a tab, a newline or a quote
	// would otherwise break the row framing: the rendered bytes could read
	// back as more rows or more columns than were scanned, and two different
	// tables could render to the same bytes. csv's writer quotes exactly the
	// cells that need it, and Read's own csv.Reader — the one reader the
	// design allows — decodes them back, so the round trip is lossless and
	// the single-reader discipline holds. A writer error is returned, not
	// swallowed: a half-written frame is a partial read, not a shorter one.
	var builder strings.Builder
	writer := csv.NewWriter(&builder)
	writer.Comma = '\t'
	if err := writer.Write(columns); err != nil {
		return DatabaseReading{}, fmt.Errorf("render the header row: %w", err)
	}

	values := make([]any, len(columns))
	pointers := make([]any, len(columns))
	for i := range values {
		pointers[i] = &values[i]
	}
	for rows.Next() {
		if err := rows.Scan(pointers...); err != nil {
			return DatabaseReading{}, fmt.Errorf("scan a row: %w", err)
		}
		record := make([]string, len(values))
		for i, value := range values {
			record[i] = renderDatabaseCell(value)
		}
		if err := writer.Write(record); err != nil {
			return DatabaseReading{}, fmt.Errorf("render a row: %w", err)
		}
	}
	// A read that stopped because the driver failed is a partial read, not a
	// shorter result. Read must see it as partial, so the error is returned
	// rather than folded into the rows.
	if err := rows.Err(); err != nil {
		return DatabaseReading{}, fmt.Errorf("read the result rows: %w", err)
	}
	writer.Flush()
	if err := writer.Error(); err != nil {
		return DatabaseReading{}, fmt.Errorf("render the rows: %w", err)
	}

	input := []byte(builder.String())
	reading, err := Read(data, types, input, opts)
	if err != nil {
		return DatabaseReading{}, err
	}
	return DatabaseReading{
		Reading:          reading,
		QueryDigest:      sourceindex.Fingerprint([]byte(source.Query)),
		DatabaseRevision: sourceindex.Fingerprint([]byte(source.Driver + "\x1f" + source.DSN)),
		Unchecked: []string{
			"database-contents-not-attested: the read names the database it was given, not what the server holds",
			"row-order-is-the-query-order: no business order is asserted",
			"semantic-query-not-derived: the SQL is the caller's, not lowered from the Data",
			// The TSV frame renders NULL and the empty string as the same cell,
			// so this path cannot tell "the database holds NULL" from "the
			// database holds ''". Read reports both as an absent value — the
			// file path's convention — and whether an empty string is a real
			// value is a business declaration the Workspace would have to
			// carry. A use that must distinguish them needs a structured cell
			// handed to Read directly, which is a design decision this slice
			// does not make by inventing a second cell type.
			"null-and-empty-string-are-one-cell: a NULL and '' render to the same absent cell; distinguishing them is a structured-cell decision this path does not make",
		},
	}, nil
}

// renderDatabaseCell turns one driver value into a cell spelling.
//
// The mapping is the narrowest one that keeps the file path's distinctions:
//
//   - nil is an empty cell, which Read records as an absent value (not zero,
//     not the empty string).
//   - []byte is its text; a database that returns bytes for a decimal is
//     spelling its decimal as text, which is what the file path expects too.
//   - everything else uses fmt's default, which is exact for the integer and
//     string types a declared attribute can hold.
//
// It deliberately does not format floats: a float column would already have lost
// the decimal spelling the contract requires, so rendering one would invent a
// precision the read does not have. A caller whose column is a float should
// change the query to cast it, and see the difference.
func renderDatabaseCell(value any) string {
	switch typed := value.(type) {
	case nil:
		return ""
	case []byte:
		return string(typed)
	case string:
		return typed
	default:
		return fmt.Sprintf("%v", typed)
	}
}
