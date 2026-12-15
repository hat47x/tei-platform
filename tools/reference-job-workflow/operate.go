package jobflow

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// OperateSchemaVersion is the operations report's envelope version.
const OperateSchemaVersion = "tei.reference.job-workflow.operate/v0"

// OperateOptions names the history and schedule state an operator asks about.
type OperateOptions struct {
	SpecPath    string
	BaseDir     string
	JournalPath string
	StateDir    string
	Now         func() time.Time
	StaleAfter  time.Duration
}

// LockObservation is the schedule lock as it exists now. It is an observation,
// not a lease this process holds.
type LockObservation struct {
	Present   bool      `json:"present"`
	Stale     bool      `json:"stale,omitempty"`
	RunKey    string    `json:"runKey,omitempty"`
	PID       int       `json:"pid,omitempty"`
	Host      string    `json:"hostname,omitempty"`
	CreatedAt time.Time `json:"createdAt,omitempty"`
}

// OperateReport is the read-only operations answer: history per run key, the
// schedule lock, the last schedule state, and the occurrences the clock says
// are due right now.
type OperateReport struct {
	SchemaVersion   string          `json:"schemaVersion"`
	Mode            string          `json:"mode"`
	OK              bool            `json:"ok"`
	JobID           string          `json:"jobId"`
	Now             time.Time       `json:"now"`
	Runs            []RunSummary    `json:"runs"`
	Lock            LockObservation `json:"lock"`
	LastDue         *time.Time      `json:"lastDue,omitempty"`
	Due             []Occurrence    `json:"due,omitempty"`
	NextDue         *time.Time      `json:"nextDue,omitempty"`
	Unchecked       []string        `json:"unchecked,omitempty"`
	Problems        []string        `json:"problems,omitempty"`
	AuthorityLimits []string        `json:"authorityLimits"`
	Error           *Failure        `json:"error,omitempty"`
}

// Operate reads the run history, the schedule state and the lock. It runs
// nothing and writes nothing.
func Operate(options OperateOptions) (OperateReport, error) {
	now := time.Now()
	if options.Now != nil {
		now = options.Now()
	}
	report := OperateReport{
		SchemaVersion:   OperateSchemaVersion,
		Mode:            "operate",
		Now:             now,
		AuthorityLimits: authorityLimits,
	}
	if strings.TrimSpace(options.JournalPath) == "" {
		err := fmt.Errorf("a journal path is required")
		report.Error = &Failure{Code: "JOURNAL_REQUIRED", Message: err.Error()}
		return report, err
	}
	rows, err := OpenJournal(options.JournalPath).Summaries()
	if err != nil {
		report.Error = &Failure{Code: "JOURNAL_UNREADABLE", Message: err.Error()}
		return report, err
	}
	report.Runs = rows
	if options.SpecPath == "" {
		report.Unchecked = append(report.Unchecked, "no-definition-supplied-schedule-not-read")
		report.OK = true
		return report, nil
	}
	spec, _, specPath, err := loadFrom(Options{SpecPath: options.SpecPath, BaseDir: options.BaseDir})
	if err != nil {
		report.Error = failureFrom(err)
		return report, err
	}
	report.JobID = spec.ID
	if spec.Schedule == nil || spec.Schedule.Kind == ScheduleManual {
		report.Unchecked = append(report.Unchecked, "schedule-not-tickable")
		report.OK = true
		return report, nil
	}
	stateDir := options.StateDir
	if stateDir == "" {
		stateDir = filepath.Join(baseDirOf(Options{SpecPath: options.SpecPath, BaseDir: options.BaseDir}, specPath), ".jobflow-state")
	}
	if observed, observeErr := observeLock(stateDir, options.StaleAfter); observeErr != nil {
		report.Unchecked = append(report.Unchecked, "lock-unreadable")
		report.Problems = append(report.Problems, "the schedule lock could not be read")
	} else {
		report.Lock = observed
	}
	state, stateErr := readScheduleState(filepath.Join(stateDir, "schedule-state.json"))
	if stateErr != nil {
		report.Unchecked = append(report.Unchecked, "schedule-state-unreadable")
		report.Problems = append(report.Problems, "the schedule state could not be read")
	} else if state != nil {
		if state.SpecID == spec.ID {
			last := state.LastDue
			report.LastDue = &last
		} else {
			report.Unchecked = append(report.Unchecked, "schedule-state-belongs-to-another-job")
			report.Problems = append(report.Problems, "the schedule state belongs to another job")
		}
	}
	var statePointer *scheduleState
	if state != nil && state.SpecID == spec.ID {
		statePointer = state
	}
	occurrences, next, err := dueOccurrences(spec, statePointer, now, 0)
	if err != nil {
		report.Error = &Failure{Code: "SCHEDULE_INVALID", Message: err.Error()}
		return report, err
	}
	report.Due = occurrences
	report.NextDue = next
	report.OK = len(report.Problems) == 0
	return report, nil
}

func observeLock(stateDir string, staleAfter time.Duration) (LockObservation, error) {
	path := filepath.Join(stateDir, "jobflow.lock")
	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return LockObservation{}, nil
		}
		return LockObservation{}, err
	}
	var lock RunLock
	if err := json.Unmarshal(raw, &lock); err != nil {
		return LockObservation{}, fmt.Errorf("decode the lock: %w", err)
	}
	observation := LockObservation{
		Present: true, RunKey: lock.RunKey, PID: lock.PID, Host: lock.Host, CreatedAt: lock.CreatedAt,
	}
	if staleAfter > 0 && time.Since(lock.CreatedAt) > staleAfter {
		observation.Stale = true
	}
	return observation, nil
}
