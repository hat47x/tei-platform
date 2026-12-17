// Package productivitybenchmark validates and aggregates #2018 productivity
// run records. It does not execute comparisons or invent results.
package productivitybenchmark

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"
)

const Schema = "tei.reference.benchmark-run/v0"

var methods = map[string]bool{"conventional": true, "lowcode": true, "tei": true}

type Environment struct {
	OS      string `json:"os"`
	CPU     string `json:"cpu"`
	Memory  string `json:"memory"`
	Network string `json:"network"`
	Model   string `json:"model"`
	Tools   string `json:"tools"`
}

type Metrics struct {
	TTFWCSeconds         float64 `json:"ttfwcSeconds,omitempty"`
	HumanInterventions   int     `json:"humanInterventions"`
	RevalidationRequired int     `json:"revalidationRequired"`
	RevalidationRun      int     `json:"revalidationRun"`
	AcceptedProposals    int     `json:"acceptedProposals"`
	RejectedProposals    int     `json:"rejectedProposals"`
	ChangedFiles         int     `json:"changedFiles"`
	GeneratedArtifacts   int     `json:"generatedArtifacts"`
}

type Completion struct {
	Met      bool     `json:"met"`
	Evidence []string `json:"evidence"`
}

type Run struct {
	Schema      string      `json:"schema"`
	TaskID      string      `json:"taskId"`
	Method      string      `json:"method"`
	RunIndex    int         `json:"runIndex"`
	StartedAt   string      `json:"startedAt"`
	EndedAt     string      `json:"endedAt"`
	Environment Environment `json:"environment"`
	Metrics     Metrics     `json:"metrics"`
	Completion  Completion  `json:"completion"`
	Unresolved  []string    `json:"unresolved,omitempty"`
}

type Range struct {
	Median float64 `json:"median"`
	Min    float64 `json:"min"`
	Max    float64 `json:"max"`
}

type MethodSummary struct {
	Method               string `json:"method"`
	Runs                 int    `json:"runs"`
	TTFWC                Range  `json:"ttfwcSeconds"`
	HumanInterventions   Range  `json:"humanInterventions"`
	RevalidationRun      Range  `json:"revalidationRun"`
	RevalidationRequired Range  `json:"revalidationRequired"`
}

type Summary struct {
	Schema  string          `json:"schema"`
	TaskID  string          `json:"taskId"`
	Methods []MethodSummary `json:"methods"`
}

func readRun(path string) (Run, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return Run{}, err
	}
	decoder := json.NewDecoder(strings.NewReader(string(raw)))
	decoder.DisallowUnknownFields()
	var run Run
	if err := decoder.Decode(&run); err != nil {
		return Run{}, fmt.Errorf("%s: %w", path, err)
	}
	if err := Validate(run); err != nil {
		return Run{}, fmt.Errorf("%s: %w", path, err)
	}
	return run, nil
}

func Validate(run Run) error {
	if run.Schema != Schema {
		return fmt.Errorf("schema %q is not %q", run.Schema, Schema)
	}
	if strings.TrimSpace(run.TaskID) == "" {
		return fmt.Errorf("taskId is required")
	}
	if !methods[run.Method] {
		return fmt.Errorf("method %q is not conventional, lowcode, or tei", run.Method)
	}
	if run.RunIndex < 1 || run.RunIndex > 3 {
		return fmt.Errorf("runIndex must be 1..3")
	}
	started, err := time.Parse(time.RFC3339, run.StartedAt)
	if err != nil {
		return fmt.Errorf("startedAt must be RFC3339: %w", err)
	}
	ended, err := time.Parse(time.RFC3339, run.EndedAt)
	if err != nil {
		return fmt.Errorf("endedAt must be RFC3339: %w", err)
	}
	if ended.Before(started) {
		return fmt.Errorf("endedAt is before startedAt")
	}
	for name, value := range map[string]string{
		"environment.os": run.Environment.OS, "environment.cpu": run.Environment.CPU,
		"environment.memory": run.Environment.Memory, "environment.network": run.Environment.Network,
		"environment.model": run.Environment.Model, "environment.tools": run.Environment.Tools,
	} {
		if strings.TrimSpace(value) == "" {
			return fmt.Errorf("%s is required", name)
		}
	}
	if run.Metrics.TTFWCSeconds < 0 || (run.Completion.Met && run.Metrics.TTFWCSeconds == 0) {
		return fmt.Errorf("ttfwcSeconds must be positive when completion is met and must not be negative")
	}
	if run.Metrics.TTFWCSeconds > ended.Sub(started).Seconds()+1 {
		return fmt.Errorf("ttfwcSeconds exceeds the recorded duration")
	}
	nonNegative := map[string]int{
		"humanInterventions": run.Metrics.HumanInterventions, "revalidationRequired": run.Metrics.RevalidationRequired,
		"revalidationRun": run.Metrics.RevalidationRun, "acceptedProposals": run.Metrics.AcceptedProposals,
		"rejectedProposals": run.Metrics.RejectedProposals, "changedFiles": run.Metrics.ChangedFiles,
		"generatedArtifacts": run.Metrics.GeneratedArtifacts,
	}
	for name, value := range nonNegative {
		if value < 0 {
			return fmt.Errorf("%s must not be negative", name)
		}
	}
	if run.Metrics.RevalidationRun > run.Metrics.RevalidationRequired {
		return fmt.Errorf("revalidationRun exceeds revalidationRequired")
	}
	if run.Completion.Met && len(run.Completion.Evidence) == 0 {
		return fmt.Errorf("completion met requires evidence")
	}
	return nil
}

func Record(inputPath, outDir string) (Run, error) {
	run, err := readRun(inputPath)
	if err != nil {
		return Run{}, err
	}
	outDir, err = filepath.Abs(outDir)
	if err != nil {
		return Run{}, fmt.Errorf("resolve run output directory: %w", err)
	}
	createdDirs, err := missingRunDirectoryAncestors(outDir)
	if err != nil {
		return Run{}, err
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return Run{}, err
	}
	name := fmt.Sprintf("%s-%s-%d.json", safeName(run.TaskID), run.Method, run.RunIndex)
	path := filepath.Join(outDir, name)
	// Atomic no-replace publication below serializes both same-process and
	// cross-process submitters for this trial path.
	raw, err := json.MarshalIndent(run, "", "  ")
	if err != nil {
		return Run{}, err
	}
	// Create the run staging directory with 0700 permissions so its temporary
	// contents stay private while readers inspect only final *.json files.
	stageDir, err := os.MkdirTemp(outDir, ".benchmark-run-*")
	if err != nil {
		return Run{}, fmt.Errorf("create temporary run directory: %w", err)
	}
	defer os.RemoveAll(stageDir)
	// The file inherits the previous 0644-and-umask permission while its
	// staging directory keeps it private; link only after content is complete.
	tempPath := filepath.Join(stageDir, "record.tmp")
	f, err := os.OpenFile(tempPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return Run{}, fmt.Errorf("create temporary run record: %w", err)
	}
	if _, err := f.Write(append(raw, '\n')); err != nil {
		_ = f.Close()
		return Run{}, fmt.Errorf("write temporary run record: %w", err)
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		return Run{}, fmt.Errorf("sync temporary run record: %w", err)
	}
	if err := f.Close(); err != nil {
		return Run{}, fmt.Errorf("close temporary run record: %w", err)
	}
	// Link is an atomic no-replace publication on supported filesystems. Unlike
	// Lstat+rename, it cannot overwrite a concurrently-created trial path.
	if err := os.Link(tempPath, path); errors.Is(err, os.ErrExist) {
		existing, readErr := readRun(path)
		if readErr == nil {
			return Run{}, fmt.Errorf("task %s method %s runIndex %d already exists (ttfwcSeconds %.3g, endedAt %s); refusing to replace recorded trial", existing.TaskID, existing.Method, existing.RunIndex, existing.Metrics.TTFWCSeconds, existing.EndedAt)
		}
		if errors.Is(readErr, os.ErrNotExist) {
			return Run{}, fmt.Errorf("task %s method %s runIndex %d changed while checking existing record %s; retry after inspecting the directory: %w", run.TaskID, run.Method, run.RunIndex, path, readErr)
		}
		current, statErr := os.ReadFile(path)
		if statErr == nil && !bytes.Equal(current, []byte("")) {
			return Run{}, fmt.Errorf("task %s method %s runIndex %d already has an invalid record at %s; quarantine that file before retrying: %w", run.TaskID, run.Method, run.RunIndex, path, readErr)
		}
		if statErr != nil {
			return Run{}, fmt.Errorf("task %s method %s runIndex %d existing record at %s could not be read; do not retry until inspected: %w", run.TaskID, run.Method, run.RunIndex, path, statErr)
		}
		return Run{}, fmt.Errorf("task %s method %s runIndex %d already has an empty invalid record at %s; quarantine that file before retrying", run.TaskID, run.Method, run.RunIndex, path)
	} else if err != nil {
		return Run{}, fmt.Errorf("publish run record exclusively; verify whether %s was created before retrying (output filesystem must support hard links): %w", path, err)
	}
	if runtime.GOOS != "windows" {
		// Sync output first, then its parents up to the existing ancestor: the
		// output sync persists the run link and its parent sync persists each
		// newly-created directory entry.
		dirs := append([]string(nil), createdDirs...)
		if len(dirs) == 0 {
			dirs = []string{outDir}
		} else {
			dirs = append([]string{filepath.Dir(dirs[0])}, dirs...)
		}
		for left, right := 0, len(dirs)-1; left < right; left, right = left+1, right-1 {
			dirs[left], dirs[right] = dirs[right], dirs[left]
		}
		for _, directory := range dirs {
			if err := syncRunDirectory(directory); err != nil {
				return run, fmt.Errorf("run record published at %s but durability is unconfirmed because syncing directory %s failed; inspect the visible file before retrying: %w", path, directory, err)
			}
		}
	}
	return run, nil
}

func syncRunDirectory(path string) error {
	dir, err := os.Open(path)
	if err != nil {
		return err
	}
	if err := dir.Sync(); err != nil {
		_ = dir.Close()
		return err
	}
	return dir.Close()
}

func missingRunDirectoryAncestors(path string) ([]string, error) {
	var missing []string
	for current := path; ; current = filepath.Dir(current) {
		if _, err := os.Stat(current); err == nil {
			for left, right := 0, len(missing)-1; left < right; left, right = left+1, right-1 {
				missing[left], missing[right] = missing[right], missing[left]
			}
			return missing, nil
		} else if !errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("inspect run output parent %s: %w", current, err)
		}
		parent := filepath.Dir(current)
		if parent == current {
			return nil, fmt.Errorf("no existing ancestor for run output %s", path)
		}
		missing = append(missing, current)
	}
}

func safeName(value string) string {
	value = strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_' {
			return r
		}
		return '-'
	}, value)
	return strings.Trim(value, "-")
}

func median(values []float64) float64 {
	sort.Float64s(values)
	middle := len(values) / 2
	if len(values)%2 == 0 {
		return (values[middle-1] + values[middle]) / 2
	}
	return values[middle]
}

func summarize(values []int) Range {
	floats := make([]float64, len(values))
	for i, value := range values {
		floats[i] = float64(value)
	}
	return rangeOf(floats)
}

func rangeOf(values []float64) Range {
	if len(values) == 0 {
		return Range{}
	}
	sorted := append([]float64(nil), values...)
	sort.Float64s(sorted)
	return Range{Median: median(append([]float64(nil), sorted...)), Min: sorted[0], Max: sorted[len(sorted)-1]}
}

func Aggregate(dir string) (Summary, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return Summary{}, err
	}
	type key struct{ task, method string }
	groups := map[key][]Run{}
	tasks := map[string]bool{}
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".json" {
			continue
		}
		run, err := readRun(filepath.Join(dir, entry.Name()))
		if err != nil {
			return Summary{}, err
		}
		tasks[run.TaskID] = true
		groups[key{run.TaskID, run.Method}] = append(groups[key{run.TaskID, run.Method}], run)
	}
	if len(tasks) != 1 {
		return Summary{}, fmt.Errorf("aggregate expects runs for exactly one task, found %d", len(tasks))
	}
	var taskID string
	for id := range tasks {
		taskID = id
	}
	var summaries []MethodSummary
	for method := range methods {
		runs := groups[key{taskID, method}]
		if len(runs) != 3 {
			return Summary{}, fmt.Errorf("method %s has %d runs; exactly 3 are required", method, len(runs))
		}
		for _, run := range runs {
			if !run.Completion.Met {
				return Summary{}, fmt.Errorf("task %s method %s runIndex %d did not meet completion; aggregate requires completed runs", taskID, method, run.RunIndex)
			}
		}
		ttfwc := make([]float64, len(runs))
		interventions := make([]int, len(runs))
		runScope := make([]int, len(runs))
		requiredScope := make([]int, len(runs))
		var seen [4]bool // Validate has checked runIndex is in 1..3.
		for i, run := range runs {
			if seen[run.RunIndex] {
				return Summary{}, fmt.Errorf("task %s method %s has duplicate runIndex %d", taskID, method, run.RunIndex)
			}
			seen[run.RunIndex] = true
			ttfwc[i] = run.Metrics.TTFWCSeconds
			interventions[i] = run.Metrics.HumanInterventions
			runScope[i] = run.Metrics.RevalidationRun
			requiredScope[i] = run.Metrics.RevalidationRequired
		}
		summaries = append(summaries, MethodSummary{
			Method: method, Runs: len(runs), TTFWC: rangeOf(ttfwc),
			HumanInterventions: summarize(interventions), RevalidationRun: summarize(runScope),
			RevalidationRequired: summarize(requiredScope),
		})
	}
	sort.Slice(summaries, func(i, j int) bool { return summaries[i].Method < summaries[j].Method })
	return Summary{Schema: "tei.reference.benchmark-summary/v0", TaskID: taskID, Methods: summaries}, nil
}
