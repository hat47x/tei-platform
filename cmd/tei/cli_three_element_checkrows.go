package main

import (
	"context"
	"database/sql"
	"errors"
	"flag"
	"io"
	"strconv"
	"strings"

	_ "github.com/jackc/pgx/v5/stdlib"

	"tei/internal/threeelement"
	"tei/internal/threeelementpg"
)

// runThreeElementCheckRows closes the #4134 loop: it judges a row set against the
// obligations a row can settle.
//
// Without this, the generator and the obligation list were two facts that never
// met: a developer had rows and a list of things to check, and nothing said whether
// the rows satisfied the parts of the list a row can decide.
//
// Two ways to supply the set:
//   - `-rows n` generates n candidate rows per Data element and checks them,
//   - `-rows-file path` checks a document the developer wrote or read elsewhere.
//
// The second form is the one that yields evidence. A uniqueness verdict on the
// generator's own output is vacuous, because the generator made the keys distinct;
// the report says so, and it says which form was used.
func runThreeElementCheckRows(args []string, out io.Writer) (int, error) {
	fs := flag.NewFlagSet("three-element check-rows", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	modelPath := fs.String("model", "", "path to three-element model JSON")
	rows := fs.String("rows", "3", "how many candidate rows per Data element to generate and check")
	rowsFile := fs.String("rows-file", "", "path to a row set JSON to check instead of generating one")
	rowsDSN := fs.String("rows-dsn", "",
		"read rows from this PostgreSQL DSN using the mapping the model declares")
	persist := fs.String("persist", "",
		"path to a TEI .tei file or directory holding persist declarations to take the mapping from")
	dbLimit := fs.String("db-limit", "100",
		"most rows read per mapped element from the database (0 = no limit)")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			printHelp(out, fs, "three-element check-rows")
			return 0, nil
		}
		return failThreeElement(resultCodeInvalidArgument, err.Error(), 2, out)
	}
	if strings.TrimSpace(*modelPath) == "" {
		return failThreeElement(resultCodeInvalidArgument,
			"three-element check-rows requires -model", 2, out)
	}
	// Supplying both is ambiguous, so it is refused rather than silently preferring
	// one: a caller who passes both does not know which was checked.
	rowSources := 0
	if strings.TrimSpace(*rowsFile) != "" {
		rowSources++
	}
	if strings.TrimSpace(*rowsDSN) != "" {
		rowSources++
	}
	if *rows != "3" {
		rowSources++
	}
	if rowSources > 1 {
		return failThreeElement(resultCodeInvalidArgument,
			"three-element check-rows accepts one of -rows, -rows-file or -rows-dsn, not more", 2, out)
	}
	model, err := loadThreeElementModel(*modelPath)
	if err != nil {
		return failThreeElement(threeElementCodeModelLoadFailed, err.Error(), 2, out)
	}
	if strings.TrimSpace(*persist) != "" {
		resolved, _, resolveErr := resolveModelWithDeclaration(model, strings.TrimSpace(*persist))
		if resolveErr != nil {
			return failThreeElement(threeElementCodePersistDeclarationFailed, resolveErr.Error(), 2, out)
		}
		model = resolved
	}

	var dataset threeelement.GeneratedDataset
	if strings.TrimSpace(*rowsDSN) != "" {
		// The mapping is checked before the database is opened. A model that declares no
		// table states nothing about where its rows live, so connecting would be pointless
		// and deriving a table name from the identity would invent a declaration the model
		// never made. This refusal happens without a connection, which the test proves by
		// passing a DSN that cannot be reached.
		if !threeelement.DerivePersistenceMapping(model).Mapped {
			return failThreeElement(threeElementCodePersistenceUnmapped,
				"the model declares no persistence mapping: no Data element has a table, so "+
					"there is nothing to read and no name is derived from an identity", 2, out)
		}
		db, openErr := sql.Open("pgx", *rowsDSN)
		if openErr != nil {
			return failThreeElement(threeElementCodeRowsLoadFailed, openErr.Error(), 2, out)
		}
		defer func() { _ = db.Close() }()
		limit, convErr := strconv.Atoi(strings.TrimSpace(*dbLimit))
		if convErr != nil {
			return failThreeElement(resultCodeInvalidArgument,
				"three-element check-rows -db-limit must be an integer", 2, out)
		}
		dataset, _, err = threeelementpg.ReadRows(context.Background(), db, model,
			threeelementpg.ReadOptions{RowsPerElement: limit})
		if err != nil {
			return failThreeElement(threeElementCodeRowsLoadFailed, err.Error(), 2, out)
		}
	} else if strings.TrimSpace(*rowsFile) != "" {
		dataset, err = threeelement.DecodeRowSetFile(*rowsFile, model)
		if err != nil {
			return failThreeElement(threeElementCodeRowsLoadFailed, err.Error(), 2, out)
		}
	} else {
		rowCount, convErr := strconv.Atoi(strings.TrimSpace(*rows))
		if convErr != nil {
			return failThreeElement(resultCodeInvalidArgument,
				"three-element check-rows -rows must be an integer", 2, out)
		}
		dataset, err = threeelement.GenerateTestData(model, rowCount)
		if err != nil {
			return failThreeElement(resultCodeInvalidArgument, err.Error(), 2, out)
		}
	}

	report := threeelement.CheckRows(model, dataset)

	// The described lines are what a caller prints. They covered only the key findings,
	// so the other four kinds — a type mismatch, an undeclared attribute cell, a null in a
	// non-nullable column, a row for an undeclared Data element — were in the payload and
	// invisible in the output. A finding a caller cannot see is a finding they will not act
	// on.
	described := make([]string, 0, len(report.Findings)+
		len(report.TypeMismatches)+len(report.UndeclaredAttributes)+
		len(report.NullsInNonNullable)+len(report.UndeclaredData))
	for _, finding := range report.Findings {
		described = append(described, threeelement.DescribeRowFinding(finding))
	}
	for _, mismatch := range report.TypeMismatches {
		described = append(described, "type mismatch: "+mismatch)
	}
	for _, cell := range report.UndeclaredAttributes {
		described = append(described, "undeclared attribute: "+cell+" (the model does not declare it)")
	}
	for _, null := range report.NullsInNonNullable {
		described = append(described, "null in a non-nullable column: "+null)
	}
	for _, id := range report.UndeclaredData {
		described = append(described, "undeclared data: "+id+" (the model declares no such Data element)")
	}
	return writeThreeElementResponse(out, threeElementResponse{
		SchemaVersion: "tei.cli.three-element.check-rows/v0",
		// The judgement was produced. It says nothing about whether the rows mean
		// what the business means, and a satisfied uniqueness verdict on the
		// generator's own output is vacuous.
		OK:      true,
		OKScope: threeelement.OKScopeComparisonProducedOnly,
		Result: struct {
			threeelement.RowCheckReport
			// Described is the same findings as one line each.
			Described []string `json:"described"`
			// RowSetSource says who produced the set, so a reader learns the
			// provenance from the answer rather than from the invocation.
			RowSetSource string `json:"rowSetSource"`
			// RowSetNotCovered is what the SOURCE of the rows does not establish, as the
			// loader stated it. A database read states the bound it applied here, so a
			// caller who passed -db-limit sees what the read actually did rather than
			// having to remember what they asked for.
			RowSetNotCovered []string `json:"rowSetNotCovered"`
		}{
			RowCheckReport:   report,
			Described:        described,
			RowSetSource:     threeelement.DescribeRowSetSource(dataset),
			RowSetNotCovered: dataset.NotCovered,
		},
	}, 0)
}
