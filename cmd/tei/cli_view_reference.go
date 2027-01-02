package main

import (
	"errors"
	"fmt"
	"io"
	"sort"
	"strconv"

	"tei/internal/driver"
)

// viewReadFailureCode names a failed -environment read. A lookup that found no
// row, or more than its declared one, is a negative answer about the subject
// (exit 1); every other failure is a read that gave no answer (exit 2, #6961).
func viewReadFailureCode(err error) string {
	var violation driver.ContractQueryCardinalityError
	if !errors.As(err, &violation) {
		return "VIEW_EXECUTION_FAILED"
	}
	if violation.Rows == 0 {
		return "SUBJECT_NOT_FOUND"
	}
	return "SUBJECT_AMBIGUOUS"
}

func writeReferenceReadText(out io.Writer, read referenceRead) (int, error) {
	fmt.Fprintf(out, "reference %s via %s.%s (%s, key basis: %s, result: %s)\n", read.Pattern, read.Contract, read.Query, read.Environment, read.KeyBasis, read.ResultCardinality)
	for _, key := range read.Keys {
		fmt.Fprintf(out, "  key %s -> %s (input %s, matched in row: %t)\n", key.SourceAttribute, key.TargetAttribute, key.Input, key.MatchedInRow)
	}
	fmt.Fprintf(out, "rows: %d\n", read.RowCount)
	for i, row := range read.Rows {
		names := make([]string, 0, len(row))
		for name := range row {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, name := range names {
			value := row[name]
			// Quoted, so a line break inside a value cannot look like an output line.
			if text, ok := value.(string); ok {
				value = strconv.Quote(text)
			}
			fmt.Fprintf(out, "  [%d] %s = %v\n", i+1, name, value)
		}
	}
	fmt.Fprintln(out, read.Note)
	return 0, nil
}
