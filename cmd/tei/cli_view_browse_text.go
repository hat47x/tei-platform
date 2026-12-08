package main

import (
	"fmt"
	"io"
	"sort"

	"tei/internal/core"
)

// writeBrowseReadText prints one browse read as a table of rows with the
// row-scoped rule answers beside them.
//
// It adds no rule and no coverage: the partial coverage, the reason for it and
// the rules that were not asked are printed as the read reported them, so a
// reader of the terminal output sees the same reservation the JSON carries.
func writeBrowseReadText(out io.Writer, read browseRead) (int, error) {
	var wrote int
	write := func(format string, args ...any) error {
		n, err := fmt.Fprintf(out, format+"\n", args...)
		wrote += n
		return err
	}
	if err := write("application %s / pattern %s / environment %s", read.Application, read.Pattern, read.Environment); err != nil {
		return wrote, err
	}
	if err := write("query %s / data %s / relation %s", read.Query, read.Data, read.Relation); err != nil {
		return wrote, err
	}
	if err := write("coverage %s: %s", read.Coverage, read.CoverageWhy); err != nil {
		return wrote, err
	}
	// The row set is reported before the rows: a reader must be able to tell a
	// short list from a list that was cut. When nothing was omitted the line is
	// still printed, because "rows 3 of 3" is a statement and a missing line
	// would be ambiguous.
	limit := "no limit"
	if read.RowLimit > 0 {
		limit = fmt.Sprintf("limit %d", read.RowLimit)
	}
	if err := write("rows %d read, %d printed, %d omitted (%s)",
		read.RowsRead, read.RowsPrinted, read.RowsOmitted, limit); err != nil {
		return wrote, err
	}
	rules := browseReadRuleIDs(read)
	if len(read.Rows) == 0 {
		if err := write("no rows"); err != nil {
			return wrote, err
		}
	} else {
		header := "key"
		for _, column := range read.Columns {
			header += "\t" + string(column)
		}
		for _, rule := range rules {
			header += "\t" + string(rule)
		}
		if err := write("%s", header); err != nil {
			return wrote, err
		}
		for _, row := range read.Rows {
			line := row.Key
			// The columns the Query selected come before the answers, in the
			// order the Query declared them.
			for _, column := range read.Columns {
				line += "\t" + browseCellText(row.Fields[string(column)])
			}
			for _, rule := range rules {
				answer := read.PerRow[row.Key][string(rule)]
				if reason := read.PerRowUndecided[row.Key][string(rule)]; reason != "" {
					answer += " (" + reason + ")"
				}
				if answer == "" {
					answer = "-"
				}
				line += "\t" + answer
			}
			if err := write("%s", line); err != nil {
				return wrote, err
			}
		}
	}
	if len(read.NotAsked) > 0 {
		ids := make([]string, 0, len(read.NotAsked))
		for id := range read.NotAsked {
			ids = append(ids, id)
		}
		sort.Strings(ids)
		for _, id := range ids {
			if err := write("not asked: %s: %s", id, read.NotAsked[id]); err != nil {
				return wrote, err
			}
		}
	}
	return wrote, nil
}

// browseCellText renders one value of a row for the text form. A field the row
// does not hold is written as such, and a field that holds no value is written
// as NULL: neither is the empty string, and a list that shows an empty cell
// for both would let a reader believe a value it never saw.
func browseCellText(field destinationField) string {
	switch field.State {
	case "not-fetched":
		return "not fetched"
	case "null":
		return "NULL"
	}
	switch value := field.Value.(type) {
	case nil:
		return "NULL"
	case string:
		return value
	case []byte:
		return string(value)
	default:
		return fmt.Sprint(value)
	}
}

// browseReadRuleIDs is every rule the read answered, sorted, so the text form
// prints the same column order on every run.
func browseReadRuleIDs(read browseRead) []core.CanonicalID {
	seen := map[core.CanonicalID]bool{}
	for _, answers := range read.PerRow {
		for rule := range answers {
			seen[core.CanonicalID(rule)] = true
		}
	}
	ids := make([]core.CanonicalID, 0, len(seen))
	for id := range seen {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	return ids
}
