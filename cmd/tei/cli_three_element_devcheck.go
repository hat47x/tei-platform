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

// runThreeElementDevCheck runs the whole development-support cycle on one model and
// reports, once, what each step found and what none of them can judge.
//
// It exists so a team has one command to run repeatedly rather than four commands
// and four documents. It is a gate, not a verdict: a clean run means validation
// found no error and the candidate rows violated no key, and the answer states the
// five things that leaves unjudged.
//
// The row step runs on this command's own generated candidates, so its uniqueness
// verdict is vacuous. The report records that as "proves nothing" rather than as a
// pass.
func runThreeElementDevCheck(args []string, out io.Writer) (int, error) {
	fs := flag.NewFlagSet("three-element dev-check", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	modelPath := fs.String("model", "", "path to three-element model JSON")
	gate := fs.Bool("gate", false, "exit non-zero when the model is merge-blocking")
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
			printHelp(out, fs, "three-element dev-check")
			return 0, nil
		}
		return failThreeElement(resultCodeInvalidArgument, err.Error(), 2, out)
	}
	if strings.TrimSpace(*modelPath) == "" {
		return failThreeElement(resultCodeInvalidArgument,
			"three-element dev-check requires -model", 2, out)
	}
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
			"three-element dev-check accepts one of -rows, -rows-file or -rows-dsn, not more", 2, out)
	}
	rowCount, err := strconv.Atoi(strings.TrimSpace(*rows))
	if err != nil {
		return failThreeElement(resultCodeInvalidArgument,
			"three-element dev-check -rows must be an integer", 2, out)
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
	var report threeelement.DevCheckReport
	if strings.TrimSpace(*rowsDSN) != "" {
		// The same rule as check-rows: the mapping is inspected before the database is
		// opened, so a model that declares no table is refused without a connection and
		// no name is derived from an identity.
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
				"three-element dev-check -db-limit must be an integer", 2, out)
		}
		supplied, _, readErr := threeelementpg.ReadRows(context.Background(), db, model,
			threeelementpg.ReadOptions{RowsPerElement: limit})
		if readErr != nil {
			return failThreeElement(threeElementCodeRowsLoadFailed, readErr.Error(), 2, out)
		}
		report, err = threeelement.RunDevCheckOnRows(model, rowCount, supplied)
	} else if strings.TrimSpace(*rowsFile) != "" {
		supplied, loadErr := threeelement.DecodeRowSetFile(*rowsFile, model)
		if loadErr != nil {
			return failThreeElement(threeElementCodeRowsLoadFailed, loadErr.Error(), 2, out)
		}
		report, err = threeelement.RunDevCheckOnRows(model, rowCount, supplied)
	} else {
		report, err = threeelement.RunDevCheck(model, rowCount)
	}
	if err != nil {
		return failThreeElement(resultCodeInvalidArgument, err.Error(), 2, out)
	}

	described := make([]string, 0, len(report.Steps))
	for _, step := range report.Steps {
		line := step.Step + ": " + step.Detail
		if step.ProvesNothing {
			line += " (proves nothing)"
		}
		if !step.OK {
			line += " (failed)"
		}
		described = append(described, line)
	}
	code := 0
	// -gate turns the verdict into an exit code, so CI can fail on it. The default
	// invocation keeps the projection contract: exit 0 with ok:true, because `ok`
	// describes whether the report was produced, not whether the model is mergeable.
	// Exit 3 is used rather than 1 (which the envelope reserves for ok:false) so a
	// caller can tell "the gate refused this model" from "the command failed".
	if *gate && report.MergeBlocking {
		code = 3
	}
	return writeThreeElementResponse(out, threeElementResponse{
		SchemaVersion: "tei.cli.three-element.dev-check/v0",
		// The gate ran. `clean` is derived from the steps, and the five limits state
		// what a clean run does not establish.
		OK:      true,
		OKScope: threeelement.OKScopeProjectionProducedOnly,
		Result: struct {
			threeelement.DevCheckReport
			// Described is the same steps as one line each.
			Described []string `json:"described"`
			// GateRefused is true when -gate was given and the model is
			// merge-blocking, so the exit code and the payload say the same thing.
			GateRefused bool `json:"gateRefused"`
		}{
			DevCheckReport: report,
			Described:      described,
			GateRefused:    *gate && report.MergeBlocking,
		},
	}, code)
}
