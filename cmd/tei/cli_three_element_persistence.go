package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"

	"tei/internal/threeelement"
)

// runThreeElementPersistence reports the table and columns the model declares for its
// Data elements, and names the elements it declares none for.
//
// It reads no database. The point is to make the mapping a declaration the model states
// rather than something a reader infers: an element with no Table is listed as unmapped,
// and a column taken from the attribute's identity says so, so a consumer knows which
// names the model stated and which it did not.
func runThreeElementPersistence(args []string, out io.Writer) (int, error) {
	fs := flag.NewFlagSet("three-element persistence", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	modelPath := fs.String("model", "", "path to three-element model JSON")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			printHelp(out, fs, "three-element persistence")
			return 0, nil
		}
		return failThreeElement("INVALID_ARGUMENT", err.Error(), 2, out)
	}
	if strings.TrimSpace(*modelPath) == "" {
		return failThreeElement("INVALID_ARGUMENT",
			"three-element persistence requires -model", 2, out)
	}
	model, err := loadThreeElementModel(*modelPath)
	if err != nil {
		return failThreeElement("MODEL_LOAD_FAILED", err.Error(), 2, out)
	}

	mapping := threeelement.DerivePersistenceMapping(model)
	problems := threeelement.ValidatePersistenceMapping(model)

	// The described lines are what a caller prints. Every table, every column source and
	// every problem gets one, so nothing the payload carries is invisible in the output.
	described := make([]string, 0, len(mapping.Tables)+len(mapping.UnmappedData)+len(problems))
	for _, table := range mapping.Tables {
		described = append(described, fmt.Sprintf("table %s: %s",
			table.DataID, table.Table))
		for _, column := range table.Columns {
			line := fmt.Sprintf("  column %s -> %s (%s)",
				column.Attribute, column.Column, column.Source)
			if column.Key {
				line += " [key]"
			}
			described = append(described, line)
		}
	}
	for _, id := range mapping.UnmappedData {
		described = append(described,
			fmt.Sprintf("unmapped %s: the model declares no table, so this element's rows are not readable", id))
	}
	for _, problem := range problems {
		described = append(described, threeelement.DescribePersistenceProblem(problem))
	}

	return writeThreeElementResponse(out, threeElementResponse{
		SchemaVersion: "tei.cli.three-element.persistence/v0",
		// The mapping was derived from what the model declares. It says nothing about
		// what the database actually contains, and it read nothing.
		OK:      true,
		OKScope: threeelement.OKScopeProjectionProducedOnly,
		Result: struct {
			threeelement.PersistenceMapping
			// Problems are the ambiguities in the declared mapping: two elements
			// claiming one table, two attributes claiming one column.
			Problems []threeelement.PersistenceProblem `json:"problems"`
			// ColumnSources and ProblemKinds are the closed vocabularies a consumer
			// reads against, so it can tell "no problem of a kind I know" from "a kind
			// this build does not know".
			ColumnSources []string `json:"columnSources"`
			ProblemKinds  []string `json:"problemKinds"`
			// Described is the same answer as one line each.
			Described []string `json:"described"`
		}{
			PersistenceMapping: mapping,
			Problems:           problems,
			ColumnSources:      threeelement.PersistenceColumnSources(),
			ProblemKinds:       threeelement.PersistenceProblemKinds(),
			Described:          described,
		},
	}, 0)
}
