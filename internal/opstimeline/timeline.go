// Package opstimeline reads the journals TEI already writes — the run log, the
// effect journal, the access journal, and the issued-grant log — and presents
// them as one operations timeline.
//
// It deliberately adds no journal, no record format, and no timestamp. The four
// journals exist because four different decisions are recorded (a run attempt,
// an effect attempt, an access check, a grant issuance), and each was written
// where its decision is made. A fifth store that copied their fields would be a
// second source of truth for the same facts, which is the failure this package
// avoids by reading them in place.
//
// # What the timeline does not claim
//
// None of the four journals records when a decision was made. Ordering is
// therefore established only inside one journal (by line), and the order between
// two journals is unknown. A reader that needs "what happened first" across
// journals has to obtain it from a record that carries time, and none of these
// do. The Timeline states this in Ordering rather than leaving a reader to infer
// an order from the order of the fields.
//
// # Three states, not two
//
// A journal the caller did not name, a journal that was never written, and a
// journal that was read are three different answers. The first means "nothing
// was asked"; the second means "nothing was recorded"; the third means "this is
// what was recorded". Collapsing the first two into "empty" hides a caller that
// forgot a path behind a run that looks clean.
package opstimeline

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"

	"tei/internal/access"
	"tei/internal/command"
	"tei/internal/effectlog"
	"tei/internal/jsonl"
	"tei/internal/runlog"
	"tei/internal/semantic"
)

// Source names one of the journals this package reads.
type Source string

const (
	SourceRunLog        Source = "run-log"
	SourceEffectJournal Source = "effect-journal"
	SourceAccessJournal Source = "access-journal"
	SourceIssueLog      Source = "issue-log"
	// SourceOperationLog is the reference operation log written by
	// `tei view -execute -operation-log`. It is the one record that carries both
	// a business operation's request and the effect the executor reported, so it
	// is the record that links a business operation to what happened.
	SourceOperationLog Source = "operation-log"
)

// Sources lists every source in report order. A diagnostic that rejects a value
// quotes this slice, so the accepted set and the message cannot drift.
var Sources = []Source{SourceRunLog, SourceEffectJournal, SourceAccessJournal, SourceIssueLog, SourceOperationLog}

// CorrelationKind names the identifier vocabulary an event can be found by.
//
// The kinds are kept apart because the identifiers are not interchangeable. A
// run-key identifies one attempt of one run plan (runlog.RunKey); a deployment
// run ID identifies a durable deployment run; a capability or rule ID names a
// declaration. This package never derives one from another, and it does not join
// a run-key to a deployment run ID: nothing in the journals establishes that
// they name the same thing.
type CorrelationKind string

const (
	CorrelationRunKey     CorrelationKind = "run-key"
	CorrelationPlan       CorrelationKind = "plan"
	CorrelationCapability CorrelationKind = "capability"
	CorrelationRule       CorrelationKind = "rule"
	// CorrelationApplication and CorrelationPattern come from the operation log.
	// They are separate kinds because an application ID and a pattern ID name
	// different declarations: a pattern can be shared by several applications, and
	// matching one to the other would assert an identity no record states.
	CorrelationApplication CorrelationKind = "application"
	CorrelationPattern     CorrelationKind = "pattern"
)

// Correlation is one identifier an event can be found by.
type Correlation struct {
	Kind  CorrelationKind `json:"kind"`
	Value string          `json:"value"`
}

// Event is one recorded decision, as it was written.
//
// Raw holds the journal line byte for byte. The typed correlations are a reading
// of that line, not a replacement for it: a reader that needs a field this
// package does not interpret reads Raw, and a field added to a journal record
// later stays visible here without a change to this package.
type Event struct {
	Source       Source          `json:"source"`
	Line         int             `json:"line"`
	Correlations []Correlation   `json:"correlations,omitempty"`
	Raw          json.RawMessage `json:"raw"`
}

// JournalStatus is how one journal answered the read.
type JournalStatus string

const (
	// StatusNotSupplied means the caller named no path for this journal, so
	// nothing was asked. It is not evidence that nothing happened.
	StatusNotSupplied JournalStatus = "not-supplied"
	// StatusMissing means a path was named and no file was there. The journal
	// was never written, or it is somewhere else.
	StatusMissing JournalStatus = "missing"
	// StatusRead means the file was read. Records says how many records were
	// understood; Detail says why reading stopped when it did not reach the end.
	StatusRead JournalStatus = "read"
)

// Journal is the answer one journal gave.
type Journal struct {
	Source  Source        `json:"source"`
	Path    string        `json:"path,omitempty"`
	Status  JournalStatus `json:"status"`
	Records int           `json:"records"`
	// Detail carries the journal reader's own message when the file could not
	// be read to the end. The reader names the physical line it stopped at;
	// this package does not recompute it, because the reader skips blank lines
	// and a recomputed number would disagree with the message beside it.
	Detail string `json:"detail,omitempty"`
	// ReadThrough is the position of the last record this journal contributed:
	// the physical line for JSON Lines journals, the array index for the
	// operation log. It is 0 when no record was read.
	//
	// The range a caller can rely on is "positions 1..ReadThrough"; anything
	// after that is not in this timeline. Detail names the exact line the reader
	// stopped at when that differs from ReadThrough + 1 (blank lines are skipped).
	// This exists so a caller does not have to parse the gap sentence to learn
	// where the read ended (#8157, the Owner's decision that a partial read shows
	// the range it read and the range it did not).
	ReadThrough int `json:"readThrough,omitempty"`
}

// Ordering says what the event order means. It is written into the output so a
// reader does not have to know this package's rules to read the order correctly.
type Ordering struct {
	// Within is the rule that orders events from the same journal.
	Within string `json:"within"`
	// Across is the rule for events from different journals.
	Across string `json:"across"`
	// Why names the fact that makes the cross-journal order unknown.
	Why string `json:"why"`
}

// Timeline is the merged view of the journals that were read.
type Timeline struct {
	Ordering Ordering  `json:"ordering"`
	Journals []Journal `json:"journals"`
	Events   []Event   `json:"events"`
	// Gaps names, in one sentence each, every journal that could not be read
	// completely. An empty Gaps does not mean the operations went well; it
	// means every journal that was asked for was read.
	Gaps []string `json:"gaps,omitempty"`
	// Coverage states how much of the journals the read actually covered, in the
	// vocabulary `internal/semantic` already uses for "how much was observed"
	// (complete / partial / unestablished), so a caller never has to invent a
	// second word for the same fact (#8157: one fact in one place).
	//
	//   complete        every journal the caller named was read to the end
	//   partial         some were read, and the rest were not
	//   unestablished   nothing was read at all (or could not be attempted)
	//
	// A partial read is never called complete, whatever the journals say.
	Coverage semantic.Coverage `json:"coverage"`
}

// Paths names where each journal is. An empty string means the caller did not
// name that journal, which is reported as StatusNotSupplied.
type Paths struct {
	RunLog        string
	EffectJournal string
	AccessJournal string
	IssueLog      string
	OperationLog  string
}

// Read reads every journal the caller named and merges them.
//
// A journal that could not be read to the end is reported in Journals and Gaps
// and does not stop the other journals from being read: a damaged effect journal
// is not a reason to hide what the run log recorded. The returned error is
// therefore only for a failure that leaves no useful answer at all.
func Read(paths Paths) (Timeline, error) {
	timeline := Timeline{
		Ordering: Ordering{
			Within: "line order inside one journal",
			Across: "unknown",
			Why:    "no journal in this set records when a decision was made, so the order between two journals is not established by these files",
		},
		Journals: []Journal{},
		Events:   []Event{},
	}
	for _, source := range Sources {
		journal, events, err := readOne(source, pathFor(paths, source))
		if err != nil {
			return Timeline{}, err
		}
		timeline.Journals = append(timeline.Journals, journal)
		timeline.Events = append(timeline.Events, events...)
		switch {
		case journal.Status == StatusMissing:
			timeline.Gaps = append(timeline.Gaps, fmt.Sprintf(
				"%s: %s was named but no file was there, so nothing is known about it", source, journal.Path))
		case journal.Status == StatusRead && journal.Detail != "":
			timeline.Gaps = append(timeline.Gaps, fmt.Sprintf(
				"%s: %s was read only up to %d records, so anything after that is not in this timeline",
				source, journal.Path, journal.Records))
		}
	}
	timeline.Coverage = coverageOf(timeline.Journals)
	return timeline, nil
}

// coverageOf states how much of the journals the read actually covered, in the
// vocabulary internal/semantic already uses (the Owner decided not to add a
// second word for the same fact, #8157):
//
//	complete        every named journal was read to the end
//	partial         some were read, and the rest were not
//	unestablished   nothing was read at all (or could not be attempted)
//
// A journal that was not supplied (no path named) is not a gap: the caller did
// not ask for it, so it does not count as unread. It does keep the read from
// being "complete" in the sense of "everything that exists", which is why a
// read of only some journals is reported through the journals themselves.
func coverageOf(journals []Journal) semantic.Coverage {
	read := 0
	gapped := 0
	for _, journal := range journals {
		switch journal.Status {
		case StatusRead:
			read++
			if journal.Detail != "" {
				gapped++
			}
		case StatusMissing:
			gapped++
		}
	}
	switch {
	case gapped == 0 && read > 0:
		return semantic.CoverageComplete
	case read == 0:
		return semantic.CoverageUnestablished
	default:
		return semantic.CoveragePartial
	}
}

func pathFor(paths Paths, source Source) string {
	switch source {
	case SourceRunLog:
		return paths.RunLog
	case SourceEffectJournal:
		return paths.EffectJournal
	case SourceAccessJournal:
		return paths.AccessJournal
	case SourceIssueLog:
		return paths.IssueLog
	case SourceOperationLog:
		return paths.OperationLog
	default:
		return ""
	}
}

// readOne reads one journal. The typed decoding is per journal because the
// identifiers each record carries differ; the bytes are read through the shared
// JSON Lines reader, so the owner-only mode, the missing-file rule, and the
// damaged-line rule are the same rules the journals were written under.
func readOne(source Source, path string) (Journal, []Event, error) {
	journal := Journal{Source: source, Path: path, Status: StatusNotSupplied}
	if path == "" {
		return journal, nil, nil
	}
	if _, err := os.Stat(path); err != nil {
		if os.IsNotExist(err) {
			journal.Status = StatusMissing
			return journal, nil, nil
		}
		return Journal{}, nil, fmt.Errorf("stat %s %s: %w", source, path, err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return Journal{}, nil, fmt.Errorf("read %s %s: %w", source, path, err)
	}
	journal.Status = StatusRead
	if source == SourceOperationLog {
		// The operation log is one JSON array, not JSON Lines. Everything else
		// about the answer is the same, so only the decode differs.
		lines, readErr := decodeOperationLog(raw)
		if readErr != nil {
			journal.Detail = readErr.Error()
		}
		journal.Records = len(lines)
		events := make([]Event, 0, len(lines))
		for _, line := range lines {
			events = append(events, Event{
				Source:       source,
				Line:         line.line,
				Correlations: line.correlations,
				Raw:          append(json.RawMessage(nil), line.raw...),
			})
			if line.line > journal.ReadThrough {
				journal.ReadThrough = line.line
			}
		}
		return journal, events, nil
	}
	lines, readErr := decode(source, raw)
	if readErr != nil {
		journal.Detail = readErr.Error()
	}
	journal.Records = len(lines)
	events := make([]Event, 0, len(lines))
	for _, line := range lines {
		events = append(events, Event{
			Source:       source,
			Line:         line.line,
			Correlations: line.correlations,
			Raw:          append(json.RawMessage(nil), line.raw...),
		})
		if line.line > journal.ReadThrough {
			journal.ReadThrough = line.line
		}
	}
	return journal, events, nil
}

// decoded is one journal line: the physical line it came from, the identifiers
// this package reads from it, and the bytes as written.
type decoded struct {
	line         int
	correlations []Correlation
	raw          json.RawMessage
}

// decodeOperationLog reads the reference operation log. Unlike the four journals
// it is one JSON array of records, so it is read as an array and numbered by
// position. A record's position is not a physical line, and the Line field says
// so by being the entry index; a caller that opened the file would not find a
// record on that line. That is why the operation log's events are numbered from
// 1 in file order and the report names the source rather than implying a line.
func decodeOperationLog(raw []byte) ([]decoded, error) {
	var records []command.OperationRecord
	if err := json.Unmarshal(raw, &records); err != nil {
		return nil, fmt.Errorf("operation-log: %w", err)
	}
	out := make([]decoded, 0, len(records))
	for index, record := range records {
		encoded, err := json.Marshal(record)
		if err != nil {
			return out, fmt.Errorf("operation-log entry %d: %w", index+1, err)
		}
		out = append(out, decoded{
			line:         index + 1,
			correlations: operationCorrelations(record),
			raw:          encoded,
		})
	}
	return out, nil
}

// operationCorrelations reads the identifiers one operation record carries. The
// capability and the application are both named, because a reader looking for
// "what happened to this application" and a reader looking for "who called this
// capability" start from different identifiers.
func operationCorrelations(record command.OperationRecord) []Correlation {
	return correlations(
		Correlation{CorrelationCapability, string(record.Request.Capability)},
		Correlation{CorrelationApplication, string(record.Request.Application)},
		Correlation{CorrelationPattern, string(record.Request.Pattern)},
	)
}

// decode reads one journal's lines. Each journal is decoded into its own record
// type so a field is read where it is declared, instead of by matching a key// name across journals that happen to share it.
func decode(source Source, raw []byte) ([]decoded, error) {
	switch source {
	case SourceRunLog:
		return decodeLines(raw, source, func(record runlog.Record) []Correlation {
			return correlations(
				Correlation{CorrelationRunKey, record.RunKey},
				Correlation{CorrelationPlan, record.PlanID},
			)
		})
	case SourceEffectJournal:
		return decodeLines(raw, source, func(record effectlog.Record) []Correlation {
			return correlations(
				Correlation{CorrelationCapability, record.Capability},
				Correlation{CorrelationRule, record.RuleID},
			)
		})
	case SourceAccessJournal:
		return decodeLines(raw, source, func(record access.Record) []Correlation {
			return correlations(Correlation{CorrelationCapability, record.Capability})
		})
	case SourceIssueLog:
		return decodeLines(raw, source, func(record access.Issued) []Correlation {
			return correlations(
				Correlation{CorrelationRunKey, record.RunKey},
				Correlation{CorrelationCapability, record.Capability},
			)
		})
	default:
		return nil, fmt.Errorf("unknown journal source %q", source)
	}
}

// decodeLines applies the shared line rules to one journal and attaches the
// identifiers each record declares. A line whose JSON is valid but whose shape
// is not the journal's record is a damaged line: it is reported the same way a
// broken line is, because a record this package cannot read is not a record it
// may skip.
//
// The physical line comes from the shared reader rather than being recounted
// here: the reader skips blank lines and strips a trailing carriage return from a
// CRLF line, and a recount gets both wrong.
func decodeLines[T any](raw []byte, source Source, correlationsOf func(T) []Correlation) ([]decoded, error) {
	var out []decoded
	numbered, err := jsonl.ReadBytesNumbered(raw, string(source), func(line []byte) (json.RawMessage, error) {
		var record T
		if unmarshalErr := json.Unmarshal(line, &record); unmarshalErr != nil {
			return nil, unmarshalErr
		}
		out = append(out, decoded{
			correlations: correlationsOf(record),
			raw:          append(json.RawMessage(nil), line...),
		})
		return line, nil
	})
	// The physical line is copied from the reader's own numbering, aligned by
	// position: the reader returns the records before a damaged line, in order,
	// which is exactly the prefix this function appended.
	for index := range out {
		if index < len(numbered) {
			out[index].line = numbered[index].Line
		}
	}
	return out, err
}

// correlations drops the identifiers the record does not carry, so a search by
// an empty value cannot match every event.
func correlations(values ...Correlation) []Correlation {
	var out []Correlation
	for _, value := range values {
		if value.Value == "" {
			continue
		}
		out = append(out, value)
	}
	return out
}

// Journal returns one journal's answer.
func (t Timeline) Journal(source Source) (Journal, bool) {
	for _, journal := range t.Journals {
		if journal.Source == source {
			return journal, true
		}
	}
	return Journal{}, false
}

// Find returns the events that carry this identifier, in timeline order. An
// identifier that appears in no event returns nothing, which is not the same as
// an identifier that was never looked for: Gaps says which journals could not be
// read, so a reader can tell "this did not happen" from "this was not read".
func (t Timeline) Find(kind CorrelationKind, value string) []Event {
	var out []Event
	for _, event := range t.Events {
		for _, correlation := range event.Correlations {
			if correlation.Kind == kind && correlation.Value == value {
				out = append(out, event)
				break
			}
		}
	}
	return out
}

// Identifiers returns every identifier the timeline can be searched by, sorted
// so two reads of the same journals answer in the same order.
func (t Timeline) Identifiers() []Correlation {
	seen := map[Correlation]bool{}
	out := []Correlation{}
	for _, event := range t.Events {
		for _, correlation := range event.Correlations {
			if seen[correlation] {
				continue
			}
			seen[correlation] = true
			out = append(out, correlation)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Kind != out[j].Kind {
			return out[i].Kind < out[j].Kind
		}
		return out[i].Value < out[j].Value
	})
	return out
}
