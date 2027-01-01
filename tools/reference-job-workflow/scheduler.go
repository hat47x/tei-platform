package jobflow

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"time"
)

// TickSchemaVersion is the tick report's envelope version.
const TickSchemaVersion = "tei.reference.job-workflow.tick/v0"

// TickOptions is one scheduler tick. The scheduler is not a resident service:
// an operator (cron, a task scheduler, a supervisor) calls `tick` and reads the
// occurrences it decided were due.
type TickOptions struct {
	SpecPath    string
	BaseDir     string
	JournalPath string
	RunDirRoot  string
	StateDir    string
	TeiBinary   string
	Now         func() time.Time
	StaleAfter  time.Duration
	MaxCatchUp  int
	DryRun      bool
}

// Occurrence is one scheduled run the clock says is due.
type Occurrence struct {
	DueAt        time.Time `json:"dueAt"`
	BusinessDate string    `json:"businessDate,omitempty"`
	RunKey       string    `json:"runKey"`
}

// TickRun is what the tick did with one occurrence. "ran", "skipped" and
// "failed" are different facts, not one boolean.
type TickRun struct {
	Occurrence
	Outcome string `json:"outcome"`
	Attempt int    `json:"attempt,omitempty"`
	Verdict string `json:"verdict,omitempty"`
	Note    string `json:"note,omitempty"`
}

// TickReport is the scheduler's answer for one tick.
type TickReport struct {
	SchemaVersion   string          `json:"schemaVersion"`
	Mode            string          `json:"mode"`
	OK              bool            `json:"ok"`
	JobID           string          `json:"jobId"`
	Now             time.Time       `json:"now"`
	Schedule        ScheduleSummary `json:"schedule"`
	Due             []Occurrence    `json:"due"`
	Runs            []TickRun       `json:"runs"`
	NextDue         *time.Time      `json:"nextDue,omitempty"`
	LockHeld        bool            `json:"lockHeld,omitempty"`
	LockStale       bool            `json:"lockStale,omitempty"`
	Unchecked       []string        `json:"unchecked,omitempty"`
	AuthorityLimits []string        `json:"authorityLimits"`
	Error           *Failure        `json:"error,omitempty"`
}

type scheduleState struct {
	SchemaVersion string    `json:"schemaVersion"`
	SpecID        string    `json:"specId"`
	LastDue       time.Time `json:"lastDue"`
	LastRunKey    string    `json:"lastRunKey,omitempty"`
	UpdatedAt     time.Time `json:"updatedAt"`
}

const scheduleStateSchemaVersion = "tei.reference.job-workflow.schedule-state/v0"

// Tick decides which occurrences are due and runs them. A tick never invents
// an occurrence that the schedule did not declare, and a missed occurrence is
// reported as skipped rather than silently dropped.
func Tick(ctx context.Context, options TickOptions) (TickReport, error) {
	spec, _, specPath, err := loadFrom(Options{SpecPath: options.SpecPath, BaseDir: options.BaseDir})
	if err != nil {
		return TickReport{
			SchemaVersion: TickSchemaVersion, Mode: "tick", Error: failureFrom(err),
			AuthorityLimits: authorityLimits,
		}, err
	}
	now := time.Now()
	if options.Now != nil {
		now = options.Now()
	}
	report := TickReport{
		SchemaVersion:   TickSchemaVersion,
		Mode:            "tick",
		JobID:           spec.ID,
		Now:             now,
		AuthorityLimits: authorityLimits,
	}
	if spec.Schedule == nil {
		err := refused("SCHEDULE_NOT_DECLARED", "job %q declares no schedule; tick refuses instead of inventing one", spec.ID)
		report.Error = &Failure{Code: "SCHEDULE_NOT_DECLARED", Message: err.Error()}
		return report, err
	}
	if spec.Schedule.Kind == ScheduleManual {
		err := refused("SCHEDULE_MANUAL", "job %q is manual; tick does not run manual jobs", spec.ID)
		report.Error = &Failure{Code: "SCHEDULE_MANUAL", Message: err.Error()}
		return report, err
	}
	report.Schedule = ScheduleSummary{
		Kind: spec.Schedule.Kind, Every: spec.Schedule.Every, At: spec.Schedule.At, Cron: spec.Schedule.Cron,
		TimeZone: spec.Schedule.TimeZone, CatchUp: spec.Schedule.CatchUp, Overlap: spec.Schedule.Overlap,
	}
	stateDir := options.StateDir
	if stateDir == "" {
		stateDir = filepath.Join(baseDirOf(Options{SpecPath: options.SpecPath, BaseDir: options.BaseDir}, specPath), ".jobflow-state")
	}
	statePath := filepath.Join(stateDir, "schedule-state.json")
	state, err := readScheduleState(statePath)
	if err != nil {
		report.Error = &Failure{Code: "SCHEDULE_STATE_UNREADABLE", Message: err.Error()}
		return report, err
	}
	if state != nil && state.SpecID != spec.ID {
		report.Unchecked = append(report.Unchecked, "schedule-state-was-written-by-another-job")
	}
	occurrences, next, err := dueOccurrences(spec, state, now, options.MaxCatchUp)
	if err != nil {
		report.Error = &Failure{Code: "SCHEDULE_INVALID", Message: err.Error()}
		return report, err
	}
	report.Due = occurrences
	if next != nil {
		report.NextDue = next
	}
	if len(occurrences) == 0 {
		report.OK = true
		return report, nil
	}
	if options.DryRun {
		report.OK = true
		for _, occurrence := range occurrences {
			report.Runs = append(report.Runs, TickRun{Occurrence: occurrence, Outcome: "would-run"})
		}
		return report, nil
	}

	overlapForbidden := spec.Schedule.Overlap != "allow"
	var lock RunLock
	if overlapForbidden {
		held := false
		stale := false
		lock, held, stale, err = AcquireLock(stateDir, "tick:"+spec.ID, options.StaleAfter)
		report.LockHeld = held
		report.LockStale = stale
		if err != nil {
			report.Error = &Failure{Code: "LOCK_FAILED", Message: err.Error()}
			return report, err
		}
		if held {
			// An overlapping tick is a skipped occurrence, not a failure: the
			// other process may be doing exactly this work.
			report.OK = true
			for _, occurrence := range occurrences {
				report.Runs = append(report.Runs, TickRun{Occurrence: occurrence, Outcome: "skipped",
					Note: "another tick holds the schedule lock"})
			}
			report.Unchecked = append(report.Unchecked, "overlap-detected-and-not-run")
			return report, nil
		}
		defer lock.Release()
	}

	journal := OpenJournal(options.JournalPath)
	failedOccurrence := false
	skippedOccurrence := false
	for _, occurrence := range occurrences {
		runOptions := Options{
			SpecPath: options.SpecPath, BaseDir: options.BaseDir,
			JournalPath: options.JournalPath, RunDirRoot: options.RunDirRoot,
			TeiBinary: options.TeiBinary, Resume: false,
			Now: func() time.Time { return now },
		}
		if occurrence.BusinessDate != "" {
			runOptions.BusinessDate = occurrence.BusinessDate
		}
		// If this occurrence already has a record, continue it instead of
		// starting a new attempt. A failed attempt stays recorded, so the next
		// tick resumes it rather than reporting the run key as already used.
		if _, exists, err := journal.LastForRunKey(occurrence.RunKey); err == nil && exists {
			runOptions.Resume = true
		}
		runReport, runErr := Run(ctx, runOptions)
		entry := TickRun{Occurrence: occurrence}
		if runErr != nil {
			var typed *TypedError
			if errors.As(runErr, &typed) && (typed.Code == "RUN_COMPLETED" || typed.Code == "RUN_KEY_ALREADY_RECORDED") {
				entry.Outcome = "skipped"
				skippedOccurrence = true
				entry.Note = "the run key already has a recorded attempt: " + typed.Message
			} else {
				entry.Outcome = "failed"
				entry.Note = runErr.Error()
				failedOccurrence = true
			}
		} else {
			entry.Outcome = "ran"
			entry.Attempt = runReport.Attempt
			entry.Verdict = runReport.Verdict
			if runReport.Verdict != VerdictComplete {
				failedOccurrence = true
			}
		}
		report.Runs = append(report.Runs, entry)
	}
	// Advance the schedule state only when every occurrence completed or was
	// already recorded. A failed occurrence is left un-advanced so the next
	// tick continues it; silently advancing would drop it.
	if len(occurrences) > 0 && !failedOccurrence {
		last := occurrences[len(occurrences)-1]
		nextState := scheduleState{
			SchemaVersion: scheduleStateSchemaVersion,
			SpecID:        spec.ID,
			LastDue:       last.DueAt,
			LastRunKey:    last.RunKey,
			UpdatedAt:     now,
		}
		if err := writeScheduleState(statePath, nextState); err != nil {
			report.Error = &Failure{Code: "SCHEDULE_STATE_WRITE_FAILED", Message: err.Error()}
			return report, err
		}
	}
	if failedOccurrence {
		d := occurrences[0].DueAt
		report.NextDue = &d
	}
	// A recorded key may advance the schedule without proving a new completion.
	report.OK = !failedOccurrence && !skippedOccurrence && report.Error == nil
	return report, nil
}

func readScheduleState(path string) (*scheduleState, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("read the schedule state: %w", err)
	}
	var state scheduleState
	if err := json.Unmarshal(raw, &state); err != nil {
		return nil, fmt.Errorf("decode the schedule state: %w", err)
	}
	if state.SchemaVersion != scheduleStateSchemaVersion {
		return nil, fmt.Errorf("schedule state schemaVersion %q is not understood", state.SchemaVersion)
	}
	return &state, nil
}

func writeScheduleState(path string, state scheduleState) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("create the schedule state directory: %w", err)
	}
	encoded, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return err
	}
	encoded = append(encoded, '\n')
	temp := path + ".tmp"
	if err := os.WriteFile(temp, encoded, 0o644); err != nil {
		return fmt.Errorf("write the schedule state: %w", err)
	}
	if err := os.Rename(temp, path); err != nil {
		return fmt.Errorf("replace the schedule state: %w", err)
	}
	return nil
}

// dueOccurrences computes the occurrences the schedule declares between the
// state's last occurrence and now. With no state, it returns the latest
// occurrence only, so the first tick does not replay a schedule's whole history.
func dueOccurrences(spec Spec, state *scheduleState, now time.Time, maxCatchUp int) ([]Occurrence, *time.Time, error) {
	if maxCatchUp <= 0 || maxCatchUp > 1000 {
		maxCatchUp = 100
	}
	switch spec.Schedule.Kind {
	case ScheduleInterval:
		every, err := time.ParseDuration(spec.Schedule.Every)
		if err != nil {
			return nil, nil, err
		}
		location, err := time.LoadLocation(spec.Schedule.TimeZone)
		if err != nil {
			return nil, nil, err
		}
		var due []Occurrence
		if state == nil || state.LastDue.IsZero() {
			// The first tick runs now and does not replay whatever the
			// schedule would have produced before it existed.
			due = append(due, intervalOccurrence(spec, now, location))
			return due, timePointer(now.Add(every)), nil
		}
		next := state.LastDue.Add(every)
		for !next.After(now) && len(due) < maxCatchUp {
			due = append(due, intervalOccurrence(spec, next, location))
			next = next.Add(every)
		}
		if !spec.Schedule.CatchUp && len(due) > 1 {
			due = due[len(due)-1:]
		}
		var nextDue time.Time
		if len(due) > 0 {
			nextDue = due[len(due)-1].DueAt.Add(every)
		} else {
			nextDue = state.LastDue.Add(every)
		}
		return due, &nextDue, nil
	case ScheduleDaily:
		location, err := time.LoadLocation(spec.Schedule.TimeZone)
		if err != nil {
			return nil, nil, err
		}
		hour, minute, err := parseClock(spec.Schedule.At)
		if err != nil {
			return nil, nil, err
		}
		latest := latestDaily(now, location, hour, minute)
		if state == nil || state.LastDue.IsZero() {
			next := dailyAt(latest.In(location).AddDate(0, 0, 1), hour, minute, location)
			return []Occurrence{dailyOccurrence(spec, latest, location)}, &next, nil
		}
		lastLocal := state.LastDue.In(location)
		var due []Occurrence
		cursor := lastLocal.AddDate(0, 0, 1)
		for !cursor.After(latest) && len(due) < maxCatchUp {
			at := dailyAt(time.Date(cursor.Year(), cursor.Month(), cursor.Day(), 0, 0, 0, 0, location), hour, minute, location)
			if !at.Before(lastLocal) && !at.After(now) {
				due = append(due, dailyOccurrence(spec, at, location))
			}
			cursor = cursor.AddDate(0, 0, 1)
		}
		if !spec.Schedule.CatchUp && len(due) > 1 {
			due = due[len(due)-1:]
		}
		var next time.Time
		if len(due) > 0 {
			last := due[len(due)-1].DueAt.In(location)
			next = dailyAt(last.AddDate(0, 0, 1), hour, minute, location)
		} else {
			next = dailyAt(latest.In(location).AddDate(0, 0, 1), hour, minute, location)
		}
		return due, &next, nil
	case ScheduleCron:
		location, err := time.LoadLocation(spec.Schedule.TimeZone)
		if err != nil {
			return nil, nil, err
		}
		expression, err := parseCron(spec.Schedule.Cron)
		if err != nil {
			return nil, nil, err
		}
		var due []Occurrence
		first := now.Truncate(time.Minute)
		if state != nil && !state.LastDue.IsZero() {
			first = state.LastDue.Add(time.Minute).Truncate(time.Minute)
		}
		cursor := first
		scanned := 0
		for !cursor.After(now) && len(due) < maxCatchUp && scanned < 525600 {
			if expression.matches(cursor.In(location)) {
				due = append(due, cronOccurrence(spec, cursor, location))
			}
			cursor = cursor.Add(time.Minute)
			scanned++
		}
		if !spec.Schedule.CatchUp && len(due) > 1 {
			due = due[len(due)-1:]
		}
		base := now
		if len(due) > 0 {
			base = due[len(due)-1].DueAt
		}
		next, err := expression.nextAtOrAfter(base.Add(time.Minute))
		if err != nil {
			return nil, nil, err
		}
		return due, &next, nil
	default:
		return nil, nil, fmt.Errorf("schedule kind %q is not tickable", spec.Schedule.Kind)
	}
}

func intervalOccurrence(spec Spec, dueAt time.Time, location *time.Location) Occurrence {
	occurrence := Occurrence{DueAt: dueAt}
	if normalizedRunKeySource(spec) == RunKeyFixed {
		occurrence.RunKey = spec.RunKey.Value
		return occurrence
	}
	occurrence.BusinessDate = dueAt.In(location).Format("2006-01-02")
	occurrence.RunKey = occurrence.BusinessDate
	return occurrence
}

func cronOccurrence(spec Spec, dueAt time.Time, location *time.Location) Occurrence {
	occurrence := Occurrence{DueAt: dueAt}
	if normalizedRunKeySource(spec) == RunKeyFixed {
		occurrence.RunKey = spec.RunKey.Value
		return occurrence
	}
	occurrence.BusinessDate = dueAt.In(location).Format("2006-01-02")
	occurrence.RunKey = occurrence.BusinessDate
	return occurrence
}

func dailyOccurrence(spec Spec, dueAt time.Time, location *time.Location) Occurrence {
	occurrence := Occurrence{DueAt: dueAt}
	if normalizedRunKeySource(spec) == RunKeyFixed {
		occurrence.RunKey = spec.RunKey.Value
		return occurrence
	}
	occurrence.BusinessDate = dueAt.In(location).Format("2006-01-02")
	occurrence.RunKey = occurrence.BusinessDate
	return occurrence
}

func latestDaily(now time.Time, location *time.Location, hour, minute int) time.Time {
	nowLocal := now.In(location)
	at := dailyAt(time.Date(nowLocal.Year(), nowLocal.Month(), nowLocal.Day(), 0, 0, 0, 0, location), hour, minute, location)
	if at.After(nowLocal) {
		at = dailyAt(at.In(location).AddDate(0, 0, -1), hour, minute, location)
	}
	return at
}

// dailyAt builds the declared wall-clock time. A spring-forward gap has no
// 02:30; time.Date normalises backwards to 01:30, so the clock would disagree
// with the declared "at". The first valid instant after the gap is used.
func dailyAt(day time.Time, hour, minute int, location *time.Location) time.Time {
	year, month, number := day.In(location).Date()
	at := time.Date(year, month, number, hour, minute, 0, 0, location)
	for offset := 0; offset < 4 && at.Hour() != hour; offset++ {
		at = at.Add(time.Hour)
	}
	return at
}

func parseClock(value string) (int, int, error) {
	parsed, err := time.Parse("15:04", value)
	if err != nil {
		return 0, 0, fmt.Errorf("schedule.at %q is not HH:MM", value)
	}
	return parsed.Hour(), parsed.Minute(), nil
}

func timePointer(value time.Time) *time.Time { return &value }

// OccurrenceDates is a helper for tests and operators: it lists the local
// dates an interval schedule covers between two instants.
func OccurrenceDates(from, to time.Time, every time.Duration) []string {
	var dates []string
	for cursor := from; !cursor.After(to); cursor = cursor.Add(every) {
		dates = append(dates, cursor.Format("2006-01-02"))
		if len(dates) > 10000 {
			break
		}
	}
	sort.Strings(dates)
	return dates
}
