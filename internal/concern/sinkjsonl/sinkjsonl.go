// Package sinkjsonl stores concern records as JSON Lines.
//
// It reuses tei/internal/jsonl rather than writing a fourth copy of the append
// and read loop: the same owner-only file mode, the same missing-file rule
// (empty, not an error), and the same "a damaged line is an error and the
// records before it are returned" rule the access, run and effect journals use.
//
// The file holds evidence, not meaning: a line says what a contribution
// reported in one run. It does not prove that a database changed, that a
// notification was received, or that a grant is current.
package sinkjsonl

import (
	"context"
	"encoding/json"

	"tei/internal/concern"
	"tei/internal/jsonl"
)

// journalLabel is the name used in the read and append errors, so a reader of an
// error knows which file family it came from.
const journalLabel = "concern journal"

// Sink appends one JSON line per concern record to Path.
//
// A batch is appended record by record, so a failure part-way leaves the records
// already written on disk and returns the error. The caller must not read the
// error as "nothing was recorded": the engine reports a required record failure,
// and the file may hold a prefix.
type Sink struct {
	// Path is the JSON Lines file. Its directory is created when needed.
	Path string
}

// Emit implements concern.Sink.
func (s Sink) Emit(_ context.Context, records []concern.Record) error {
	for _, record := range records {
		if err := jsonl.Append(s.Path, journalLabel, record); err != nil {
			return err
		}
	}
	return nil
}

// Read decodes every record the file holds.
//
// A missing file reads as empty. A damaged line is an error, and the records
// before it are returned: silently dropping the rest would turn corruption into
// "nothing after this was recorded".
func Read(path string) ([]concern.Record, error) {
	return jsonl.Read(path, journalLabel, func(line []byte) (concern.Record, error) {
		var record concern.Record
		if err := json.Unmarshal(line, &record); err != nil {
			return concern.Record{}, err
		}
		return record, nil
	})
}
