package jobflow

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"time"
)

// JournalSchemaVersion is the version of the run journal. It is separate from
// the definition version: a reader of the journal must be able to refuse a
// record it does not understand.
const JournalSchemaVersion = "tei.reference.job-workflow.journal/v0"

// Step statuses. "unknown" is kept apart from "failed": an attempt whose
// effect may have landed must not be retried as if it never ran.
const (
	StepRunning   = "running"
	StepSucceeded = "succeeded"
	StepFailed    = "failed"
	StepSkipped   = "skipped"
	StepBlocked   = "blocked"
	StepUnknown   = "unknown"
	// StepDelegated means the step was handed to an external execution
	// environment and the admission was observed. It is not "succeeded":
	// acceptance does not tell whether the work ran or what it produced.
	StepDelegated  = "delegated"
	StepNotReached = "not-reached"
)

// Run verdicts.
const (
	VerdictComplete = "complete"
	VerdictFailed   = "failed"
	VerdictPartial  = "partial"
	VerdictRefused  = "refused"
	VerdictRunning  = "running"
)

// OutputRecord is one file a step produced, as observed after the step.
// The digest is measured from the file, not copied from the step's own claim.
type OutputRecord struct {
	Name   string `json:"name"`
	Path   string `json:"path"`
	Digest string `json:"digest,omitempty"`
	Bytes  int64  `json:"bytes,omitempty"`
	// Error names why the output could not be observed. It is set instead of
	// Digest when the file is missing or unreadable.
	Error string `json:"error,omitempty"`
}

// StepRecord is the outcome of one step in one attempt.
type StepRecord struct {
	ID         string         `json:"id"`
	Kind       string         `json:"kind"`
	Status     string         `json:"status"`
	StartedAt  time.Time      `json:"startedAt,omitempty"`
	FinishedAt time.Time      `json:"finishedAt,omitempty"`
	DurationMS int64          `json:"durationMs,omitempty"`
	Detail     string         `json:"detail,omitempty"`
	ExitCode   *int           `json:"exitCode,omitempty"`
	Outputs    []OutputRecord `json:"outputs,omitempty"`
	// Diagnostics are the named observations a step returned (for example the
	// ETL slice's unchecked list). They are carried rather than summarised, so
	// the reason stays readable.
	Diagnostics []string `json:"diagnostics,omitempty"`
	// EffectState records whether the step's external effect is known to have
	// been applied. "unknown" blocks a resume until a lookup answers it.
	EffectState string `json:"effectState,omitempty"`
	// PublicationDir is the directory an ETL step published into, when the
	// step kind publishes. The verifier re-reads that directory instead of
	// trusting this run's own report.
	PublicationDir string `json:"publicationDir,omitempty"`
}

// RunRecord is one attempt of one run key. The journal is append-only: a
// resumed attempt appends a new record rather than rewriting the old one.
type RunRecord struct {
	SchemaVersion string         `json:"schemaVersion"`
	RunKey        string         `json:"runKey"`
	SpecID        string         `json:"specId"`
	SpecRevision  string         `json:"specRevision"`
	SpecDigest    string         `json:"specDigest"`
	BusinessDate  string         `json:"businessDate,omitempty"`
	RunDir        string         `json:"runDir,omitempty"`
	Attempt       int            `json:"attempt"`
	StartedAt     time.Time      `json:"startedAt"`
	FinishedAt    time.Time      `json:"finishedAt,omitempty"`
	Verdict       string         `json:"verdict"`
	Steps         []StepRecord   `json:"steps,omitempty"`
	Outputs       []OutputRecord `json:"outputs,omitempty"`
	Error         string         `json:"error,omitempty"`
	// ResumeOf names the journal record's attempt this attempt continued.
	ResumeOf int `json:"resumeOf,omitempty"`
}

// Journal is the append-only JSON-lines run history. It is the scheduler's and
// the verifier's only durable source: no separate database is introduced.
type Journal struct {
	Path string
}

// OpenJournal names the journal file. An empty path is refused when a record
// is appended, not here, so `design` can run without a journal.
func OpenJournal(path string) Journal { return Journal{Path: path} }

// Append writes one record and syncs it before returning. A record that is
// buffered in the process but not on disk cannot decide a later resume.
func (j Journal) Append(record RunRecord) error {
	if j.Path == "" {
		return fmt.Errorf("no journal path is configured")
	}
	if record.SchemaVersion != JournalSchemaVersion {
		return fmt.Errorf("record schemaVersion is %q, want %q", record.SchemaVersion, JournalSchemaVersion)
	}
	if record.RunKey == "" {
		return fmt.Errorf("record has no run key")
	}
	if err := os.MkdirAll(filepath.Dir(j.Path), 0o755); err != nil {
		return fmt.Errorf("create the journal directory: %w", err)
	}
	file, err := os.OpenFile(j.Path, os.O_CREATE|os.O_APPEND|os.O_RDWR, 0o644)
	if err != nil {
		return fmt.Errorf("open the journal: %w", err)
	}
	defer file.Close()
	encoded, err := json.Marshal(record)
	if err != nil {
		return fmt.Errorf("encode the journal record: %w", err)
	}
	separator, err := journalNeedsSeparator(file)
	if err != nil {
		return fmt.Errorf("check the journal before appending: %w", err)
	}
	if separator {
		encoded = append([]byte{'\n'}, encoded...)
	}
	if _, err := file.Write(append(encoded, '\n')); err != nil {
		return fmt.Errorf("append the journal record: %w", err)
	}
	if err := file.Sync(); err != nil {
		return fmt.Errorf("sync the journal record: %w", err)
	}
	return nil
}

// Normal appends need only the final byte. The journal reader may ignore
// a torn tail, but appending to it would turn it into a corrupt middle line.
// Never discard the tail or insert a newline after incomplete JSON.
func journalNeedsSeparator(file *os.File) (bool, error) {
	info, err := file.Stat()
	if err != nil || info.Size() == 0 {
		return false, err
	}
	var last [1]byte
	if _, err := file.ReadAt(last[:], info.Size()-1); err != nil {
		return false, err
	}
	if last[0] == '\n' {
		return false, nil
	}
	// Locate the last line with bounded scratch space. Read only that
	// line, not a second copy of the preceding journal.
	start := int64(0)
	var block [4096]byte
	for end := info.Size(); end > 0; {
		begin := end - int64(len(block))
		if begin < 0 {
			begin = 0
		}
		chunk := block[:end-begin]
		if _, err := file.ReadAt(chunk, begin); err != nil {
			return false, err
		}
		if index := bytes.LastIndexByte(chunk, '\n'); index >= 0 {
			start = begin + int64(index) + 1
			break
		}
		end = begin
	}
	raw, err := io.ReadAll(io.NewSectionReader(file, start, info.Size()-start))
	if err != nil {
		return false, err
	}
	// Records deliberately ignores blank lines. Preserve that same
	// behavior for a whitespace-only final line.
	line := bytes.TrimSpace(raw)
	if len(line) != 0 {
		var previous RunRecord
		if err := json.Unmarshal(line, &previous); err != nil {
			return false, fmt.Errorf("incomplete journal tail; cannot append without corrupting history: %w", err)
		}
		if previous.SchemaVersion != JournalSchemaVersion || previous.RunKey == "" {
			return false, fmt.Errorf("invalid final journal record; cannot append")
		}
	}
	return true, nil
}

// Records reads every record. A malformed line is returned as an error rather
// than skipped: a resume decision over a partially readable history would be a
// guess about what completed.
func (j Journal) Records() ([]RunRecord, error) {
	if j.Path == "" {
		return nil, nil
	}
	raw, err := os.ReadFile(j.Path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("read the journal: %w", err)
	}
	endsWithNewline := len(raw) > 0 && raw[len(raw)-1] == '\n'
	lines := bytes.Split(raw, []byte{'\n'})
	var records []RunRecord
	for index, line := range lines {
		text := bytes.TrimSpace(line)
		if len(text) == 0 {
			continue
		}
		var record RunRecord
		if err := json.Unmarshal(text, &record); err != nil {
			// A process killed mid-append leaves a truncated final line. The
			// intact history before it is still readable; only the torn tail
			// is dropped. A malformed line that is not the torn tail is an
			// error, because skipping it would hide corruption.
			if index == len(lines)-1 && !endsWithNewline {
				continue
			}
			return nil, fmt.Errorf("journal line %d: %w", index+1, err)
		}
		if record.SchemaVersion != JournalSchemaVersion {
			return nil, fmt.Errorf("journal line %d: schemaVersion %q is not understood", index+1, record.SchemaVersion)
		}
		records = append(records, record)
	}
	return records, nil
}

// LastForRunKey returns the final record for a run key.
func (j Journal) LastForRunKey(runKey string) (RunRecord, bool, error) {
	records, err := j.Records()
	if err != nil {
		return RunRecord{}, false, err
	}
	for i := len(records) - 1; i >= 0; i-- {
		if records[i].RunKey == runKey {
			return records[i], true, nil
		}
	}
	return RunRecord{}, false, nil
}

// RunSummaries is what `status` reports: one row per run key, from its final
// record, ordered by the time the record finished.
type RunSummary struct {
	RunKey       string    `json:"runKey"`
	SpecID       string    `json:"specId"`
	SpecRevision string    `json:"specRevision"`
	Attempt      int       `json:"attempt"`
	Verdict      string    `json:"verdict"`
	StartedAt    time.Time `json:"startedAt"`
	FinishedAt   time.Time `json:"finishedAt,omitempty"`
	Steps        int       `json:"steps"`
	Succeeded    int       `json:"succeeded"`
	Failed       int       `json:"failed"`
	Unknown      int       `json:"unknown"`
	// PendingSteps names the steps an operator must resolve before the run can
	// continue: a running, unknown or delegated step may have applied its
	// effect without a receipt. A count alone cannot be looked up.
	PendingSteps []string `json:"pendingSteps,omitempty"`
}

// Summaries folds the journal to one row per run key.
func (j Journal) Summaries() ([]RunSummary, error) {
	records, err := j.Records()
	if err != nil {
		return nil, err
	}
	last := make(map[string]RunRecord, len(records))
	for _, record := range records {
		last[record.RunKey] = record
	}
	rows := make([]RunSummary, 0, len(last))
	for _, record := range last {
		row := RunSummary{
			RunKey:       record.RunKey,
			SpecID:       record.SpecID,
			SpecRevision: record.SpecRevision,
			Attempt:      record.Attempt,
			Verdict:      record.Verdict,
			StartedAt:    record.StartedAt,
			FinishedAt:   record.FinishedAt,
			Steps:        len(record.Steps),
		}
		for _, step := range record.Steps {
			switch step.Status {
			case StepSucceeded:
				row.Succeeded++
			case StepFailed:
				row.Failed++
			case StepUnknown:
				row.Unknown++
			}
			switch step.Status {
			case StepRunning, StepUnknown, StepDelegated:
				row.PendingSteps = append(row.PendingSteps, step.ID)
			}
		}
		rows = append(rows, row)
	}
	sort.Slice(rows, func(i, k int) bool {
		if rows[i].StartedAt.Equal(rows[k].StartedAt) {
			return rows[i].RunKey < rows[k].RunKey
		}
		return rows[i].StartedAt.Before(rows[k].StartedAt)
	})
	return rows, nil
}
