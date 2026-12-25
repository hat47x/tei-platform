package jobflow

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"sync"
	"time"
)

// FanoutItemsSchemaVersion is the aggregate record's envelope version.
const FanoutItemsSchemaVersion = "tei.reference.job-workflow.fanout-items/v0"

// FanoutItemRecord is one item's observed outcome. The argv is the item's extra
// argument vector; the whole item object reached the program as
// JOBFLOW_ITEM_JSON.
type FanoutItemRecord struct {
	Index       int          `json:"index"`
	ExtraArgs   []string     `json:"extraArgs,omitempty"`
	Status      string       `json:"status"`
	Detail      string       `json:"detail,omitempty"`
	ExitCode    *int         `json:"exitCode,omitempty"`
	EffectState string       `json:"effectState,omitempty"`
	StartedAt   time.Time    `json:"startedAt"`
	FinishedAt  time.Time    `json:"finishedAt"`
	DurationMS  int64        `json:"durationMs"`
	Stdout      OutputRecord `json:"stdout"`
	Stderr      OutputRecord `json:"stderr"`
}

// FanoutItemsReport aggregates the items of one fan-out step. It is what the
// step carries as its one recorded observation; it is not a business result.
type FanoutItemsReport struct {
	SchemaVersion string             `json:"schemaVersion"`
	StepID        string             `json:"stepId"`
	Total         int                `json:"total"`
	Executed      int                `json:"executed"`
	Succeeded     int                `json:"succeeded"`
	Failed        int                `json:"failed"`
	Unknown       int                `json:"unknown"`
	NotRun        int                `json:"notRun"`
	Parallel      int                `json:"parallel"`
	Items         []FanoutItemRecord `json:"items"`
}

type fanoutItemResult struct {
	record FanoutItemRecord
}

// executeFanoutStep runs the step's command once per item in the declared item
// file. Items run in bounded chunks inside this step; a chunk's siblings are
// awaited before later chunks stop, matching the runner's level policy.
func (e *runExecution) executeFanoutStep(ctx context.Context, step Step) stepOutcome {
	outcome := stepOutcome{status: StepFailed, effectState: "not-applied"}
	expand := func(value string) string {
		return e.spec.Expand(value, e.runKey, e.runDir, e.baseDir, step.ID, e.attempt, e.specDigest, e.businessDate)
	}
	program := expand(step.Program)
	if program == "" {
		return outcome.failed("fanout: no program is named")
	}
	itemsPath, err := e.spec.ResolvePath(expand(step.ItemsFile), e.baseDir)
	if err != nil {
		return outcome.failed("fanout: resolve itemsFile: " + err.Error())
	}
	rawItems, err := os.ReadFile(itemsPath)
	if err != nil {
		return outcome.failed(fmt.Sprintf("fanout: read itemsFile %q: %v", itemsPath, err))
	}
	var items []json.RawMessage
	if err := json.Unmarshal(rawItems, &items); err != nil {
		return outcome.failed(fmt.Sprintf("fanout: decode itemsFile %q: %v", itemsPath, err))
	}
	if len(items) == 0 || len(items) > 100 {
		return outcome.failed(fmt.Sprintf("fanout: itemsFile has %d items; want 1..100", len(items)))
	}
	parallel := step.ItemsParallel
	if parallel == 0 {
		parallel = e.spec.Limits.MaxParallel
		if parallel < 1 {
			parallel = 1
		}
	}
	if parallel > 32 {
		parallel = 32
	}
	if parallel > len(items) {
		parallel = len(items)
	}
	stepDir := filepath.Join(e.runDir, "steps", step.ID)
	if err := os.MkdirAll(stepDir, 0o755); err != nil {
		return outcome.failed("fanout: create the step directory: " + err.Error())
	}
	report := FanoutItemsReport{
		SchemaVersion: FanoutItemsSchemaVersion,
		StepID:        step.ID,
		Total:         len(items),
		Parallel:      parallel,
	}
	stopped := false
	for start := 0; start < len(items); start += parallel {
		if ctx.Err() != nil {
			report.NotRun += len(items) - start
			break
		}
		end := start + parallel
		if end > len(items) {
			end = len(items)
		}
		chunk := items[start:end]
		results := make(chan fanoutItemResult, len(chunk))
		var workers sync.WaitGroup
		for offset, rawItem := range chunk {
			index := start + offset
			// Sibling workers only read the definition and this execution's
			// immutable fields, so they do not need a lock.
			workers.Add(1)
			go func(index int, rawItem json.RawMessage) {
				defer workers.Done()
				results <- fanoutItemResult{record: e.runFanoutItem(ctx, step, expand, program, index, rawItem, filepath.Join(stepDir, "items", fmt.Sprintf("%03d", index)))}
			}(index, rawItem)
		}
		workers.Wait()
		close(results)
		for result := range results {
			record := result.record
			report.Items = append(report.Items, record)
			report.Executed++
			switch record.Status {
			case StepSucceeded:
				report.Succeeded++
			case StepUnknown:
				report.Unknown++
			default:
				report.Failed++
			}
			if record.Status != StepSucceeded {
				stopped = true
			}
		}
		if stopped {
			report.NotRun += len(items) - end
			break
		}
	}
	sort.Slice(report.Items, func(i, j int) bool { return report.Items[i].Index < report.Items[j].Index })
	// One aggregate record is the step's evidence. Its digest is what a later
	// verification or a carried resume re-observes; per-item stdout/stderr are
	// kept under the item directories for a human.
	aggregatePath := filepath.Join(stepDir, "items.json")
	if err := writeJSON(aggregatePath, report); err != nil {
		return outcome.failed("fanout: write the aggregate record: " + err.Error())
	}
	aggregateRecord, observeErr := observeOutput("items", aggregatePath)
	if observeErr != nil {
		outcome.diagnostics = append(outcome.diagnostics, "items-record-unobserved:"+observeErr.Error())
	} else {
		outcome.outputs = []OutputRecord{aggregateRecord}
	}
	outcome.diagnostics = append(outcome.diagnostics,
		fmt.Sprintf("items-total:%d", report.Total),
		fmt.Sprintf("items-executed:%d", report.Executed),
		fmt.Sprintf("items-succeeded:%d", report.Succeeded),
		fmt.Sprintf("items-failed:%d", report.Failed),
		fmt.Sprintf("items-unknown:%d", report.Unknown),
		fmt.Sprintf("items-not-run:%d", report.NotRun),
		fmt.Sprintf("items-parallel:%d", report.Parallel),
		"items-are-not-a-business-result:true",
	)
	switch {
	case report.Unknown > 0:
		outcome.status = StepUnknown
		outcome.effectState = "unknown"
		outcome.detail = fmt.Sprintf("fanout: %d unknown item(s) of %d; whether their effect landed is unknown", report.Unknown, report.Total)
	case report.Failed > 0:
		outcome.status = StepFailed
		outcome.effectState = "not-applied"
		outcome.detail = fmt.Sprintf("fanout: %d item(s) could not start of %d", report.Failed, report.Total)
	case report.Succeeded == report.Total && report.NotRun == 0:
		outcome.status = StepSucceeded
		outcome.effectState = "exit-observed"
		outcome.detail = fmt.Sprintf("fanout: %d of %d items succeeded with parallel %d", report.Succeeded, report.Total, report.Parallel)
	default:
		outcome.effectState = "not-applied"
		outcome.detail = fmt.Sprintf("fanout: completed %d of %d items", report.Executed, report.Total)
	}
	return outcome
}

type fanoutItemArgs struct {
	Args []string `json:"args"`
}

// runFanoutItem runs one item. A non-zero exit is unknown, not "not applied":
// the item may have applied its effect before failing.
func (e *runExecution) runFanoutItem(ctx context.Context, step Step, expand func(string) string, program string, index int, rawItem json.RawMessage, itemDir string) FanoutItemRecord {
	started := time.Now()
	record := FanoutItemRecord{Index: index, StartedAt: started, Status: StepFailed, EffectState: "not-applied"}
	var parsed fanoutItemArgs
	if err := json.Unmarshal(rawItem, &parsed); err != nil {
		record.Status = StepFailed
		record.Detail = "fanout item is not an object with an optional args array: " + err.Error()
		record.FinishedAt = time.Now()
		return record
	}
	record.ExtraArgs = parsed.Args
	if err := os.MkdirAll(itemDir, 0o755); err != nil {
		record.Detail = "fanout: create the item directory: " + err.Error()
		record.FinishedAt = time.Now()
		return record
	}
	stdoutPath := filepath.Join(itemDir, "stdout.bin")
	stderrPath := filepath.Join(itemDir, "stderr.bin")
	stdout, err := os.Create(stdoutPath)
	if err != nil {
		record.Detail = "fanout: create stdout: " + err.Error()
		record.FinishedAt = time.Now()
		return record
	}
	defer stdout.Close()
	stderr, err := os.Create(stderrPath)
	if err != nil {
		record.Detail = "fanout: create stderr: " + err.Error()
		record.FinishedAt = time.Now()
		return record
	}
	defer stderr.Close()

	args := make([]string, 0, len(step.Args)+len(parsed.Args))
	for _, arg := range step.Args {
		args = append(args, expand(arg))
	}
	for _, arg := range parsed.Args {
		args = append(args, expand(arg))
	}
	dir := e.baseDir
	if step.Dir != "" {
		resolved, resolveErr := e.spec.ResolvePath(expand(step.Dir), e.baseDir)
		if resolveErr != nil {
			record.Detail = "fanout: resolve dir: " + resolveErr.Error()
			record.FinishedAt = time.Now()
			_ = observeFanoutStreams(&record, stdoutPath, stderrPath)
			return record
		}
		dir = resolved
	}
	runCtx := ctx
	var cancel context.CancelFunc
	if step.Timeout != "" {
		if parsedTimeout, parseErr := time.ParseDuration(step.Timeout); parseErr == nil && parsedTimeout > 0 {
			runCtx, cancel = context.WithTimeout(ctx, parsedTimeout)
			defer cancel()
		}
	}
	command := exec.CommandContext(runCtx, program, args...)
	command.Cancel = func() error {
		if command.Process == nil {
			return nil
		}
		return killProcessTree(command.Process)
	}
	command.WaitDelay = 5 * time.Second
	command.Dir = dir
	command.Stdout = stdout
	command.Stderr = stderr
	command.Env = append(e.commandEnvironment(step, expand),
		fmt.Sprintf("JOBFLOW_ITEM_INDEX=%d", index),
		"JOBFLOW_ITEM_JSON="+string(rawItem),
	)
	prepareProcess(command)
	record.EffectState = "not-applied"
	if err := command.Run(); err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			code := exitErr.ExitCode()
			record.ExitCode = &code
			record.EffectState = "unknown"
			record.Status = StepUnknown
			if runCtx.Err() == context.DeadlineExceeded {
				record.Detail = fmt.Sprintf("fanout item %d did not finish within its timeout; whether its effect landed is unknown", index)
			} else {
				record.Detail = fmt.Sprintf("fanout item %d exited with code %d; whether its effect landed is unknown", index, code)
			}
		} else {
			record.Detail = fmt.Sprintf("fanout item %d could not start: %v", index, err)
		}
		record.FinishedAt = time.Now()
		record.DurationMS = record.FinishedAt.Sub(started).Milliseconds()
		_ = observeFanoutStreams(&record, stdoutPath, stderrPath)
		return record
	}
	code := 0
	record.ExitCode = &code
	record.Status = StepSucceeded
	record.EffectState = "exit-observed"
	record.FinishedAt = time.Now()
	record.DurationMS = record.FinishedAt.Sub(started).Milliseconds()
	_ = observeFanoutStreams(&record, stdoutPath, stderrPath)
	return record
}

func observeFanoutStreams(record *FanoutItemRecord, stdoutPath, stderrPath string) error {
	if observed, err := observeOutput("stdout", stdoutPath); err == nil {
		record.Stdout = observed
	}
	if observed, err := observeOutput("stderr", stderrPath); err == nil {
		record.Stderr = observed
	}
	return nil
}
