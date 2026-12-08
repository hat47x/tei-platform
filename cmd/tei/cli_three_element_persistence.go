package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"tei/internal/database/persistence"
	"tei/internal/syntax"
	"tei/internal/threeelement"
	"tei/internal/threeelementpersist"
)

// runThreeElementPersistence reports the table and columns that are declared for the
// model's Data elements, and names the elements nothing is declared for.
//
// It reads no database. The point is to make the mapping a declaration rather than
// something a reader infers: an element with no table is listed as unmapped, and a column
// taken from the attribute's identity says so, so a consumer knows which names were stated
// and which were not.
//
// With -persist-file the mapping comes from TEI's own `persist` declaration, parsed by
// TEI's own parser. That way a developer does not state the same facts twice, and the
// three-element mapping cannot drift from the declaration TEI actually applies.
func runThreeElementPersistence(args []string, out io.Writer) (int, error) {
	fs := flag.NewFlagSet("three-element persistence", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	modelPath := fs.String("model", "", "path to three-element model JSON")
	persistPath := fs.String("persist-file", "",
		"path to a TEI .tei file holding a `persist` declaration to copy the mapping from")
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

	if strings.TrimSpace(*persistPath) != "" {
		return runPersistenceFromDeclaration(model, *persistPath, out)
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
			// ColumnSources and ProblemKinds are the closed vocabularies a consumer reads
			// against, so it can tell "no problem of a kind I know" from "a kind this
			// build does not know".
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

// runPersistenceFromDeclaration reads TEI's own `persist` declaration and reports the
// mapping it states for this model.
//
// The declaration is parsed by TEI's own parser, so there is one implementation of that
// language. Everything the declaration states for this model is copied; everything it does
// not state stays unmapped, and a declaration naming a Data the model does not declare is
// reported rather than dropped.
func runPersistenceFromDeclaration(model threeelement.ThreeElementModel, persistPath string,
	out io.Writer) (int, error) {

	text, err := os.ReadFile(persistPath)
	if err != nil {
		return failThreeElement("PERSIST_DECLARATION_FAILED", err.Error(), 2, out)
	}
	declaration, err := syntax.NewParser(string(text)).ParsePersistence()
	if err != nil {
		return failThreeElement("PERSIST_DECLARATION_FAILED",
			fmt.Sprintf("%s: %v", persistPath, err), 2, out)
	}

	applied := threeelementpersist.ApplyPersistenceDeclarations(model,
		[]persistence.Mapping{declaration})
	// The bridge takes a slice of TEI's mappings; one file states one.
	mapping := threeelement.DerivePersistenceMapping(applied.Model)
	problems := threeelement.ValidatePersistenceMapping(applied.Model)

	described := make([]string, 0,
		len(mapping.Tables)+len(mapping.UnmappedData)+len(applied.Unmatched)+
			len(applied.KeyDisagreements)+len(problems))
	for _, table := range mapping.Tables {
		described = append(described, fmt.Sprintf("table %s: %s", table.DataID, table.Table))
		for _, column := range table.Columns {
			line := fmt.Sprintf("  column %s -> %s (%s)", column.Attribute, column.Column, column.Source)
			if column.Key {
				line += " [key]"
			}
			described = append(described, line)
		}
	}
	for _, id := range mapping.UnmappedData {
		described = append(described, fmt.Sprintf(
			"unmapped %s: neither the model nor the declaration names a table for it", id))
	}
	for _, u := range applied.Unmatched {
		described = append(described, "the declaration names a Data the model does not: "+
			threeelementpersist.DescribeUnmatched(u))
	}
	for _, d := range applied.KeyDisagreements {
		described = append(described, threeelementpersist.DescribeKeyDisagreement(d))
	}
	for _, problem := range problems {
		described = append(described, threeelement.DescribePersistenceProblem(problem))
	}

	return writeThreeElementResponse(out, threeElementResponse{
		SchemaVersion: "tei.cli.three-element.persistence/v0",
		// The mapping was copied from the declaration TEI states. It says nothing about
		// what the database contains, and it read nothing.
		OK:      true,
		OKScope: threeelement.OKScopeProjectionProducedOnly,
		Result: struct {
			threeelement.PersistenceMapping
			Unmatched        []threeelementpersist.Unmatched       `json:"unmatched"`
			KeyDisagreements []threeelementpersist.KeyDisagreement `json:"keyDisagreements"`
			Problems         []threeelement.PersistenceProblem     `json:"problems"`
			ColumnSources    []string                              `json:"columnSources"`
			ProblemKinds     []string                              `json:"problemKinds"`
			Described        []string                              `json:"described"`
		}{
			PersistenceMapping: mapping,
			Unmatched:          applied.Unmatched,
			KeyDisagreements:   applied.KeyDisagreements,
			Problems:           problems,
			ColumnSources:      threeelement.PersistenceColumnSources(),
			ProblemKinds:       threeelement.PersistenceProblemKinds(),
			Described:          described,
		},
	}, 0)
}
