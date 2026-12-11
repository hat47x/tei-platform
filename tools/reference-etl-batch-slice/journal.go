package etlbatchslice

import (
	"strings"

	"tei/internal/runlog"
)

// The journal is the append-only record of attempts the resume decision reads
// (design §9.2, #4411 W7). The per-run run.json that Publish writes is a
// snapshot of one attempt; the journal is the history that says what earlier
// attempts did. A resume decision made from run.json alone would compare an
// attempt with itself, so the CLI writes every published run here and reads it
// back before a repeat.
//
// The file format is runlog's own: one JSON record per line, read and written
// through runlog.File. This package does not define a second journal shape.

// JournalFileName is the journal file the batch runner appends to, beside the
// published outputs. It is one append-only history, not a per-attempt
// snapshot: the accumulated records are what make the resume decision
// answerable.
const JournalFileName = "run-journal.jsonl"

// JournalPath returns the journal path beside the published outputs in dir.
func JournalPath(dir string) string {
	return dir + "/" + JournalFileName
}

// JournalRecord converts a published RunRecord into the runlog record the
// resume decision reads. The mapping is deliberately narrow: it carries the
// identity and version columns the resume conditions compare, and nothing
// else. A field the decision does not read is left out rather than copied on
// the chance a future check might want it.
//
// The verdict becomes the runlog status: a complete run is Completed, a failed
// or refused run is Failed, and everything else (partial, unavailable) is
// Running, because from the resume decision's point of view those runs did not
// finish their work. The input digest rides in Key so two runs over different
// inputs are different runs even when the caller reuses a plan ID.
func JournalRecord(record RunRecord) runlog.Record {
	return runlog.Record{
		RunKey:         record.RunKey,
		PlanID:         record.PlanID,
		Key:            []string{record.InputDigest},
		Attempt:        record.Attempt,
		FenceEpoch:     record.FenceEpoch,
		Status:         journalStatus(record.Verdict),
		PlanRevision:   record.MeaningRevision,
		SourceRevision: record.SourceRevision,
		// Unresolved rides through: the recovery rule (runlog.Record.Unresolved)
		// acts on exactly this list, so a resume decision read from this journal
		// must see the same durable state the rule acts on (#4411 W7). A record
		// that dropped it would let a resume bypass the lookup-first stop.
		Unresolved: record.Unresolved,
	}
}

// journalStatus maps the slice's verdict onto runlog's closed status set. The
// mapping is total: a verdict added to the vocabulary without a mapping here
// fails the build (the default refuses rather than guessing).
func journalStatus(verdict Verdict) runlog.Status {
	switch verdict {
	case VComplete:
		return runlog.Completed
	case VPartial, VUnavailable:
		return runlog.Running
	default:
		// Partial and unavailable runs did not finish their work: the next
		// attempt asks whether it may continue, and the decision answers from
		// the versions, not from optimism.
		return runlog.Running
	}
}

// AppendJournal appends one published run to the journal at path. The append
// happens after publish succeeds: a run that failed to publish has no output
// generation to resume toward, and journaling it would make the next attempt
// ask to continue work that was never written. An empty path journals nothing:
// a caller that names no journal has no history to consult later.
func AppendJournal(path string, record RunRecord) error {
	if strings.TrimSpace(path) == "" {
		return nil
	}
	return runlog.File{Path: path}.Append(JournalRecord(record))
}
